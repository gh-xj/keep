package store

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Look is one part of a source of which put --saw gave the name of everything that was there.
type Look struct {
	Of   string `json:"of,omitempty"` // empty: the whole source
	Seen int    `json:"seen"`

	counts bool // worked out by judge: what this look did not see is gone
}

// sawPath holds how the list differs from the one before: "+ name" is there now, "- name" no longer.
const sawPath = "saw.txt"

// within: ann is the object ann or the folder ann; raw__* is every name that begins with raw__.
func (s *Source) within(of, name string) bool {
	if start, open := strings.CutSuffix(of, "*"); open || of == "" {
		return strings.HasPrefix(name, start)
	}
	return name == of || strings.HasPrefix(name, strings.TrimSuffix(of, "/")+"/") || s.Kind == Rows && strings.HasPrefix(name, of+"#")
}

// looks reads --of, and says that --saw was given.
func (o *PutOptions) looks() (looks []Look, err error) {
	if o.Saw == nil && len(o.Of) == 0 {
		return nil, nil
	}
	if o.Saw == nil || slices.Contains(o.Of, "") || o.Partial && len(o.Of) == 0 {
		return nil, ErrUsage{"--of names the parts that the list of --saw has, and with --partial it is needed"}
	}
	for _, of := range o.Of {
		looks = append(looks, Look{Of: of})
	}
	if len(looks) == 0 {
		looks = []Look{{}}
	}
	return looks, nil
}

// listedSince refuses a list that is older than the last one: each says only how it differs from the one before it.
func listedSince(all []*arrival, taken time.Time, zone *time.Location) error {
	for _, a := range all {
		if len(a.Looks) > 0 && a.Taken.After(taken) {
			return ErrUsage{fmt.Sprintf("--saw: a list that was read later, at %s, is there already, and lists count in their order. Leave out --saw to hand over the files alone. %s", a.Taken.In(zone).Format(Printed), nothingStored)}
		}
	}
	return nil
}

// checkOwed says how much was seen and never handed over; no name is printed.
func (s *Source) checkOwed(r *Report, all []*arrival, bad []problem) {
	if !slices.ContainsFunc(all, func(a *arrival) bool { return len(a.Looks) > 0 }) || s.unsure(all, bad) != "" {
		return
	}
	n, held := 0, s.held(all)
	_, told := s.names(all)
	for name, x := range told {
		if x.State != "gone" && !held[name] {
			n++
		}
	}
	if n > 0 {
		r.note("on the list of what is at the source, and never handed over: %d; keep latest %s --gone names them", n, s.Name)
	}
}

// stageSaw counts what was seen in each part and stores how the list differs from the one before.
func (s *Source) stageSaw(r *Record, all []*arrival, list []byte, stage string, sums map[string]string) error {
	before, _ := s.names(all)
	now, differs := map[string]bool{}, []string{}
	for _, n := range strings.Split(string(list), "\n") {
		if n == "" || now[n] {
			continue
		}
		for i := range r.Looks {
			if s.within(r.Looks[i].Of, n) {
				r.Looks[i].Seen++
				now[n] = true
			}
		}
		if !now[n] {
			return ErrUsage{fmt.Sprintf("the list has %q, which is in no part that --of names", n)}
		}
		if !before[n] {
			differs = append(differs, "+ "+n)
		}
	}
	for n, there := range before {
		if there && !now[n] && slices.ContainsFunc(r.Looks, func(l Look) bool { return s.within(l.Of, n) }) {
			differs = append(differs, "- "+n)
		}
	}
	if len(differs) == 0 {
		return nil
	}
	slices.Sort(differs)
	b := []byte(strings.Join(differs, "\n") + "\n")
	sums[sawPath] = hash(b)
	return writeNew(filepath.Join(stage, sawPath), b, 0o400)
}

// judge finds the looks that count: none with a part that failed, and none that saw less than half of
// what the last one that counts saw in the same part. few has, by part, the first of those since then:
// its arrival, what it saw, and what there had been.
func (s *Source) judge(all []*arrival) (few map[string][3]int) {
	few = map[string][3]int{}
	last := map[string]int{}
	for _, a := range inOrder(all) {
		if len(a.Failed) > 0 {
			continue
		}
		for i, l := range a.Looks {
			if was := last[l.Of]; l.Seen*2 < was && !s.explains(a.Arrival) {
				if few[l.Of][0] == 0 {
					few[l.Of] = [3]int{a.Arrival, l.Seen, was}
				}
				continue
			}
			a.Looks[i].counts, last[l.Of] = true, l.Seen
			delete(few, l.Of)
		}
	}
	return few
}

