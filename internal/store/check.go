package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

// Report is what check found in one source. Each problem is one line that changes only when the problem does.
type Report struct {
	Name     string
	Problems []string
	Notes    []string
	Hints    []string // what to write where, for whoever repairs it
	Next     time.Time
	Known    int // holes that source.yaml explains
	Source   *Source
	LastLook time.Time
	Oldest   time.Time
	Newest   time.Time // rows: the newest item; files: the end of the newest period covered
	Arrivals int
	Items    int
	Bytes    int64
	InPart   time.Time // the newest look, when nobody has looked at all of it yet
	Unread   int       // large files that were not read this time
	Since    string    // the day since which each of those was read, "" when one never was
}

func (r *Report) add(f string, a ...any) { r.Problems = append(r.Problems, fmt.Sprintf(f, a...)) }

func (r *Report) note(f string, a ...any) { r.Notes = append(r.Notes, fmt.Sprintf(f, a...)) }

type span struct{ from, to time.Time }

// CheckAll looks at the given sources, or at every one, and never stops at the first bad one.
// full reads every byte; otherwise large files are read again after a month.
func (h *Home) CheckAll(names []string, full bool) (out []*Report, err error) {
	if len(names) == 0 {
		if names, err = h.Names(); err != nil {
			return nil, err
		}
		for _, n := range h.unlisted() {
			out = append(out, &Report{Name: n, Problems: []string{"it is not in the list of sources, so nobody checks it; declare it again to put it back"}})
		}
	}
	for _, n := range names {
		out = append(out, h.check(n, full))
	}
	return out, nil
}

func (h *Home) check(name string, full bool) *Report {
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
		} else if s.voided(p.arrival) {
			r.note("arrival %d is void, and %s", p.arrival, p.text)
		} else {
			r.add("arrival %d: %s", p.arrival, p.text)
		}
	}
	r.Arrivals = len(all)
	h.checkFiles(s, r, all, full)
	s.checkDeclaration(r, all, h.Now())
	s.checkDoubts(r, all, h.Now())
	s.checkLooks(r, all)
	s.checkSilence(r, all, h.Now())
	return r
}

func oneLine(err error) string { return strings.Join(strings.Fields(err.Error()), " ") }

