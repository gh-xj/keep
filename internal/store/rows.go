package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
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
}

func (s *Source) parseRow(line []byte) row {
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
	var id strings.Builder
	for _, k := range s.ID {
		v, ok := m[k]
		if !ok || string(v) == "null" {
			return r
		}
		part, _ := sortKeys(v, 0)
		id.WriteString(string(part) + "\x00")
	}
	r.id = "id:" + id.String()
	r.at, r.whole = itemTime(string(m[s.Time]), s.Loc)
	return r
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
func (s *Source) lines(b []byte) (out []row) {
	for _, l := range bytes.Split(b, []byte{'\n'}) {
		if len(bytes.TrimSpace(l)) > 0 {
			out = append(out, s.parseRow(l))
		}
	}
	return out
}

const rowsExt = ".jsonl"

func rowsPath(object string) string { return "files/" + object + rowsExt }

// kept gives all stored rows of one object, in the order the source was read.
func (s *Source) kept(order []*arrival, object string) (out []row, err error) {
	p := rowsPath(object)
	for _, a := range order {
		if _, ok := a.sums[p]; !ok {
			continue
		}
		b, err := a.readKept(p)
		if err != nil {
			return nil, err
		}
		out = append(out, s.lines(b)...)
	}
	return out, nil
}

// objects lists what a rows source holds.
func objects(order []*arrival) (out []string) {
	seen := map[string]bool{}
	for _, a := range order {
		for p := range a.sums {
			if o, ok := strings.CutSuffix(strings.TrimPrefix(p, "files/"), rowsExt); ok && !seen[o] {
				seen[o] = true
				out = append(out, o)
			}
		}
	}
	sort.Strings(out)
	return out
}

// news picks the lines that are not kept yet. versions counts those whose item was known;
// twice counts items handed over more than once in different words, a sign that id does not name a row.
func news(kept, handed []row, backfill bool) (add []row, versions, twice int) {
	known := map[string]map[string]bool{}
	current := map[string]string{}
	for _, r := range kept {
		if known[r.id] == nil {
			known[r.id] = map[string]bool{}
		}
		known[r.id][r.same] = true
		current[r.id] = r.same
	}
	wordings := map[string]map[string]bool{}
	for _, r := range handed {
		if wordings[r.id] == nil {
			wordings[r.id] = map[string]bool{}
		}
		wordings[r.id][r.same] = true
	}
	counted := map[string]bool{}
	for _, r := range handed {
		had := known[r.id] != nil
		if had && r.same == current[r.id] {
			continue
		}
		// An item that went back to an older wording is a version again; an old export is not.
		if had && known[r.id][r.same] && (backfill || len(wordings[r.id]) > 1) {
			continue
		}
		if had {
			versions++
		} else {
			known[r.id] = map[string]bool{}
		}
		if len(wordings[r.id]) > 1 && !counted[r.id] {
			counted[r.id] = true
			twice++
		}
		known[r.id][r.same] = true
		current[r.id] = r.same
		add = append(add, r)
	}
	return add, versions, twice
}

func isGone(err error) bool { return errors.Is(err, fs.ErrNotExist) }

func slash(p string) string { return filepath.ToSlash(p) }
