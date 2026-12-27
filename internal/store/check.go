package store

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Report is what check found in one source. Each problem is one line that changes only when the problem does.
type Report struct {
	Name     string
	Problems []string
	Notes    []string
	Source   *Source
	LastLook time.Time
	Newest   time.Time // rows: the newest item; files: the end of the newest period covered
	Arrivals int
	Items    int
	Bytes    int64
}

func (r *Report) add(f string, a ...any) { r.Problems = append(r.Problems, fmt.Sprintf(f, a...)) }

type span struct{ from, to time.Time }

// CheckAll looks at the given sources, or at every one, and never stops at the first bad one.
func (h *Home) CheckAll(names []string) (out []*Report, err error) {
	if len(names) == 0 {
		if names, err = h.Names(); err != nil {
			return nil, err
		}
		for _, n := range h.unlisted() {
			out = append(out, &Report{Name: n, Problems: []string{"it is not in the list of sources, so nobody checks it; declare it again to put it back"}})
		}
	}
	for _, n := range names {
		out = append(out, h.check(n))
	}
	return out, nil
}

func (h *Home) check(name string) *Report {
	r := &Report{Name: name}
	s, err := h.Open(name)
	if err != nil {
		if _, ok := err.(ErrUndeclared); ok {
			r.add("no source is called that")
		} else {
			r.add("%s", oneLine(err))
		}
		return r
	}
	r.Source = s
	all, bad, err := s.load()
	if err != nil {
		r.add("its arrivals cannot be read")
		return r
	}
	for _, p := range bad {
		if p.arrival == 0 {
			r.add("%s", p.text)
		} else if !s.voided(p.arrival) {
			r.add("arrival %d: %s", p.arrival, p.text)
		}
	}
	r.Arrivals = len(all)
	s.checkFiles(r, all)
	s.checkDeclaration(r, all)
	s.checkDoubts(r, all)
	s.checkSilence(r, all, h.Now())
	return r
}

func oneLine(err error) string { return strings.Join(strings.Fields(err.Error()), " ") }

// checkFiles compares the disk with the records: missing, changed and extra files, missing arrivals, plain text in git.
func (s *Source) checkFiles(r *Report, all []*arrival) {
	next := 1
	var previous *arrival
	have := map[string]string{} // place relative to arrivals/ -> hash as found
	var places []string
	for _, a := range all {
		for ; next < a.Arrival; next++ {
			if !s.voided(next) {
				r.add("arrival %d is missing", next)
			}
			previous = nil
		}
		next = a.Arrival + 1
		if previous != nil && previous.raw != nil && a.raw != nil && a.Previous != hash(previous.raw) && !previous.void {
			r.add("arrival %d: its record was changed", previous.Arrival)
		}
		previous = a
		seen, missing, changed, extra := map[string]bool{}, 0, 0, 0
		err := filepath.WalkDir(a.dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || d.Name() == ".DS_Store" {
				return err
			}
			rel, _ := filepath.Rel(a.dir, p)
			rel = slash(rel)
			places = append(places, p)
			if rel == "record.json" || rel == "SHA256SUMS" {
				return nil
			}
			want, known := a.sums[rel]
			if !known {
				extra++
				return nil
			}
			seen[rel] = true
			sum, err := hashFile(p)
			if err != nil {
				return err
			}
			have[number(a.Arrival)+"/"+rel] = sum
			if sum != want {
				changed++
			}
			if info, err := d.Info(); err == nil {
				r.Bytes += info.Size()
			}
			return nil
		})
		for p := range a.sums {
			if !seen[p] {
				missing++
			}
		}
		if a.void {
			continue
		}
		if err != nil {
			r.add("arrival %d: some of its files cannot be read", a.Arrival)
		}
		for _, c := range []struct {
			n    int
			text string
		}{{missing, "missing"}, {changed, "changed"}, {extra, "not put there by keep"}} {
			if c.n > 0 {
				r.add("arrival %d: files %s: %d", a.Arrival, c.text, c.n)
			}
		}
	}
	for _, a := range all {
		gone := 0
		for _, m := range a.Set {
			if have[m.At] != m.SHA256 && !strings.HasPrefix(m.At, number(a.Arrival)+"/") {
				gone++
			}
		}
		if gone > 0 && !a.void {
			r.add("arrival %d: files it shares with an earlier arrival are missing or changed: %d", a.Arrival, gone)
		}
	}
	if left, err := os.ReadDir(s.Folder); err == nil {
		for _, e := range left {
			switch e.Name() {
			case "arrivals", "source.yaml", ".lock", ".incoming", ".DS_Store":
				continue
			}
			r.add("something in its folder was not put there by keep")
			break
		}
	}
	if n, err := inPlainGit(s.Folder, places); err != nil {
		r.add("%s", err)
	} else if n > 0 {
		r.add("git would hold its files in plain text")
	}
}

