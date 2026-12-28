package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// row is one line as handed over, with only as much understood as is needed to recognise it.
type row struct {
	line  []byte
	id    string // what makes it the same item; the bytes themselves when that cannot be read
	same  string // equal for two lines that say the same, whatever the order of their keys
	at    time.Time
	json  bool // it parses
	whole bool // it has the declared id and time
	n     int  // which line of its file it is
}

// parseRow reads a line by the declaration of today, and, where the line lacks its fields, by the
// one it arrived under: a corrected id applies to old rows too, a new field does not undo old ones.
func parseRow(line []byte, zone *time.Location, by ...Declared) row {
	r := row{line: line, id: "bytes:" + string(line), same: string(line)}
	if !json.Valid(line) {
		return r
	}
	r.json = true
	var m map[string]json.RawMessage
	if json.Unmarshal(line, &m) != nil {
		return r
	}
	if utf8.Valid(line) {
		out, _ := sortKeys(line, 0)
		r.same = string(out)
	}
	hasID, hasTime := false, false
	for _, d := range by {
		if !hasID {
			var id string
			if id, hasID = idOf(m, d.ID); hasID {
				r.id = id
			}
		}
		if !hasTime {
			r.at, hasTime = itemTime(string(m[d.Time]), zone)
		}
	}
	r.whole = hasID && hasTime
	return r
}

func idOf(m map[string]json.RawMessage, fields []string) (string, bool) {
	id := "id:" + strings.Join(fields, ",") + "\x00"
	for _, k := range fields {
		v, ok := m[k]
		if !ok || string(v) == "null" {
			return "", false
		}
		id += value(v) + "\x00"
	}
	return id, len(fields) > 0
}

// value makes two spellings of one id equal: "\u00e9" and "é", 1 and 1.0. What it cannot
// normalise without losing something keeps its own spelling.
func value(v json.RawMessage) string {
	if v[0] == '"' {
		var t string
		if utf8.Valid(v) && json.Unmarshal(v, &t) == nil && !strings.ContainsRune(t, utf8.RuneError) {
			return "s" + t
		}
	} else if v[0] == '-' || v[0] >= '0' && v[0] <= '9' {
		_, exp, _ := strings.Cut(strings.ToLower(string(v)), "e")
		if len(exp) <= 3 {
			if n, ok := new(big.Rat).SetString(string(v)); ok {
				return "n" + n.RatString()
			}
		}
	}
	out, _ := sortKeys(v, 0)
	return "j" + string(out)
}

// sortKeys rewrites valid JSON without spaces and with sorted keys. Strings and numbers keep
// their own text, so nothing is decoded and no two different values become one.
func sortKeys(b []byte, i int) ([]byte, int) {
	space := func() {
		for i < len(b) && (b[i] == ' ' || b[i] == '\t' || b[i] == '\n' || b[i] == '\r') {
			i++
		}
	}
	str := func() []byte {
		from := i
		for i++; b[i] != '"'; i++ {
			if b[i] == '\\' {
				i++
			}
		}
		i++
		return b[from:i]
	}
	space()
	switch b[i] {
	case '"':
		return str(), i
	case '{', '[':
		object, end := b[i] == '{', b[i]+2
		var parts [][]byte
		for i++; ; {
			if space(); b[i] == end {
				i++
				break
			}
			if b[i] == ',' {
				i++
				continue
			}
			var part []byte
			if object {
				part = append(append(part, str()...), ':')
				space()
				i++ // the colon
			}
			var v []byte
			v, i = sortKeys(b, i)
			parts = append(parts, append(part, v...))
		}
		if object {
			key := func(p []byte) []byte { k, _ := sortKeys(p, 0); return k } // the leading string
			sort.SliceStable(parts, func(x, y int) bool { return bytes.Compare(key(parts[x]), key(parts[y])) < 0 })
		}
		return append(append([]byte{end - 2}, bytes.Join(parts, []byte{','})...), end), i
	}
	from := i
	for i < len(b) && !bytes.ContainsRune([]byte(" \t\r\n,]}"), rune(b[i])) {
		i++
	}
	return b[from:i], i
}

// lines splits a file into rows. Empty lines carry nothing and are not rows.
func lines(b []byte, zone *time.Location, by ...Declared) (out []row) {
	for n, l := range bytes.Split(b, []byte{'\n'}) {
		if len(bytes.TrimSpace(l)) > 0 {
			r := parseRow(l, zone, by...)
			r.n = n + 1
			out = append(out, r)
		}
	}
	return out
}

const rowsExt = ".jsonl"

func rowsPath(object string) string { return "files/" + object + rowsExt }

// An arrival also says which kept rows it was handed again: one short hash per line, in seen/.
// Without it nobody could tell which version the source gave last, or what a void arrival leaves.
func seenPath(object string) string { return "seen/" + object + ".txt" }

