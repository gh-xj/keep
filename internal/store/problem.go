package store

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Code says which kind a problem is, for programs. A code keeps its meaning for good; docs/format.md
// lists them all, and a test compares that list with this one.
type Code string

const (
	NotListed         Code = "not-listed"
	NoSource          Code = "no-source"
	NotAttached       Code = "not-attached"
	Gone              Code = "gone"
	BadDeclaration    Code = "bad-declaration"
	Unreadable        Code = "unreadable"
	Lost              Code = "lost"
	Altered           Code = "changed"
	Foreign           Code = "foreign"
	LastBehind        Code = "last-behind"
	NoSuchArrival     Code = "no-such-arrival"
	PlainInGit        Code = "plain-in-git"
	GitUnknown        Code = "git-unknown"
	KindChanged       Code = "kind-changed"
	UnexplainedChange Code = "unexplained-change"
	Marked            Code = "marked"
	FewSeen           Code = "few-seen"
	IDNotUnique       Code = "id-not-unique"
	NotLooked         Code = "not-looked"
	PartsNotRead      Code = "parts-not-read"
	FromTooLate       Code = "from-too-late"
	ExplainedTooWide  Code = "explained-too-wide"
	Silent            Code = "silent"
	NoData            Code = "no-data"
	OnlyNothing       Code = "only-nothing"
	LargeNotRead      Code = "large-not-read"
	StateNotWritten   Code = "state-not-written"
	NotRead           Code = "not-read"
	NewerFormat       Code = "newer-format"
)

// Problem is one line of check. Text changes only when the problem does. The rest is there where it has a meaning.
type Problem struct {
	Code     Code
	Text     string
	From, To time.Time // To is zero while it goes on
	Arrival  int
	Count    int
}

// add gives the new problem back, so that the caller can say more about it.
func (r *Report) add(c Code, f string, a ...any) *Problem {
	r.Problems = append(r.Problems, Problem{Code: c, Text: fmt.Sprintf(f, a...)})
	return &r.Problems[len(r.Problems)-1]
}

// during gives a problem its stretch of time. Where the end is the first moment after it, To is the last second in it.
func (s *Source) during(p *Problem, x span) {
	if p.From, p.To = x.from, x.to; s.Kind == Files || s.wholeDays(x) {
		p.To = x.to.Add(-time.Second)
	}
}

// ErrUnreached is said of what could not be done or looked up at all: there is no such source or object,
// or the list, a declaration or a folder cannot be read. Whatever was handed over is not the reason.
type ErrUnreached struct{ Err error }

func (e ErrUnreached) Error() string { return e.Err.Error() }
func (e ErrUnreached) Unwrap() error { return e.Err }

var (
	errNotAttached = errors.New("the disk it is on is not attached, so it was not looked at")
	errGone        = errors.New("its folder or its declaration is gone")
	errEmpty       = errors.New("has nothing in it") // a declaration, as after a disk that was full
)

// reason gives in one line why a source cannot be read.
func reason(err error) string {
	if errors.Is(err, errGone) {
		return errGone.Error()
	}
	text, _, _ := strings.Cut(oneLine(err), ". What to do: keep check ") // which is what asks here
	return text
}

// blind notes why nothing of a source could be looked at.
func (r *Report) blind(err error) {
	r.Blind = true
	code, text := BadDeclaration, reason(err)
	switch {
	case errors.As(err, new(ErrUndeclared)):
		code, text = NoSource, "no source is called that"
	case errors.Is(err, errNotAttached):
		code = NotAttached
	case errors.Is(err, errGone):
		code = Gone
	case errors.As(err, new(*fs.PathError)):
		code = Unreadable
	}
	r.add(code, "%s", text)
}

// lostText is for a source of which nothing is there; keep never makes it anew by itself, because an empty mount point looks the same.
func (h *Home) lostText(name, at string) string {
	return fmt.Sprintf("if that is on a disk, attach it; if there is a copy, put it back in %s. Only when it is lost for good: take the line %s: out of %s, and declare it again", at, name, h.List)
}

// unruled refuses to declare a source anew whose declaration is there and cannot be used, or whose arrivals are there without one.
func (h *Home) unruled(name, folder string) error {
	name = cmp.Or(name, h.calls(folder), filepath.Base(filepath.Dir(folder))) // declare --here may have said none
	do := h.toDo(name, folder)
	what := ": " + do[0]
	if len(do) > 1 {
		what = ", one of:\n  " + strings.Join(do, "\n  ")
	}
	if _, err := readSource(folder); err != nil && !notThere(err) {
		return fmt.Errorf("%s: %w. Nothing was changed. What to do%s", folder, err, what)
	}
	is := "gone"
	if to, err := os.Readlink(declarationOf(folder)); err == nil {
		is = "a link to " + to + ", where nothing is"
	}
	return fmt.Errorf("what %s holds is there, in %s, but its %s is %s. Nothing was changed. What to do%s", name, folder, filepath.Base(declarationOf(folder)), is, what)
}