// checkDeclaration finds a declaration that was loosened after data came in, without a date and a reason.
func (s *Source) checkDeclaration(r *Report, all []*arrival) {
	explained := func(what, now string) bool {
		for i := len(s.Changed) - 1; i >= 0; i-- {
			if c := s.Changed[i]; c.What == what && c.To == now {
				r.Notes = append(r.Notes, fmt.Sprintf("%s was changed from %s to %s on %s: %s", what, c.From, c.To, c.On, c.Why))
				return true
			}
		}
		return false
	}
	looser := func(now, was string) bool {
		a, aEnds, _ := ParseSpan(now)
		b, bEnds, err := ParseSpan(was)
		return err == nil && bEnds && (!aEnds || a > b)
	}
	type field struct {
		what, now string
		was       func(Declared) string
		bad       func(now, was string) bool
	}
	differs := func(now, was string) bool { return now != was }
	for _, f := range []field{
		{"every", s.Every, func(d Declared) string { return d.Every }, looser},
		{"quiet", s.Quiet, func(d Declared) string { return d.Quiet }, looser},
		{"kind", s.Kind, func(d Declared) string { return d.Kind }, differs},
		{"id", strings.Join(s.ID, ","), func(d Declared) string { return strings.Join(d.ID, ",") }, differs},
		{"time", s.Time, func(d Declared) string { return d.Time }, differs},
	} {
		for _, a := range all {
			if a.raw == nil {
				continue
			}
			if was := f.was(a.Declared); f.bad(f.now, was) {
				if !explained(f.what, f.now) {
					r.add("%s went from %s to %s without a changed line that says when and why", f.what, was, f.now)
				}
				break
			}
		}
	}
	if s.Quiet == "none" {
		r.Notes = append(r.Notes, "quiet is none: a silence of any length passes")
	}
	if s.Every == "none" {
		r.Notes = append(r.Notes, "every is none: nobody has to look")
	}
}

func (s *Source) checkDoubts(r *Report, all []*arrival) {
	fine := s.accepted(all)
	said := map[string]bool{}
	for _, a := range all {
		if a.void || a.raw == nil {
			continue
		}
		explained := s.Kind == Files && fine[a.look()]
		for _, e := range s.Explained {
			explained = explained || e.Arrival == a.Arrival
		}
		for _, d := range a.Doubts {
			key := d.What
			if s.Kind == Files {
				key += a.look()
			} else {
				key += number(a.Arrival)
			}
			if explained || said[key] {
				continue
			}
			said[key] = true
			r.add("arrival %d is marked: %s: %d", a.Arrival, d.What, d.Count)
		}
	}
}

