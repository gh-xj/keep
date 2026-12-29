package store

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	stdhash "hash"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/gh-xj/keep/internal/citetext"
)

// DiffMax is the most of one file that is held in memory to be compared line by line.
const DiffMax = 4 << 20

// Side is one of the two things compared. Its sum is that of all its bytes; Data is left out above DiffMax.
type Side struct {
	Title   string // the line that cites it, or for rows by name, which moment this is
	Data    []byte
	Failure string // how the command failed that printed them

	sum  stdhash.Hash
	Over bool
}

func (s *Side) Write(p []byte) (int, error) {
	if s.sum == nil {
		s.sum = sha256.New()
	}
	s.sum.Write(p)
	if s.Over = s.Over || len(s.Data)+len(p) > DiffMax; s.Over {
		s.Data = nil
	} else {
		s.Data = append(s.Data, p...)
	}
	return len(p), nil
}

// Empty says that there is not one byte.
func (s *Side) Empty() bool { return !s.Over && len(s.Data) == 0 }

func (s *Side) Sum() string {
	if s.sum == nil {
		s.sum = sha256.New()
	}
	return hex.EncodeToString(s.sum.Sum(nil))
}

// RowChange is what became of one id; a nil line is a row that was not there.
type RowChange struct {
	ID       string
	Old, New []byte
}

// Diff is two sides, or, for rows asked for by name, the rows that differ between them.
type Diff struct {
	Old, New Side
	ByID     bool
	Rows     []RowChange
	Passed   bool   // the newest version of the file is marked as doubtful, so it is not one of the two
	Same     *Seen  // there is only one version, and it came more than once
	Left     int    // lines that are not JSON, which a reader cannot use
	Warning  string // as in Latest
}

// DiffRefs gets the bytes that two references stand for.
func (h *Home) DiffRefs(a, b citetext.Ref) (d Diff, err error) {
	f := h.Finder()
	for _, x := range []struct {
		ref  citetext.Ref
		side *Side
	}{{a, &d.Old}, {b, &d.New}} {
		if err := f.Open(x.ref, x.side); err != nil {
			return d, unreached(err)
		}
		x.side.Title = reference(x.ref.Source, x.ref.Name, x.ref.Sum[:16])
		if e, _, _ := f.Look(x.ref); e != nil {
			x.side.Failure = e.Failure()
		}
	}
	return d, nil
}

// unreached: whatever stops a comparison means that it was not made, never that the two differ.
func unreached(err error) error {
	if err == nil {
		return nil
	}
	if errors.As(err, new(ErrUnreached)) {
		return err
	}
	return ErrUnreached{err}
}

// DiffNewest compares what is current under a name with what was current before the last arrival
// that changed it. It reads through the same rules as latest, and writes nothing to the source.
func (h *Home) DiffNewest(source, name string) (d Diff, err error) {
	s, err := h.Open(source)
	if err != nil {
		return d, err
	}
	all, bad, err := s.load()
	if err != nil {
		return d, unreached(err)
	}
	if err := s.understood(all); err != nil {
		return d, err
	}
	why, others := s.troubles(all, bad)
	if why != "" {
		return d, unreached(fmt.Errorf("%s, so what is current is not known; run keep check", why))
	}
	moved := ""
	if s.Kind == Rows {
		d, err = s.diffRows(all, name)
	} else {
		d, err = h.diffFile(s, all, name)
		now, f := s.current(all), h.Finder()
		if old, ok := now[name]; ok {
			moved = f.movedNote(source, name, old)
		} else {
			moved = f.there(source, name)
		}
		moved = joined(moved, f.beside(source, name, now))
	}
	if others != "" {
		others += ", so something newer may have been stored there"
	}
	note := joined(others, moved)
	if none := (errNothing{}); errors.As(err, &none) {
		return d, unreached(none.with(after(note)))
	}
	if err != nil {
		return d, unreached(fmt.Errorf("%w%s", err, after(note)))
	}
	d.Warning = note
	return d, nil
}

// errNothing says that a source holds nothing under a name. The line that lists what it holds comes last, behind whatever else
// is said of the name: in the middle of the sentence, as "keep latest pj lists what there is", it was copied with the next word.
type errNothing struct{ source, what, name, more string }

func (e errNothing) Error() string {
	return fmt.Sprintf("%s holds %s called %q%s. What it holds: keep latest %s", e.source, e.what, e.name, e.more, e.source)
}

// with adds to what is said of the name.
func (e errNothing) with(more string) errNothing {
	e.more += more
	return e
}

func (s *Source) nothing(name string) errNothing {
	return errNothing{source: s.Name, what: "nothing", name: name}
}

// Seen says how often one version was read, and when.
type Seen struct {
	Times       int
	First, Last time.Time
}

func (x Seen) String() string {
	return fmt.Sprintf("seen %d times, first %s, last %s", x.Times, x.First.Format(Printed), x.Last.Format(Printed))
}

// once answers when there is only one version: read again and unchanged is an answer, read once is none.
func (s *Source) once(name string, came []*arrival) (d Diff, err error) {
	x := Seen{Times: len(came)}
	for _, a := range came {
		if t := a.readName(name).In(s.Loc); x.First.IsZero() || t.Before(x.First) {
			x.First = t
		}
		if t := a.readName(name).In(s.Loc); t.After(x.Last) {
			x.Last = t
		}
	}
	if x.Times > 1 {
		d.Same = &x
		return d, nil
	}
	return d, fmt.Errorf("%s: there is only one version of %q, seen once, %s; hand it over again, then there is something to compare", s.Name, name, x.First.Format(Printed))
}

