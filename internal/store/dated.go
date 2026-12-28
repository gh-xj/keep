package store

import (
	"iter"
	"slices"
	"time"
)

// Where the time of reading comes from, when nobody said it. The time of a file is changed by whoever copies it, so it may be
// no more than the day of a move.
const (
	byFile  = "file"
	perhaps = "perhaps file" // before 0.6.2 --taken file left no trace but that the times are the same
)

func (a *arrival) dated() string {
	if a.TakenFrom != "" {
		return a.TakenFrom
	}
	if a.backfill() && slices.ContainsFunc(a.Set, func(m Member) bool { return m.Modified.Equal(a.Taken) }) {
		return perhaps
	}
	return ""
}

// read says when one file of an arrival was read: with --taken file each has a time of its own.
func (r *Record) read(m Member) time.Time {
	if r.TakenFrom == byFile && m.Modified.Before(r.Taken) {
		return m.Modified
	}
	return r.Taken
}

// readName is read for a file or an object by its name.
func (a *arrival) readName(name string) time.Time {
	for _, m := range a.Set {
		if m.Path == name {
			return a.read(m)
		}
	}
	return a.Taken
}

// ownTime is the time that a file gets when it is written out: that of the original, as in arrivals/. No original is younger
// than its reading; where the record says so it was a copy, and the time of reading is nearer. So put --taken file, which goes
// by it, never takes an old version for a newer one.
func (a *arrival) ownTime(name string, m Member) time.Time {
	for _, x := range a.Set {
		if x.Path == name {
			m = x
		}
	}
	if m.Modified.IsZero() || m.Modified.After(a.Taken) {
		return a.Taken
	}
	return m.Modified
}

// membersInOrder gives the files of all arrivals that count, oldest reading first, each by its own time.
func membersInOrder(all []*arrival) iter.Seq2[*arrival, Member] {
	order, key := ordered(all)
	return func(yield func(*arrival, Member) bool) {
		if !slices.ContainsFunc(order, func(a *arrival) bool { return a.TakenFrom == byFile }) {
			for _, a := range order {
				for _, m := range a.Set {
					if !yield(a, m) {
						return
					}
				}
			}
			return
		}
		type one struct {
			a  *arrival
			m  Member
			at time.Time
		}
		var every []one
		for _, a := range order {
			for _, m := range a.Set {
				at := key[a]
				if own := a.read(m); own.Before(a.Taken) {
					at = own
				}
				every = append(every, one{a, m, at})
			}
		}
		slices.SortStableFunc(every, func(x, y one) int { return x.at.Compare(y.at) })
		for _, x := range every {
			if !yield(x.a, x.m) {
				return
			}
		}
	}
}