// checkSilence tells three silences apart: nobody looked, a look failed in part, and the source itself has a hole.
func (s *Source) checkSilence(r *Report, all []*arrival, now time.Time) {
	show := func(t time.Time) string { return t.In(s.Loc).Format(Printed) }
	order := inOrder(all)
	var look *arrival
	failed := map[string]bool{}
	for _, a := range order {
		if !a.Partial {
			look, failed = a, map[string]bool{}
		}
		for _, f := range a.Failed {
			failed[f] = true
		}
	}
	if look == nil {
		r.add("nobody has looked yet")
		return
	}
	r.LastLook = look.Taken
	if every, rings, _ := ParseSpan(s.Every); rings && now.Sub(look.Taken) > every {
		r.add("nobody looked since %s (every %s)", show(look.Taken), s.Every)
	}
	if len(failed) > 0 {
		r.add("the last look could not read all parts; parts not read: %d", len(failed))
	}

	var had []span
	if s.Kind == Rows {
		for _, o := range objects(order) {
			for _, a := range order {
				p := rowsPath(o)
				if _, ok := a.sums[p]; !ok {
					continue
				}
				b, err := a.readKept(p)
				if err != nil {
					continue // checkFiles has said so
				}
				for _, w := range s.lines(b) {
					if w.whole && !w.at.After(a.latestItem()) {
						had = append(had, span{w.at, w.at})
					}
				}
			}
		}
		r.Items = len(had)
	} else {
		for _, a := range order {
			if a.Covers == "" || len(a.sums) == 0 { // a period counts only when something new came with it
				continue
			}
			from, to, err := ParsePeriod(a.Covers, s.Loc)
			if err != nil {
				continue
			}
			if to.After(a.Taken) {
				to = a.Taken
			}
			had = append(had, span{from, to})
		}
		if good := s.current(all); good != nil {
			r.Items = len(good.Set)
		}
	}
	for _, x := range had {
		if x.to.After(r.Newest) {
			r.Newest = x.to
		}
	}
	quiet, rings, _ := ParseSpan(s.Quiet)
	if !rings {
		return
	}
	start := order[0].Taken
	if len(had) > 0 {
		sort.Slice(had, func(i, j int) bool { return had[i].from.Before(had[j].from) })
		start = had[0].from
	}
	if s.From != "" {
		start, _ = ParseMoment(s.From, s.Loc)
	}
	const slack = 2 * time.Hour
	// A look at a chat sees up to that moment. The statement of a month comes after the month,
	// so the last stretch of a files source may also last as long as the time between two looks.
	tail := quiet
	if every, comes, _ := ParseSpan(s.Every); s.Kind == Files {
		if tail += every; !comes {
			tail = 1 << 62
		}
	}
	raw := holes(had, start, look.Taken, quiet, tail)
	for _, e := range s.Explained {
		if e.Arrival > 0 {
			continue
		}
		from, _ := ParseMoment(e.From, s.Loc)
		to, _ := ParseMoment(e.To, s.Loc)
		touches, fits := false, false
		for _, x := range raw {
			if from.Before(x.to) && to.After(x.from) {
				touches = true
				fits = fits || !from.Before(x.from.Add(-slack)) && !to.After(x.to.Add(slack))
			}
		}
		switch {
		case fits:
			had = append(had, span{from, to})
			r.Notes = append(r.Notes, fmt.Sprintf("silent from %s to %s: %s", show(from), show(to), e.Why))
		case touches:
			r.add("the explained line from %s to %s covers more than one hole; write one line per hole", e.From, e.To)
		default:
			r.Notes = append(r.Notes, fmt.Sprintf("the explained line from %s to %s matches no hole any more", e.From, e.To))
		}
	}
	for _, x := range holes(had, start, look.Taken, quiet, tail) {
		if x.to.Equal(look.Taken) {
			r.add("silent from %s until now (quiet %s)", show(x.from), s.Quiet)
		} else {
			r.add("silent from %s to %s (quiet %s)", show(x.from), show(x.to), s.Quiet)
		}
	}
}

// holes gives the stretches between start and end in which nothing happened for longer than quiet,
// or, for the stretch that is still open, longer than tail.
func holes(had []span, start, end time.Time, quiet, tail time.Duration) (out []span) {
	had = append([]span(nil), had...)
	sort.Slice(had, func(i, j int) bool { return had[i].from.Before(had[j].from) })
	at := start
	for _, x := range had {
		if x.from.Sub(at) > quiet {
			out = append(out, span{at, x.from})
		}
		if x.to.After(at) {
			at = x.to
		}
	}
	if end.Sub(at) > tail {
		out = append(out, span{at, end})
	}
	return out
}