func (h *Home) diffFile(s *Source, all []*arrival, path string) (d Diff, err error) {
	// What is current of one path depends on its own members only, so the others are left aside.
	only, at, has := make([]*arrival, len(all)), map[string]*arrival{}, map[*arrival]bool{}
	for i, a := range all {
		c := *a
		c.Set = nil
		for _, m := range a.Set {
			if m.Path == path {
				c.Set, has[&c] = append(c.Set, m), true
			}
		}
		c.Taken = a.readName(path)
		only[i], at[number(a.Arrival)] = &c, &c
	}
	now, ok := s.current(only)[path]
	if !ok {
		return d, s.nothing(path).with(s.alike(all, path))
	}
	ordered := inOrder(only)
	var last Member
	for _, a := range ordered {
		for _, m := range a.Set {
			last = m
		}
	}
	d.Passed = last.SHA256 != now.SHA256
	// What was current after the first k arrivals, going back until it was something else.
	for k := len(ordered) - 1; k > 0; k-- {
		if !has[ordered[k]] {
			continue // nothing about this path came with it
		}
		later := map[*arrival]bool{}
		for _, a := range ordered[k:] {
			later[a] = true
		}
		before, ok := s.current(slices.DeleteFunc(slices.Clone(only), func(a *arrival) bool { return later[a] }))[path]
		if !ok || before.SHA256 == now.SHA256 {
			continue
		}
		for _, x := range []struct {
			k    kept
			side *Side
		}{{before, &d.Old}, {now, &d.New}} {
			n, p, _ := strings.Cut(x.k.At, "/")
			if at[n] == nil || at[n].sums[p] != x.k.SHA256 {
				return d, s.notThere(x.k.At)
			}
			if err := h.handOn(s, at[n], p, x.k.Member, func(r io.Reader) error { _, err := io.Copy(x.side, r); return err }); err != nil {
				return d, err
			}
			by := firstWith(all, path, x.k.SHA256)
			x.side.Title, x.side.Failure = reference(s.Name, path, x.k.SHA256), cmp.Or(failure(by.Run, by.Notes), s.onlyFailed(all)[x.k.SHA256])
		}
		return d, nil
	}
	var came []*arrival
	for _, a := range ordered {
		if s.sound(a) && slices.ContainsFunc(a.Set, func(m Member) bool { return m.SHA256 == now.SHA256 }) {
			came = append(came, a)
		}
	}
	if len(came) == 0 { // only ever printed by a command that failed
		came = append(came, now.by)
	}
	same, err := s.once(path, came)
	if d.Passed {
		what := "that was read once"
		if same.Same != nil {
			what = same.Same.String()
		}
		return Diff{}, fmt.Errorf("%s: the newest version of %q is doubtful (marked, or from a command that failed), so it is not compared; before it there is one version, %s", s.Name, path, what)
	}
	return same, err
}

// diffRows takes OBJECT, or OBJECT#ID for one row of it.
func (s *Source) diffRows(all []*arrival, name string) (d Diff, err error) {
	object, wanted := name, map[string]bool(nil)
	var rows []Entry
	if s.isRow(all, name) {
		if rows, err = s.rowCalled(all, name); err != nil {
			return d, err
		}
		for i := strings.LastIndexByte(name, '#'); i > 0; i = strings.LastIndexByte(name[:i], '#') {
			if slices.Contains(objects(all), name[:i]) {
				object = name[:i] // the one rowCalled took
				break
			}
		}
	} else if !slices.Contains(objects(all), name) {
		return d, s.nothing(name).with(s.alike(all, name))
	}
	past, err := s.allOf(all, object)
	if err != nil {
		return d, err
	}
	if rows != nil {
		wanted = map[string]bool{}
		for _, p := range past {
			for _, r := range p.rows {
				if slices.ContainsFunc(rows, func(e Entry) bool { return bytes.Equal(e.line, r.line) }) {
					wanted[r.id] = true
				}
			}
		}
		for i := range past {
			past[i].rows = slices.DeleteFunc(slices.Clone(past[i].rows), func(r row) bool { return !wanted[r.id] })
		}
	}
	// The last reading that left something else than it found. One pass, however long the history.
	change, have := 0, map[string]string{}
	for i := range past {
		of, _ := currentRows(past[i : i+1])
		for _, r := range of {
			if was, ok := have[r.id]; !ok || was != string(r.line) {
				change, have[r.id] = i, string(r.line)
			}
		}
	}
	if change == 0 {
		var came []*arrival
		for _, p := range past {
			if len(p.rows) > 0 {
				came = append(came, p.from)
			}
		}
		return s.once(name, came)
	}
	before, _ := currentRows(past[:change])
	now, left := currentRows(past)
	was := map[string][]byte{}
	for _, r := range before {
		was[r.id] = r.line
	}
	for _, r := range now {
		if old := was[r.id]; !bytes.Equal(old, r.line) {
			d.Rows = append(d.Rows, RowChange{ID: r.name(r.fields()), Old: old, New: r.line})
		}
	}
	d.ByID, d.Left = true, left
	n := past[change].from.Arrival
	d.Old.Title, d.New.Title = fmt.Sprintf("%s/%s before arrival %d", s.Name, name, n), fmt.Sprintf("%s/%s as of arrival %d", s.Name, name, n)
	return d, nil
}