func (r row) mark() string { return hash(r.line)[:16] }

// name is the id as a person would write it: several fields joined with commas.
func (r row) name(fields []string) string {
	var m map[string]json.RawMessage
	_ = json.Unmarshal(r.line, &m)
	var out []string
	for _, f := range fields {
		var t string
		if json.Unmarshal(m[f], &t) != nil {
			t = string(m[f])
		}
		out = append(out, t)
	}
	return strings.Join(out, ",")
}

// objects lists what a rows source holds.
func objects(all []*arrival) (out []string) {
	seen := map[string]bool{}
	for _, a := range all {
		for p := range a.sums {
			o, isFile := strings.CutPrefix(p, "files/")
			if o, ok := strings.CutSuffix(o, rowsExt); isFile && ok && !seen[o] {
				seen[o] = true
				out = append(out, o)
			}
		}
	}
	sort.Strings(out)
	return out
}

// reading is one object in one arrival: everything that was handed over, new or not.
type reading struct {
	from *arrival
	rows []row
}

// history gives the readings of one object that count, oldest first, and every kept line by its
// mark. A damaged file is an error when strict; otherwise what it held counts as not kept.
func (s *Source) history(all []*arrival, object string, strict bool) (out []reading, bytesOf map[string]row, lost int, err error) {
	bytesOf = map[string]row{}
	own := map[*arrival][]row{}
	p := rowsPath(object)
	for _, a := range all { // a void arrival still lends its bytes to a later one that was handed the same row
		if _, ok := a.sums[p]; !ok {
			continue
		}
		b, err := a.readKept(p)
		if err != nil {
			if strict && !a.void {
				return nil, nil, 0, err
			}
			continue
		}
		own[a] = lines(b, a.zone(s), s.declared(), a.Declared)
		for _, r := range own[a] {
			bytesOf[r.mark()] = r
		}
	}
	p = seenPath(object)
	for _, a := range inOrder(all) {
		rows := own[a]
		if _, ok := a.sums[p]; ok {
			b, err := a.readKept(p)
			if err != nil {
				if strict {
					return nil, nil, 0, err
				}
				continue
			}
			for _, m := range strings.Fields(string(b)) {
				if r, ok := bytesOf[m]; ok {
					rows = append(rows, r)
				} else {
					lost++
				}
			}
		}
		if len(rows) > 0 {
			out = append(out, reading{a, rows})
		}
	}
	return out, bytesOf, lost, nil
}

// sift splits what was handed over into lines to store and marks of lines that are kept already.
// When one item comes twice in different words, the marks are the whole hand-over in its order,
// new lines too, because the last one is the current one. order is the mark of each line handed over.
func sift(past []reading, bytesOf map[string]row, handed []row) (add []row, again, order []string, versions, twice int) {
	key := func(r row) string { return r.id + "\x00" + r.same }
	kept := map[string]string{} // id and wording -> mark
	for m, r := range bytesOf {
		kept[key(r)] = m
	}
	known := map[string]bool{}
	for _, p := range past {
		for _, r := range p.rows {
			known[r.id] = true
		}
	}
	marks := map[string]string{}
	for _, r := range handed {
		m, old := kept[key(r)]
		if _, done := marks[key(r)]; !done {
			if !old {
				m = r.mark()
				add = append(add, r)
				if known[r.id] {
					versions++
				}
			} else {
				again = append(again, m)
			}
			marks[key(r)] = m
		}
		order = append(order, marks[key(r)])
	}
	if twice = differing(handed); twice > 0 {
		again = order
	}
	if len(add) == 0 {
		twice = 0 // said when those lines first came
	}
	return add, again, order, versions, twice
}

// differing counts the ids that stand for rows in different words.
func differing(rows []row) (n int) {
	words, counted := map[string]string{}, map[string]bool{}
	for _, r := range rows {
		if was, ok := words[r.id]; ok && was != r.same && !counted[r.id] {
			counted[r.id] = true
			n++
		}
		words[r.id] = r.same
	}
	return n
}

func isGone(err error) bool { return errors.Is(err, fs.ErrNotExist) }

func slash(p string) string { return filepath.ToSlash(p) }

// lacks says why a row has no readable id or time, without giving a value.
func (r row) lacks(d Declared, zone *time.Location) string {
	var m map[string]json.RawMessage
	if json.Unmarshal(r.line, &m) != nil {
		return "it is not JSON, or no object"
	}
	for _, k := range append(slices.Clone(d.ID), d.Time) {
		if v, ok := m[k]; !ok || string(v) == "null" {
			return fmt.Sprintf("no %q in it", k)
		}
	}
	return fmt.Sprintf("%q is no time that can be read; write 2026-03-31T18:00:00-07:00", d.Time)
}