// calls gives the name that the list of this computer has for a folder, or "".
func (h *Home) calls(folder string) string {
	m, _, _ := h.list()
	for _, name := range slices.Sorted(maps.Keys(m)) {
		if h.standsAt(m[name]) == h.standsAt(folder) {
			return name
		}
	}
	return ""
}

// renamed says what to do when the rules of a project carry another name than the list of this computer has for its folder, as
// after a new name came in through git. Nothing can be stored or read by either name until one of the two is put right. The
// line of the list stays and only its name changes: it can say where this computer has the large files of the project, and a
// line that is taken out and written anew by declare says that no more. The folder of the large files names its project as well,
// and a put by the new name is refused there until that file has it; where it cannot be read now, as on a disk that is off, that
// put says what to write.
func (h *Home) renamed(listed string, is *Source) string {
	byHand := "correct the name in " + is.yaml() + " by hand"
	folders, _, large, _ := h.whole()
	other, twice := folders[is.Name]
	if twice && h.standsAt(other) != h.standsAt(is.Folder) { // written into the list, the name would be there twice, and nothing could read it
		return fmt.Sprintf("the list of this computer has a source called %s already, in %s, and two cannot have one name: give one of them another name; for this one, %s", is.Name, other, byHand)
	}
	do := fmt.Sprintf("write %s: in the place of %s: in %s", is.Name, listed, h.List)
	if twice { // the folder is on the list by both names, as declare --here of 0.12.0 left it
		do = fmt.Sprintf("take the line %s: out of %s, which has the folder as %s too", listed, h.List, is.Name)
		if at := large[listed]; at != "" && at != large[is.Name] {
			do = fmt.Sprintf("write large: %s into the line %s: of %s, as the line %s: has it, and take that one out", at, is.Name, h.List, listed)
		}
	}
	if at := cmp.Or(large[listed], large[is.Name]); is.Large != nil && cmp.Or(at, is.Large.At, elsewhere) != elsewhere { // none: this computer has none of them
		owner := filepath.Join(cmp.Or(at, is.Large.At), "source")
		if b, err := os.ReadFile(owner); err == nil && strings.TrimSpace(string(b)) == listed {
			do += fmt.Sprintf(", and %s in the place of %s in %s, which says whose large files are there", is.Name, listed, owner)
		}
	}
	return fmt.Sprintf("if the project is called %s now, %s, then: cd %s && keep declare --here; if it is not, %s", is.Name, do, ShellWord(filepath.Dir(is.Folder)), byHand)
}

// toDo says what to do about a declaration that cannot be used. The lines that bring an older text back write over the file. So
// they are for one that is gone, or that holds nothing but white space, as after a disk that was full, and for no other: what
// somebody wrote into it by hand since then may stand nowhere else. For a file that is there, only what costs nothing.
func (h *Home) toDo(name, folder string) []string {
	file := declarationOf(folder)
	again := ", and run this again"
	if _, err := os.Lstat(file); notThere(err) {
		return h.written(name, folder)
	} else if errors.Is(err, syscall.EACCES) {
		in := filepath.Dir(file)
		for up := filepath.Dir(in); up != in; in, up = up, filepath.Dir(up) { // the first folder that lets nobody through
			if _, err := os.Lstat(in); err == nil {
				break
			}
		}
		return []string{"let yourself into its folder" + again + ": chmod u+rx " + ShellWord(in)}
	}
	b, err := os.ReadFile(file)
	i, _ := os.Stat(file)
	to, _ := os.Readlink(file)
	switch {
	case err == nil && blank(b):
		return h.written(name, folder)
	case err == nil:
		return []string{"correct " + file + " by hand"}
	case notThere(err) && to != "":
		return []string{"put back what the link led to, or take the link " + file + " away" + again}
	case i != nil && i.IsDir():
		return []string{"a file belongs there, and it is a folder: move " + file + " out of the way" + again}
	case errors.Is(err, syscall.EACCES) && i != nil && i.Mode().Perm()&0o400 == 0:
		return []string{"make it readable" + again + ": chmod u+r " + ShellWord(file)}
	}
	return []string{"see why " + file + " cannot be read" + again + "; nothing is written over it"}
}

