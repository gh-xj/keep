package store

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// A source of files may declare quiet: how long "there was nothing" may be said in a row, and nothing else. For so long it
// counts for the period it names. A collector whose login has run out says it every day, so longer than that rings, and what
// was too long stays a problem until somebody explains it, as with any hole.

// said is a period of which somebody said that there was nothing.
type said struct {
	span
	end time.Time // of the period, or of the day on which it was said; span ends at the latest when it was said
}

func (s *Source) nothings(all []*arrival) (out []said) {
	for _, a := range all {
		if a.void || a.raw == nil || !a.Nothing || a.Declared.Quiet == "" || a.Covers == "" || a.Partial || len(a.Failed) > 0 {
			continue
		}
		if from, to, err := ParsePeriod(a.Covers, a.zone(s)); err == nil {
			x := said{span{from, to}, to}
			if to.After(a.Taken) {
				x.to = a.Taken
				if y, m, d := a.Taken.In(s.Loc).Date(); to.After(time.Date(y, m, d+1, 0, 0, 0, 0, s.Loc)) {
					x.end = time.Date(y, m, d+1, 0, 0, 0, 0, s.Loc) // nobody can vouch for the days after it
				}
			}
			out = append(out, x)
		}
	}
	return out
}

// onlySaid gives the stretches for which there is only "nothing": each from its first such period to its last.
func onlySaid(had []span, nothing []said, start time.Time) (out []said) {
	if len(nothing) == 0 {
		return nil
	}
	first, last := nothing[0].from, nothing[0].to
	for _, x := range nothing {
		if x.from.Before(first) {
			first = x.from
		}
		if x.to.After(last) {
			last = x.to
		}
	}
	for _, gap := range holes(had, first, last, func(span, bool) time.Duration { return 0 }) {
		var one *said
		for _, x := range nothing {
			if !x.from.Before(gap.to) || !x.to.After(gap.from) || !x.to.After(start) {
				continue
			}
			x.from = latest(latest(x.from, gap.from), start)
			if x.to.After(gap.to) {
				x.to = gap.to
			}
			if x.end.After(gap.to) && had != nil && slices.ContainsFunc(had, func(h span) bool { return h.from.Equal(gap.to) }) {
				x.end = gap.to
			}
			if one == nil {
				one = &x
				continue
			}
			if x.from.Before(one.from) {
				one.from = x.from
			}
			one.to, one.end = latest(one.to, x.to), latest(one.end, x.end)
		}
		if one != nil {
			out = append(out, *one)
		}
	}
	return out
}

func latest(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// tooLong says that nothing but "nothing" was said for longer than quiet; the hour is that of a day on which clocks change.
func (s *Source) tooLong(x said) bool {
	quiet, _, _ := ParseSpan(s.quietThen(x)) // before it was declared it is 0
	return x.to.Sub(x.from) > quiet+time.Hour || quiet == 0
}

// quietThen is what was allowed in the last second of it, so a quiet that holds from the 3rd is none for the 2nd.
func (s *Source) quietThen(x said) string { return s.quietAt(x.to.Add(-time.Second)) }

func spans(of []said) (out []span) {
	for _, x := range of {
		out = append(out, x.span)
	}
	return out
}

// restarts gives the explained lines after which the count starts anew: those that begin where too long a stretch begins. One
// for a day in the middle explains that day, and not that nothing came before and after it.
func (s *Source) restarts(had []span, nothing []said, start time.Time) (out []span) {
	var lines []span
	for _, e := range s.Explained {
		if from, to, err := ParsePeriod(e.From+".."+e.To, s.Loc); e.Arrival == 0 && err == nil {
			lines = append(lines, span{from, to})
		}
	}
	slices.SortStableFunc(lines, func(a, b span) int { return a.from.Compare(b.from) })
	for _, e := range lines {
		for _, x := range onlySaid(append(slices.Clone(had), out...), nothing, start) {
			if s.tooLong(x) && x.from.Sub(e.from).Abs() <= slack && e.to.After(x.from.Add(slack)) && !e.to.After(x.end.Add(slack)) {
				out = append(out, e)
				break
			}
		}
	}
	return out
}

// checkNothing names every such stretch, and rings for the long ones.
func (s *Source) checkNothing(r *Report, had []span, stretches []said) {
	var days []string
	for _, x := range stretches {
		from, to := s.showPeriod(span{x.from, x.end})
		days = append(days, from+" to "+to)
		if from == to {
			days[len(days)-1] = from
		}
		if !s.tooLong(x) {
			continue
		}
		quiet := orNone(s.quietThen(x))
		if goesOn := !slices.ContainsFunc(had, func(h span) bool { return !h.from.Before(x.to) }); goesOn {
			r.add(OnlyNothing, "only \"nothing\" was said since %s (quiet %s)", from, quiet).From = x.from
		} else {
			s.during(r.add(OnlyNothing, "only \"nothing\" was said from %s to %s (quiet %s)", from, to, quiet), span{x.from, x.end})
		}
		if len(r.Hints) < 6 {
			r.Hints = append(r.Hints, fmt.Sprintf("look at the source yourself: a collector that no longer gets in says \"nothing\" too. If it was true, add under explained: in %s:  - {from: %q, to: %q, why: \"...\"}", s.yaml(), from, to),
				fmt.Sprintf("or, if quiet was longer then, or was taken out since, add under changed: instead:  - {what: quiet, from: ..., to: %s, on: ..., why: \"...\"}", orNone(s.Quiet)))
		}
	}
	if n := len(days) - 3; n > 0 {
		days = append([]string{fmt.Sprintf("%d stretches before", n)}, days[n:]...)
	}
	if len(days) > 0 {
		r.note("\"nothing\" was said for %s; no file shows it", strings.Join(days, ", "))
	}
}
