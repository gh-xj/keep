package store

import (
	"bufio"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"
)

// Waiver is a listed field that was let through the door for one arrival, because somebody said
// that its value is no login, and why. The value is never written down.
type Waiver struct {
	Field string `json:"field"` // as it was named
	Why   string `json:"why"`
}

type waivers struct {
	given map[string]Waiver // by the name as the door compares it
	used  map[string]bool
	table bool // a field that was let through heads a column, whose values nobody looked at
	told  bool // a reason repeats the value, and it would be written down
}

// readWaivers reads --not-a-login FIELD=WHY.
func readWaivers(given []string) (*waivers, error) {
	w := &waivers{given: map[string]Waiver{}, used: map[string]bool{}}
	for _, g := range given {
		field, why, _ := strings.Cut(g, "=")
		if why = strings.TrimSpace(why); why == "" || why == "WHY" || !canHoldLogin(ownName(field)) && !slices.Contains([]string{"auth", inAnAddress}, field) && !slices.ContainsFunc(forms, func(f form) bool { return plainName(f.label) == plainName(field) }) {
			return nil, ErrUsage{"--not-a-login takes FIELD=WHY: a field that keep refused, and why its value is no login"}
		}
		w.given[plainName(ownName(field))] = Waiver{field, why}
	}
	return w, nil
}

// pass says whether this field is let through, and remembers that it was needed. No reason may hold the
// value of any field that is let through, because it would be written down.
func (w *waivers) pass(name, value string) bool {
	n := plainName(name)
	if _, ok := w.given[n]; !ok {
		return false
	}
	w.table = w.table || value == ""
	if w.tells(value) {
		return false
	}
	w.used[n] = true
	return true
}

// tells says that a reason has a value in it, which would be written down with it.
func (w *waivers) tells(value string) bool {
	if len(w.given) == 0 {
		return false
	}
	for _, part := range append(strings.FieldsFunc(value, between), strings.TrimSpace(value)) {
		for _, x := range w.given {
			if len(part) >= shortest && strings.Contains(x.Why, part) {
				w.told = true
				return true
			}
		}
	}
	return false
}

func between(r rune) bool { return strings.ContainsRune(" \t\r\n\"'`;,=:&()", r) }

// repeats says that a reason has a word that is no word and is also in this file: in a table nobody
// can tell which value belongs to the field.
func (w *waivers) repeats(path string) bool {
	var odd []string
	for n := range w.used {
		for _, part := range strings.FieldsFunc(w.given[n].Why, between) {
			if part = strings.TrimRight(part, ".!?"); len(part) >= shortest {
				if strings.ContainsAny(part, "0123456789") {
					odd = append(odd, part)
				}
			}
		}
	}
	if len(odd) == 0 && !w.table {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer f.Close()
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadString('\n')
		hit := slices.ContainsFunc(odd, func(o string) bool { return strings.Contains(line, o) })
		if w.table && !hit { // here a whole cell counts, also when it is words; not the name of the field
			hit = slices.ContainsFunc(strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(",;\t\r\n", r) }), func(c string) bool {
				c = strings.Trim(c, " \"'")
				return len(c) >= shortest && !isCredentialName(c) && slices.ContainsFunc(slices.Collect(maps.Values(w.given)), func(x Waiver) bool { return strings.Contains(x.Why, c) })
			})
		}
		if hit {
			w.told = true
			return true
		}
		if err != nil {
			return false
		}
	}
}

// split gives what was let through, and the names that nothing needed.
func (w *waivers) split() (used []Waiver, unused []string) {
	for n, x := range w.given {
		if w.used[n] {
			used = append(used, x)
		} else {
			unused = append(unused, x.Field)
		}
	}
	sort.Slice(used, func(i, j int) bool { return used[i].Field < used[j].Field })
	sort.Strings(unused)
	return used, unused
}

// checkWaivers shows at every check what was let through. It is a note, not a problem.
func checkWaivers(r *Report, all []*arrival) {
	for _, a := range all { // void ones too: the bytes are still there
		for _, x := range a.NotALogin {
			r.note("arrival %d: the field %q was let through as no login", a.Arrival, x.Field)
		}
	}
}
