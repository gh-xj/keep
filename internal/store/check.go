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
	"sync"
	"time"
)

// Report is what check found in one source. Each problem is one line that changes only when the problem does.
type Report struct {
	Name     string
	Problems []Problem
	Notes    []string
	Hints    []string // what to write where, for whoever repairs it
	Next     time.Time
	Known    int     // holes that source.yaml explains
	Source   *Source `json:"-"`
	LastLook time.Time
	Oldest   time.Time
	Newest   time.Time // rows: the newest item; files: the end of the newest period covered
	Arrivals int
	Items    int
	Bytes    int64
	InPart   time.Time // the newest look, when nobody has looked at all of it yet
	Unread   int       // large files that were not read this time
	Since    string    // the day since which each of those was read, "" when one never was
	Checked  time.Time // when all this was found
	Pointed  int       // files that are only pointed at
	Away     int       // of these, not looked at: the disk is not attached, or it cannot be read
	Blind    bool      // nothing of it could be looked at
}

func (r *Report) note(f string, a ...any) { r.Notes = append(r.Notes, fmt.Sprintf(f, a...)) }

type span struct{ from, to time.Time }

// CheckAll looks at the given sources, or at every one, and never stops at the first bad one.
// full reads every byte; otherwise large files are read again after a month.
func (h *Home) CheckAll(names []string, full bool) (out []*Report, err error) {
	return h.each(names, 1, func(name string) *Report { return h.look(name, full) })
}

// each goes through the sources, so many at a time; the reports come in the order of the names.
func (h *Home) each(names []string, atOnce int, look func(name string) *Report) (out []*Report, err error) {
	if len(names) == 0 {
		if names, err = h.Names(); err != nil {
			return nil, err
		}
		for _, n := range h.unlisted() {
			r := &Report{Name: n, Checked: h.Now()}
			r.add(NotListed, "it is not in the list of sources, so nobody checks it; declare it again to put it back")
			out = append(out, r)
		}
	}
	found, places, done := make([]*Report, len(names)), make(chan bool, atOnce), sync.WaitGroup{}
	for i, n := range names {
		places <- true
		done.Go(func() {
			found[i] = look(n)
			<-places
		})
	}
	done.Wait()
	return append(out, found...), nil
}

func (h *Home) check(name string, full bool) *Report {
	r := &Report{Name: name, Checked: h.Now()}
	s, err := h.Open(name)
	if err != nil {
		r.blind(err)
		if errors.Is(err, errGone) {
			r.Hints = append(r.Hints, h.written(r.Name)...)
		}
		return r
	}
	r.Source = s
	all, bad, err := s.load()
	if err != nil {
		r.Blind = true
		r.add(Unreadable, "its arrivals cannot be read")
		return r
	}
	for _, p := range bad {
		if p.arrival == 0 {
			r.add(Foreign, "%s", p.text)
		} else if s.voided(p.arrival) {
			r.note("arrival %d is void, and %s", p.arrival, p.text)
		} else {
			r.add(Altered, "arrival %d: %s", p.arrival, p.text).Arrival = p.arrival
		}
	}
	r.Arrivals = len(all)
	h.checkFiles(s, r, all, full)
	s.checkDeclaration(r, all, h.Now())
	s.checkDoubts(r, all, h.Now())
	checkWaivers(r, all)
	s.checkMaybe(r, all)
	s.checkLooks(r, all)
	s.checkOwed(r, all, bad)
	s.checkPointers(r, all, h.Now(), full)
	s.checkSilence(r, all, h.Now())
	return r
}

func oneLine(err error) string { return strings.Join(strings.Fields(err.Error()), " ") }