// checkFiles compares the disk with the records: missing, changed and extra files, missing arrivals, plain text in git.
func (h *Home) checkFiles(s *Source, r *Report, all []*arrival, full bool) {
	lost, void := s.missing(all)
	for _, n := range lost {
		r.add("arrival %d is missing", n)
		r.Hints = append(r.Hints, fmt.Sprintf("put arrivals/%s back from a copy; if it is lost for good, add under void: in %s:  - {arrival: %d, why: ...}", number(n), s.yaml(), n))
	}
	for _, n := range void {
		r.note("arrival %d is void and no longer there", n)
	}
	have := map[string]string{} // place relative to arrivals/ -> hash as found
	var places []string
	rest := h.rest(s, r, all, full)
	var forgot error
	for _, a := range all {
		// Known names are asked for one by one, because some disks give a name back in another spelling.
		missing, changed, there := 0, 0, 0
		var unreadable error
		for rel, want := range a.sums {
			p := filepath.Join(a.dir, filepath.FromSlash(rel))
			info, err := os.Lstat(p)
			if err != nil {
				missing++
				continue
			}
			there++
			r.Bytes += info.Size()
			at := number(a.Arrival) + "/" + rel
			skip, big := rest[at]
			if skip {
				have[at] = want
				continue
			}
			sum, err := hashFile(p)
			if big {
				now := read{h.today(), stamp(info)}
				if sum != want {
					now.day = damaged
				}
				if err := h.remember(s, at, now); err != nil && forgot == nil {
					forgot = err
				}
			}
			if err != nil {
				unreadable = err
				continue
			}
			have[at] = sum
			if sum != want {
				changed++
			}
		}
		onDisk := 0
		err := filepath.WalkDir(a.dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			places = append(places, p)
			rel, _ := filepath.Rel(a.dir, p)
			if _, known := a.sums[slash(rel)]; known || !litter(d.Name()) && slash(rel) != "record.json" && slash(rel) != "SHA256SUMS" {
				onDisk++
			}
			return nil
		})
		err = errors.Join(err, unreadable)
		extra := onDisk - there
		if a.void {
			if err != nil || missing+changed+extra > 0 {
				r.note("arrival %d is void, and its files are no longer what was stored", a.Arrival)
			}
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
	if forgot != nil {
		r.cannotRemember(forgot)
	}
	for _, n := range s.edited(all) {
		r.add("arrival %d: its record was changed", n)
	}
	top := 0
	if len(all) > 0 {
		top = all[len(all)-1].Arrival
	}
	if s.lastNumber < top {
		r.add(".last is gone or behind, so a lost newest arrival would not show; the next put writes it again")
	}
	if n := s.ahead(max(s.lastNumber, top)); n > 0 {
		r.add("source.yaml has a line for arrival %d, which does not exist", n)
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
			if litter(e.Name()) {
				continue
			}
			switch e.Name() {
			case "arrivals", "source.yaml", ".last", ".lock", ".incoming":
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
func (s *Source) checkDeclaration(r *Report, all []*arrival, now time.Time) {
	// A line counts when it leads from what was in force then and has a day that has come;
	// the last one has to lead to what is in force now.
	explained := func(what, is, was string) bool {
		from, to := false, false
		for _, c := range s.Changed {
			if on, _ := ParseMoment(c.On, s.Loc); c.What == what && !on.After(now) {
				from, to = from || c.From == was, to || c.To == is
			}
		}
		return from && to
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
	for _, c := range s.Changed {
		r.note("%s was changed from %s to %s on %s: %s", c.What, c.From, c.To, c.On, c.Why)
	}
	for _, a := range all {
		if a.raw != nil && a.Declared.Kind != s.Kind {
			r.add("kind went from %s to %s; that cannot change, declare a new source instead", a.Declared.Kind, s.Kind)
			return
		}
	}
	for _, f := range []field{
		{"every", s.Every, func(d Declared) string { return d.Every }, looser},
		{"quiet", s.Quiet, func(d Declared) string { return d.Quiet }, looser},
		{"from", s.From, func(d Declared) string { return d.From }, func(now, was string) bool {
			if now == "" || now == was {
				return false
			}
			a, _ := ParseMoment(now, s.Loc)
			b, err := ParseMoment(was, s.Loc)
			return was == "" || err != nil || a.After(b)
		}},
		{"id", strings.Join(s.ID, ","), func(d Declared) string { return strings.Join(d.ID, ",") }, differs},
		{"time", s.Time, func(d Declared) string { return d.Time }, differs},
	} {
		for _, a := range all {
			if a.raw == nil {
				continue
			}
			if was := f.was(a.Declared); f.bad(f.now, was) && !explained(f.what, orNone(f.now), orNone(was)) {
				r.add("%s went from %s to %s without a changed line that says when and why", f.what, orNone(was), orNone(f.now))
				r.Hints = append(r.Hints, fmt.Sprintf("if that was meant, add under changed: in %s:  - {what: %s, from: %q, to: %q, on: %s, why: ...}", s.yaml(), f.what, orNone(was), f.now, now.In(s.Loc).Format(time.DateOnly)))
				break
			}
		}
	}
	if s.Kind == Rows && s.Quiet == "none" {
		r.note("quiet is none: a silence of any length passes")
	}
	if s.Every == "none" {
		r.note("every is none: nobody has to look, and what is missing at the end is not reported")
	}
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

func (s *Source) checkDoubts(r *Report, all []*arrival, now time.Time) {
	small := s.shrinks(all)
	mark := func(a *arrival, what string) {
		r.add("arrival %d is marked: %s", a.Arrival, what)
		r.Hints = append(r.Hints, fmt.Sprintf("if that is right after all, add under explained: in %s:  - {arrival: %d, why: ...}   if it is wrong, add under void: the same line", s.yaml(), a.Arrival))
	}
	for _, a := range all {
		if a.void || a.raw == nil {
			continue
		}
		n := 0 // a file that stays small is one problem, said where it began
		for _, m := range a.Set {
			if e := small[memberOf{a.Arrival, m.Path}]; e != nil && e.first == a.Arrival && !e.fine {
				n++
			}
		}
		if n > 0 {
			mark(a, fmt.Sprintf("%s: %d", shrunk, n))
		}
		if s.explains(a.Arrival) {
			continue
		}
		if a.Put.After(now.Add(5 * time.Minute)) {
			mark(a, "it was stored later than now, so the clock was wrong then or is now")
		}
		for _, d := range a.Doubts {
			if d.What != shrunk {
				mark(a, fmt.Sprintf("%s: %d", d.What, d.Count))
			}
		}
	}
}

func (s *Source) yaml() string { return filepath.Join(s.Folder, "source.yaml") }

// contents counts what there is and gives the stretches of time it speaks of.
func (s *Source) contents(r *Report, all []*arrival) (had []span) {
	if s.Kind == Rows {
		lost, shared := 0, 0
		for _, o := range objects(all) {
			past, _, n, _ := s.history(all, o, false) // damage was reported by checkFiles
			lost += n
			items := map[string]bool{}
			for _, p := range past {
				if !slices.Equal(p.from.Declared.ID, s.ID) && !s.explains(p.from.Arrival) {
					shared += differing(p.rows)
				}
				for _, w := range p.rows {
					items[w.id] = true
					if !w.whole || w.at.After(p.from.latestItem()) {
						continue
					}
					if w.at.After(r.Newest) {
						r.Newest = w.at
					}
					if !p.from.Partial { // one chat read alone does not show that the others were
						had = append(had, span{w.at, w.at})
					}
				}
			}
			r.Items += len(items)
		}
		if lost > 0 && len(r.Problems) == 0 {
			r.add("rows that were seen again are no longer there: %d", lost)
		}
		if shared > 0 {
			r.add("id is now %s, and different rows share one: %d; latest gives only one of each", strings.Join(s.ID, ","), shared)
		}
	} else {
		had = s.covering(all)
		r.Items = len(s.current(all))
	}
	for _, x := range had {
		if x.to.After(r.Newest) {
			r.Newest = x.to
		}
	}
	if len(had) > 0 {
		sort.Slice(had, func(i, j int) bool { return had[i].from.Before(had[j].from) })
		r.Oldest = had[0].from
	}
	return had
}

// checkSilence tells three silences apart: nobody looked, a look failed in part, and the source itself has a hole.
func (s *Source) checkSilence(r *Report, all []*arrival, now time.Time) {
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
	had := s.contents(r, all)
	if look == nil {
		if s.Every != "none" {
			r.add("nobody has looked yet")
		}
		if len(order) > 0 {
			r.InPart = order[len(order)-1].Taken
		}
		return
	}
	r.LastLook = look.Taken
	if every, rings, _ := ParseSpan(s.Every); rings {
		if r.Next = look.Taken.Add(every); now.After(r.Next) {
			r.add("nobody looked since %s (every %s)", s.show(look.Taken), s.Every)
		}
	}
	if len(failed) > 0 {
		r.add("the last look could not read all parts; parts not read: %d", len(failed))
		r.Hints = append(r.Hints, fmt.Sprintf("which parts: failed in %s", filepath.Join(look.dir, "record.json")))
	}

	const day = 24 * time.Hour
	allowed := func(x span, last bool) time.Duration { // the longest stretch without anything that is still normal
		quiet, rings, _ := ParseSpan(s.quietAt(x.to))
		if s.Kind == Files {
			// Periods follow each other. The statement of a month comes after the month, so the last
			// stretch may also last as long as the time between two looks. 23h: a day when clocks change.
			if quiet, rings = 23*time.Hour-1, true; last {
				quiet, rings, _ = ParseSpan(s.Every)
				quiet += day
			}
		}
		if !rings {
			return 1 << 62
		}
		return quiet
	}
	if s.Kind == Files {
		for _, a := range all { // files without a period: there is nothing to miss
			if len(had) == 0 && !a.void && len(a.Set) > 0 && a.Covers == "" {
				return
			}
		}
	}
	start := order[0].Taken
	if len(had) > 0 {
		start = had[0].from
	}
	if s.From != "" {
		if start, _ = ParseMoment(s.From, s.Loc); start.After(look.Taken) {
			r.add("from is later than the last look, so nothing is checked")
		}
	}
	const slack = 2 * time.Hour
	raw := holes(had, start, look.Taken, allowed)
	for _, e := range s.Explained {
		if e.Arrival > 0 {
			continue
		}
		from, to, _ := ParsePeriod(e.From+".."+e.To, s.Loc)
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
			r.Known++
			r.Notes = append(r.Notes, fmt.Sprintf("known hole from %s to %s: %s", e.From, e.To, e.Why))
		case touches:
			r.add("the explained line from %s to %s covers more than one hole; write one line per hole", e.From, e.To)
		default:
			r.Notes = append(r.Notes, fmt.Sprintf("the explained line from %s to %s matches no hole any more", e.From, e.To))
		}
	}
	for _, x := range holes(had, start, look.Taken, allowed) {
		from, to := s.showPeriod(x)
		open := x.to.Equal(look.Taken)
		word, why := "silent", " (quiet "+s.quietAt(x.to)+")"
		if s.Kind == Files {
			word, why = "no data", ""
			if open {
				from, _ = s.showPeriod(span{x.from, x.from})
				why = " (every " + s.Every + ")"
			}
		}
		if open {
			r.add("%s from %s until now%s", word, from, why)
			continue
		}
		r.add("%s from %s to %s%s", word, from, to, why)
		if len(r.Hints) < 3 {
			r.Hints = append(r.Hints, fmt.Sprintf("if the hole cannot be filled and you know why, add under explained: in %s:  - {from: %q, to: %q, why: ...}", s.yaml(), from, to))
		}
	}
}

// show prints a moment in the zone of the source; a period of whole days is printed as days, both included.
func (s *Source) show(t time.Time) string { return t.In(s.Loc).Format(Printed) }

func (s *Source) showPeriod(x span) (from, to string) {
	a, b := x.from.In(s.Loc), x.to.In(s.Loc)
	midnight := func(t time.Time) bool { return t.Format("150405.000") == "000000.000" }
	if midnight(a) && midnight(b) {
		return a.Format(time.DateOnly), b.AddDate(0, 0, -1).Format(time.DateOnly)
	}
	return s.show(a), s.show(b)
}

// holes gives the stretches between start and end that are longer than allowed; last is the one still open.
func holes(had []span, start, end time.Time, allowed func(x span, last bool) time.Duration) (out []span) {
	had = append([]span(nil), had...)
	sort.Slice(had, func(i, j int) bool { return had[i].from.Before(had[j].from) })
	at := start
	for _, x := range had {
		if gap := (span{at, x.from}); x.from.Sub(at) > allowed(gap, false) {
			out = append(out, gap)
		}
		if x.to.After(at) {
			at = x.to
		}
	}
	if gap := (span{at, end}); end.Sub(at) > allowed(gap, true) {
		out = append(out, gap)
	}
	return out
}

// quietAt gives the longest normal silence that was declared for that moment: a changed line holds
// from its day on, so allowing more today does not erase what was a hole last month.
func (s *Source) quietAt(t time.Time) string {
	type change struct {
		on   time.Time
		from string
	}
	var lines []change
	for _, c := range s.Changed {
		if c.What == "quiet" {
			on, _ := ParseMoment(c.On, s.Loc)
			lines = append(lines, change{on, c.From})
		}
	}
	sort.SliceStable(lines, func(i, j int) bool { return lines[i].on.After(lines[j].on) })
	quiet := s.Quiet
	for _, c := range lines {
		if !t.Before(c.on) {
			break
		}
		quiet = c.from
	}
	return quiet
}