func (s *Source) checkLooks(r *Report, all []*arrival) {
	few := s.judge(all)
	for _, of := range slices.Sorted(maps.Keys(few)) {
		n := few[of]
		p := r.add(FewSeen, "arrival %d saw less than half of what had been there: %d instead of %d", n[0], n[1], n[2])
		p.Arrival, p.Count = n[0], n[2]-n[1]
		r.Hints = append(r.Hints, fmt.Sprintf("a look that sees it again settles that; if so little is right, add under explained: in %s:  - {arrival: %d, why: \"...\"}", s.yaml(), n[0]))
	}
}

// Sight is what the looks say of one name.
type Sight struct {
	State string    `json:"state"` // gone, back, or owed: it is there, and its bytes never came
	Since time.Time `json:"since"` // the first look that says so
	Name  string    `json:"name"`
}

// names adds up the lists. there is the last one, whichever arrival brought it: the next was compared
// with it, also when that arrival is void now. told is what the looks that count make of each name.
func (s *Source) names(all []*arrival) (there map[string]bool, told map[string]Sight) {
	there, told = map[string]bool{}, map[string]Sight{}
	s.judge(all)
	open := map[string]bool{} // it changed, and no look that counts has spoken of it since
	for _, a := range all {
		b, _ := a.readKept(sawPath) // check tells of damage; the next list then differs from what can be read
		for _, l := range strings.Split(string(b), "\n") {
			if sign, n, ok := strings.Cut(l, " "); ok {
				there[n], open[n] = sign == "+", true
			}
		}
		for n := range open {
			if !slices.ContainsFunc(a.Looks, func(l Look) bool { return l.counts && s.within(l.Of, n) }) {
				continue
			}
			delete(open, n)
			was, known := told[n]
			switch here := there[n]; {
			case here && !known:
				told[n] = Sight{"", a.Taken.In(s.Loc), n}
			case here && was.State == "gone":
				told[n] = Sight{"back", a.Taken.In(s.Loc), n}
			case !here && known && was.State != "gone":
				told[n] = Sight{"gone", a.Taken.In(s.Loc), n}
			}
		}
	}
	return there, told
}

// held gives the name of everything that was handed over; a folder is held when something in it is.
func (s *Source) held(all []*arrival) map[string]bool {
	out := map[string]bool{}
	for _, a := range inOrder(all) {
		for _, m := range a.Set {
			for p := m.Path; p != "."; p = path.Dir(p) {
				out[p] = true
			}
		}
	}
	for _, o := range objects(all) {
		if s.Kind == Files {
			break
		}
		past, _, _, _ := s.history(all, o, false) // what is damaged is not held; check tells of it
		for _, p := range past {
			for _, r := range p.rows {
				if values := strings.Split(r.id, "\x00"); r.whole { // the fields, then each value after a letter for its kind
					for i := range values {
						values[i] = values[i][min(1, len(values[i])):]
					}
					out[o+"#"+strings.Join(values[1:len(values)-1], ",")] = true
				}
			}
		}
	}
	return out
}

// Gone lists what is no longer at the source, what came back, and what was seen and never handed over.
func (h *Home) Gone(name, of string) (out []Sight, err error) {
	s, err := h.Open(name)
	if err != nil {
		return nil, err
	}
	all, bad, err := s.load()
	if err != nil {
		return nil, ErrUnreached{err}
	}
	if err := s.understood(all); err != nil {
		return nil, err
	}
	if why := s.unsure(all, bad); why != "" {
		return nil, fmt.Errorf("%s, so what was there is not known; run keep check", why)
	}
	held := s.held(all)
	_, told := s.names(all)
	if len(told) == 0 {
		return nil, ErrUnreached{errors.New("nobody has said yet what is at the source; put --saw does")}
	}
	for _, n := range slices.Sorted(maps.Keys(told)) {
		if x := told[n]; s.within(of, n) {
			if x.State != "" {
				out = append(out, x)
			}
			if x.State != "gone" && !held[n] {
				out = append(out, Sight{"owed", x.Since, n})
			}
		}
	}
	return out, nil
}