// checkFiles compares the disk with the records: missing, changed and extra files, missing arrivals, plain text in git.
func (h *Home) checkFiles(s *Source, r *Report, all []*arrival, full bool) {
	lost, void := s.missing(all)
	for _, n := range lost {
		r.add(Lost, "arrival %d is missing", n).Arrival = n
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
			r.add(Unreadable, "arrival %d: some of its files cannot be read", a.Arrival).Arrival = a.Arrival
		}
		for _, c := range []struct {
			n    int
			code Code
			text string
		}{{missing, Lost, "missing"}, {changed, Altered, "changed"}, {extra, Foreign, "not put there by keep"}} {
			if c.n > 0 {
				p := r.add(c.code, "arrival %d: files %s: %d", a.Arrival, c.text, c.n)
				p.Arrival, p.Count = a.Arrival, c.n
			}
		}
	}
	if forgot != nil {
		r.cannotRemember(forgot)
	}
	for _, n := range s.edited(all) {
		r.add(Altered, "arrival %d: its record was changed", n).Arrival = n
	}
	top := 0
	if len(all) > 0 {
		top = all[len(all)-1].Arrival
	}
	if s.lastNumber < top {
		r.add(LastBehind, ".last is gone or behind, so a lost newest arrival would not show; the next put writes it again")
	}
	if n := s.ahead(max(s.lastNumber, top)); n > 0 {
		r.add(NoSuchArrival, "source.yaml has a line for arrival %d, which does not exist", n).Arrival = n
	}
	for _, a := range all {
		gone := 0
		set := a.Set
		if a.Run != nil && a.Run.Script != nil && a.Run.Script.At != "" {
			set = append(set[:len(set):len(set)], Member{At: a.Run.Script.At, SHA256: a.Run.Script.SHA256})
		}
		for _, m := range set {
			if have[m.At] != m.SHA256 && !strings.HasPrefix(m.At, number(a.Arrival)+"/") {
				gone++
			}
		}
		if gone > 0 && !a.void {
			p := r.add(Lost, "arrival %d: files it shares with an earlier arrival are missing or changed: %d", a.Arrival, gone)
			p.Arrival, p.Count = a.Arrival, gone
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
			r.add(Foreign, "something in its folder was not put there by keep")
			break
		}
	}
	if n, err := inPlainGit(s.Folder, places); err != nil {
		r.add(GitUnknown, "%s", err)
	} else if n > 0 {
		r.add(PlainInGit, "git would hold its files in plain text")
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
			r.add(KindChanged, "kind went from %s to %s; that cannot change, declare a new source instead", a.Declared.Kind, s.Kind)
			return
		}
	}
	for _, f := range []field{
		{"every", s.Every, func(d Declared) string { return d.Every }, looser},
		{"due", s.declared().due(), s.dueThen, looser},
		{"quiet", s.Quiet, func(d Declared) string { return d.Quiet }, func(now, was string) bool {
			if s.Kind == Files && was == "" { // it was not allowed at all
				return now != ""
			}
			return looser(now, was) && (s.Kind == Rows || now != "")
		}},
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
				r.add(UnexplainedChange, "%s went from %s to %s without a changed line that says when and why", f.what, orNone(was), orNone(f.now))
				r.Hints = append(r.Hints, fmt.Sprintf("if that was meant, add under changed: in %s:  - {what: %s, from: %q, to: %q, on: %s, why: ...}", s.yaml(), f.what, orNone(was), f.now, now.In(s.Loc).Format(time.DateOnly)))
				break
			}
		}
	}
	if s.Kind == Rows && s.Quiet == "none" {
		r.note("quiet is none: a silence of any length passes")
	}
	if s.Every == "none" && s.Due == "" {
		r.note("every is none: nobody has to look, and what is missing at the end is not reported")
	} else if s.Every == "none" {
		r.note("every is none: nobody has to look")
	}
	if s.Due == "none" {
		r.note("due is none: what is missing at the end is not reported")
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
	mark := func(a *arrival, what string, n int) {
		p := r.add(Marked, "arrival %d is marked: %s", a.Arrival, what)
		if p.Arrival, p.Count = a.Arrival, n; n > 0 {
			p.Text += fmt.Sprintf(": %d", n)
		}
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
			mark(a, shrunk, n)
		}
		if s.explains(a.Arrival) {
			continue
		}
		if a.Put.After(now.Add(5 * time.Minute)) {
			mark(a, "it was stored later than now, so the clock was wrong then or is now", 0)
		}
		for _, d := range a.Doubts {
			if d.What != shrunk {
				mark(a, d.What, d.Count)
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
			r.add(Lost, "rows that were seen again are no longer there: %d", lost).Count = lost
		}
		if shared > 0 {
			r.add(IDNotUnique, "id is now %s, and different rows share one: %d; latest gives only one of each", strings.Join(s.ID, ","), shared).Count = shared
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
// slack is how far an explained line may be beside what it explains.
const slack = 2 * time.Hour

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
	had, nothing := s.contents(r, all), s.nothings(all)
	if look == nil {
		if s.Every != "none" {
			r.add(NotLooked, "nobody has looked yet")
		}
		if len(order) > 0 {
			r.InPart = order[len(order)-1].Taken
		}
		return
	}
	r.LastLook = look.Taken
	s.checkOverdue(r, all, now)
	if len(failed) > 0 {
		r.add(PartsNotRead, "the last look could not read all parts; parts not read: %d", len(failed)).Count = len(failed)
		r.Hints = append(r.Hints, fmt.Sprintf("which parts: failed in %s", filepath.Join(look.dir, "record.json")))
	}

	allowed := func(x span, last bool) time.Duration { // the longest stretch without anything that is still normal
		quiet, rings, _ := ParseSpan(s.quietAt(x.to))
		if s.Kind == Files {
			// Periods follow each other. 23h: a day when clocks change.
			if quiet, rings = 23*time.Hour-1, true; last {
				quiet, rings, _ = ParseSpan(s.declared().due())
			}
		}
		if !rings {
			return 1 << 62
		}
		return quiet
	}
	if s.Kind == Files {
		for _, a := range all { // files without a period: there is nothing to miss
			if len(had)+len(nothing) == 0 && !a.void && !a.Run.Failed() && len(a.Set) > 0 && a.Covers == "" {
				return
			}
		}
	}
	start := order[0].Taken
	if len(had) > 0 {
		start = had[0].from
	}
	for _, x := range nothing {
		if x.from.Before(start) {
			start = x.from
		}
	}
	if s.From != "" {
		if start, _ = ParseMoment(s.From, s.Loc); start.After(look.Taken) {
			r.add(FromTooLate, "from is later than the last look, so nothing is checked")
		}
	}
	raw := holes(append(spans(nothing), had...), start, look.Taken, allowed)
	var long []span
	for _, x := range onlySaid(had, nothing, start) {
		if s.tooLong(x) {
			long = append(long, span{x.from, x.end})
		}
	}
	anew := s.restarts(had, nothing, start)
	had = append(had, anew...)
	filled := slices.Clone(had)
	for _, e := range s.Explained {
		if e.Arrival > 0 {
			continue
		}
		from, to, _ := ParsePeriod(e.From+".."+e.To, s.Loc)
		touches, fits, inside := false, slices.Contains(anew, span{from, to}), false
		for _, x := range raw {
			if from.Before(x.to) && to.After(x.from) {
				touches = true
				fits = fits || !from.Before(x.from.Add(-slack)) && !to.After(x.to.Add(slack))
			}
		}
		for _, x := range long {
			if from.Before(x.to) && to.After(x.from) {
				touches = true
				inside = inside || !from.Before(x.from.Add(-slack)) && !to.After(x.to.Add(slack))
			}
		}
		switch {
		case fits:
			filled = append(filled, span{from, to})
			r.Known++
			r.Notes = append(r.Notes, fmt.Sprintf("known hole from %s to %s: %s", e.From, e.To, e.Why))
		case inside:
			r.note("the explained line from %s to %s is for a part in the middle of a time when only \"nothing\" was said, and does not explain the rest", e.From, e.To)
		case touches:
			why := "write one line per hole"
			if len(nothing) > 0 {
				why = "or a time for which something came since; write one line per hole, as long as that is"
			}
			s.during(r.add(ExplainedTooWide, "the explained line from %s to %s covers more than one hole; %s", e.From, e.To, why), span{from, to})
		default:
			r.Notes = append(r.Notes, fmt.Sprintf("the explained line from %s to %s matches no hole any more", e.From, e.To))
		}
	}
	s.checkNothing(r, had, onlySaid(had, nothing, start))
	for _, x := range holes(append(spans(nothing), filled...), start, look.Taken, allowed) {
		from, to := s.showPeriod(x)
		open := x.to.Equal(look.Taken)
		code, word, why := Silent, "silent", " (quiet "+s.quietAt(x.to)+")"
		if s.Kind == Files {
			code, word, why = NoData, "no data", ""
			if open {
				from, _ = s.showPeriod(span{x.from, x.from})
				if why = " (every " + s.Every + ")"; s.Due != "" {
					why = " (due " + s.Due + ")"
				}
			}
		}
		if open {
			r.add(code, "%s from %s until now%s", word, from, why).From = x.from
			continue
		}
		s.during(r.add(code, "%s from %s to %s%s", word, from, to, why), x)
		if len(r.Hints) < 3 {
			r.Hints = append(r.Hints, fmt.Sprintf("if the hole cannot be filled and you know why, add under explained: in %s:  - {from: %q, to: %q, why: ...}", s.yaml(), from, to))
		}
	}
}

// checkOverdue says when somebody has to look again, and that nobody did.
func (s *Source) checkOverdue(r *Report, all []*arrival, now time.Time) {
	if every, rings, _ := ParseSpan(s.Every); rings {
		if r.Next = r.LastLook.Add(every); now.After(r.Next) {
			r.add(NotLooked, "nobody looked since %s (every %s)", s.show(r.LastLook), s.Every).From = r.LastLook
			if slices.ContainsFunc(all, func(a *arrival) bool { return !a.void && !a.Partial && a.Put.After(r.Next) }) {
				none := " --covers none"
				if s.Kind == Rows {
					none = ""
				}
				r.Hints = append(r.Hints, fmt.Sprintf("something was handed over since, but it had been read before that (--taken), so it says nothing about now. Look, and put what is there; or, if there is nothing new:  keep put %s --nothing%s", s.Name, none))
			}
		}
	}
}

// show prints a moment in the zone of the source; a period of whole days is printed as days, both included.
func (s *Source) show(t time.Time) string { return t.In(s.Loc).Format(Printed) }

func (s *Source) wholeDays(x span) bool {
	midnight := func(t time.Time) bool { return t.In(s.Loc).Format("150405.000") == "000000.000" }
	return midnight(x.from) && midnight(x.to)
}

func (s *Source) showPeriod(x span) (from, to string) {
	a, b := x.from.In(s.Loc), x.to.In(s.Loc)
	if s.wholeDays(x) {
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
