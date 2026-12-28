package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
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

// blind notes why nothing of a source could be looked at.
func (r *Report) blind(err error) {
	r.Blind = true
	code, text := BadDeclaration, oneLine(err)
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

// written says where the text of a lost source.yaml can be had again: every arrival that saw it change wrote it down.
func (h *Home) written(name string) []string {
	m, err := h.folders()
	if err != nil {
		return nil
	}
	if left, _ := os.ReadDir(filepath.Join(m[name], "arrivals")); len(left) == 0 {
		return []string{h.lostText(name, m[name])}
	}
	s := &Source{Name: name, Folder: m[name], project: isProject(m[name])}
	h.enter(s)
	all, _, err := s.loadOnce()
	if err != nil {
		return nil
	}
	for _, a := range slices.Backward(all) {
		if a.Declaration != "" && s.project && s.computer(a.Arrival) == movedIn { // of the source it was moved in from
			return []string{fmt.Sprintf("take %s from git or a copy; what the records have is the text of another source, which was moved in, with its name, lengths of time and arrival numbers",
				filepath.Base(s.yaml()))}
		}
		if a.Declaration != "" {
			return []string{fmt.Sprintf("to write %s again: it is the text of \"declaration\" in %s, as of that arrival (jq -r .declaration THAT-FILE); lines added since are not in it",
				filepath.Base(s.yaml()), filepath.Join(a.dir, "record.json"))}
		}
	}
	return nil
}