// written says where the text of a lost declaration can be had again: git may have it, and every arrival that saw it change
// wrote it down. Which of the two is newer their days say. A text that was added to git and is in no commit stands in the index
// of git and nowhere else. So the line for git takes that one, and leaves the index as it is; and the text of a record is given
// beside it only where it is the newer of the two, because the line to commit, which comes after it, puts the file over the index.
func (h *Home) written(name, folder string) (out []string) {
	_, err := readSource(folder)
	if left, _ := os.ReadDir(filepath.Join(folder, "arrivals")); len(left) == 0 && notThere(err) {
		return []string{h.lostText(name, folder)}
	}
	s := &Source{Name: name, Folder: folder, project: isProject(folder), Loc: time.Local}
	h.enter(s)
	file, lines := s.yaml(), "void, explained, changed, stays"
	if s.project {
		lines = "void, was, large, closed"
	}
	base, committed := filepath.Base(file), int64(0)
	var staged []byte // the text that only the index of git has
	var stagedOf time.Time
	since := "; lines written into it after that (" + lines + ") are not in it, and nothing will miss them, so add them again at once: "
	if real := filepath.Join(resolved(folder), base); workTree(folder) != "" {
		top := workTree(folder)
		git, at := typed(top, real)
		when, err := gitSays(top, "--literal-pathspecs", "log", "-1", "--format=%ct %cd", "--date=format-local:"+minute, "HEAD", "--", real)
		has, err2 := gitSays(top, "--literal-pathspecs", "ls-tree", "--name-only", "HEAD", "--", real)
		if staged, stagedOf = added(top, real); staged != nil {
			of := ""
			if !stagedOf.IsZero() {
				of = " (last changed on " + stagedOf.In(time.Local).Format("2006-01-02 15:04") + ")"
			}
			out = append(out, fmt.Sprintf("to have %s as it was added to git, which no commit has yet%s%s%s checkout --%s", base, of, since, git, at))
		} else if err == nil && err2 == nil && len(has) > 0 {
			second, day, _ := strings.Cut(strings.TrimSpace(string(when)), " ")
			committed, _ = strconv.ParseInt(second, 10, 64)
			out = append(out, fmt.Sprintf("to have %s as it was committed on %s%s%s checkout HEAD --%s", base, day, since, git, at))
		}
	}
	all, bad, _ := s.load()                                                                 // what cannot be read has no text to give
	moved := func(a *arrival) bool { return s.project && s.computer(a.Arrival) == movedIn } // it has the text of the source it came from
	own := slices.DeleteFunc(slices.Clone(all), moved)
	for _, a := range slices.Backward(own) {
		if a.Declaration != "" {
			last := own[len(own)-1] // had the text changed until then, a later one would have it
			if lost, _ := s.missing(all); len(lost)+len(bad) > 0 {
				last = a
			}
			day := last.Put.In(time.Local).Format("2006-01-02 15:04")
			if staged != nil && (a.Declaration == string(staged) || stagedOf.IsZero() || !stagedOf.Before(last.Put)) {
				return out // the same text, or an older one, or nobody can tell: whoever took it and then committed would write over the newer
			}
			out = append(out, fmt.Sprintf("to have %s as it was when arrival %d was stored, on %s%sjq -j .declaration %s > %s", base, last.Arrival, day, since,
				ShellWord(filepath.Join(a.dir, "record.json")), ShellWord(file)))
			if len(out) == 2 { // the newer first: whoever ran both would have the older text
				// By the second, not by the minute that is printed: a commit and a put of one minute are the common case, and of
				// the two the later has what was written in between. In one second nobody says; the record then, which is of keep.
				// Beside a text that only the index has, the record is given only where it is the newer one.
				if staged != nil || last.Put.Unix() >= committed {
					slices.Reverse(out)
				}
				out[1] = "or, only if that does not work, " + out[1]
			}
			return out
		}
	}
	if slices.ContainsFunc(all, func(a *arrival) bool { return moved(a) && a.Declaration != "" }) {
		return append(out, fmt.Sprintf("take %s from git or a copy; what the records have is the text of another source, which was moved in, with its name, lengths of time and arrival numbers", base))
	}
	if len(out) == 0 {
		has := "name, what, who, kind, every and zone, and for rows id, time and quiet"
		if s.project {
			has = "name, what and who"
		}
		called := ": name: " + name
		if !nameRule.MatchString(name) { // only the folder is known, and it is called as no source can be
			called = ""
		}
		out = append(out, fmt.Sprintf("neither git nor a record has its text. Put %s back from a copy; if there is none, write it by hand, with %s as they were%s", file, has, called))
	}
	return out
}

const minute = "%Y-%m-%d %H:%M"
