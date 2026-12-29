package store

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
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
)

// reason gives in one line why a source cannot be read.
func reason(err error) string {
	if errors.Is(err, errGone) {
		return errGone.Error()
	}
	return oneLine(err)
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

// unruled refuses to declare a source anew whose arrivals are there and whose declaration is gone.
func (h *Home) unruled(name, folder string) error {
	name = cmp.Or(name, filepath.Base(filepath.Dir(folder)))
	return fmt.Errorf("what %s holds is there, in %s, but its %s is gone. Nothing was changed. What to do, one of:\n  %s", name, folder, filepath.Base(declarationOf(folder)), strings.Join(h.written(name, folder), "\n  "))
}

// written says where the text of a lost declaration can be had again: git may have it, and every arrival that saw it change
// wrote it down. Which of the two is newer their days say.
func (h *Home) written(name, folder string) (out []string) {
	if left, _ := os.ReadDir(filepath.Join(folder, "arrivals")); len(left) == 0 {
		return []string{h.lostText(name, folder)}
	}
	s := &Source{Name: name, Folder: folder, project: isProject(folder), Loc: time.Local}
	h.enter(s)
	file, lines := s.yaml(), "void, explained, changed, stays"
	if s.project {
		lines = "void, was, large, closed"
	}
	base, committed := filepath.Base(file), ""
	since := "; lines written into it after that (" + lines + ") are not in it, and nothing will miss them, so add them again at once: "
	if real := filepath.Join(resolved(folder), base); workTree(folder) != "" {
		top := workTree(folder)
		day, err := gitSays(top, "--literal-pathspecs", "log", "-1", "--format=%cd", "--date=format-local:"+minute, "HEAD", "--", real)
		has, err2 := gitSays(top, "--literal-pathspecs", "ls-tree", "--name-only", "HEAD", "--", real)
		if err == nil && err2 == nil && len(has) > 0 {
			git, at := typed(top, real)
			committed = strings.TrimSpace(string(day))
			out = append(out, fmt.Sprintf("to have %s as it was committed on %s%s%s checkout HEAD --%s", base, committed, since, git, at))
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
			out = append(out, fmt.Sprintf("to have %s as it was when arrival %d was stored, on %s%sjq -j .declaration %s > %s", base, last.Arrival, day, since,
				ShellWord(filepath.Join(a.dir, "record.json")), ShellWord(file)))
			if len(out) == 2 { // the newer first: whoever ran both would have the older text
				if day > committed {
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
		out = append(out, fmt.Sprintf("neither git nor a record has its text. Put %s back from a copy; if there is none, write it by hand, with %s as they were: name: %s", file, has, name))
	}
	return out
}

const minute = "%Y-%m-%d %H:%M"
