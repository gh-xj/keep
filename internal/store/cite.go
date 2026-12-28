package store

import (
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

var noHash = regexp.MustCompile(`^keep:([a-z0-9][a-z0-9-]*)/(.+)$`)

// WithoutHash says what to type instead of a reference that lacks its hash, or "" when text is something else.
func WithoutHash(text string) string {
	m := noHash.FindStringSubmatch(text)
	if m == nil || strings.Contains(text, " sha256:") {
		return ""
	}
	return fmt.Sprintf("without its sha256 that does not say which version. The newest one: keep latest %s '%s'; with --refs you get the line to cite", m[1], strings.ReplaceAll(m[2], "'", `'\''`))
}

// isRow says that a name is not an object or a folder of a rows source, but a row: OBJECT#ID.
func (s *Source) isRow(all []*arrival, name string) bool {
	return s.Kind == Rows && strings.Contains(name, "#") && !slices.ContainsFunc(objects(all), func(o string) bool {
		return o == name || strings.HasSuffix(name, "/") && strings.HasPrefix(o, name)
	})
}

// rowCalled gives the newest version of the row OBJECT#ID; both may hold a # themselves. Two rows are
// possible: the number 7 and the text "7" are two ids that are written the same.
func (s *Source) rowCalled(all []*arrival, name string) (out []Entry, err error) {
	known, object := objects(all), ""
	for i := strings.LastIndexByte(name, '#'); i > 0; i = strings.LastIndexByte(name[:i], '#') {
		if !slices.Contains(known, name[:i]) {
			continue
		}
		object = name[:i]
		past, err := s.allOf(all, object)
		if err != nil {
			return nil, err
		}
		ids := map[string]bool{}                                                                                   // by any version, because a later one may write 7.0 for 7
		for _, called := range []func(row) string{row.plainID, func(r row) string { return r.name(r.fields()) }} { // the second one is slow
			for _, p := range past {
				for _, r := range p.rows {
					if strings.HasPrefix(r.id, "id:") && !ids[r.id] && called(r) == name[i+1:] {
						ids[r.id] = true
					}
				}
			}
			if len(ids) > 0 {
				break
			}
		}
		if len(ids) > 0 {
			rows, _ := currentRows(past)
			return s.rowEntries(object, slices.DeleteFunc(rows, func(r row) bool { return !ids[r.id] }), past), nil
		}
	}
	if object == "" {
		object, _, _ = strings.Cut(name, "#")
		return nil, ErrUnreached{fmt.Errorf("%s holds no object called %q; keep latest %s lists what there is", s.Name, object, s.Name)}
	}
	return nil, ErrUnreached{fmt.Errorf("%s: %q has no row with the id %q; an id here is: %s", s.Name, object, name[len(object)+1:], strings.Join(s.ID, ","))}
}

// allOf is history for a reader: with anything missing, nobody can say what is current.
func (s *Source) allOf(all []*arrival, object string) ([]reading, error) {
	past, _, lost, err := s.history(all, object, true)
	if err == nil && lost > 0 {
		err = errors.New("rows that were seen again are no longer there; run keep check")
	}
	return past, err
}

// fields gives the names of the fields that make the id of this row, or nil when it has none.
func (r row) fields() []string {
	id, ok := strings.CutPrefix(r.id, "id:")
	if !ok {
		return nil
	}
	names, _, _ := strings.Cut(id, "\x00")
	return strings.Split(names, ",")
}

// plainID is the id as it is compared: what name gives, except for a number written as 7.0 or 1e3.
func (r row) plainID() string {
	values := strings.Split(strings.TrimSuffix(r.id, "\x00"), "\x00")[1:]
	for i, v := range values {
		values[i] = v[min(1, len(v)):] // a letter for its kind comes first
	}
	return strings.Join(values, ",")
}

// rowEntries says of each row how to cite it and which arrival first brought it in these words.
func (s *Source) rowEntries(object string, rows []row, past []reading) (out []Entry) {
	came := map[string]*arrival{}
	for _, p := range past {
		for _, r := range p.rows {
			if a := came[string(r.line)]; a == nil || p.from.Arrival < a.Arrival {
				came[string(r.line)] = p.from
			}
		}
	}
	for _, r := range rows {
		a, name := came[string(r.line)], object+"#"+r.name(r.fields())
		out = append(out, Entry{Name: name, Ref: reference(s.Name, name, hash(r.line)), Bytes: int64(len(r.line)), Arrival: a.Arrival, Taken: a.Taken.In(s.Loc), TakenFrom: a.dated(), By: a.By, Notes: a.Notes, line: r.line})
	}
	return out
}

// callIt reads --name.
func (s *Source) callIt(name string) (string, error) {
	c, ok := inside(name)
	if s.Kind == Rows && ok && (!strings.HasSuffix(c, rowsExt) || c == rowsExt) {
		return "", ErrUsage{"--name: a rows source takes OBJECT.jsonl, and OBJECT is what the rows are cited by, such as chat-ann.jsonl. " + nothingStored}
	}
	if !ok {
		return "", ErrUsage{"--name takes a name inside the source, such as page.txt. " + nothingStored}
	}
	return c, nil
}

// piped puts what comes from standard input into a file, so that it passes the same door as any other.
func (s *Source) piped(o *PutOptions, now time.Time) (in []input, done func(), err error) {
	done = func() {}
	if o.run != nil {
		return o.run.files, done, nil
	}
	n := 0
	for _, p := range o.Paths {
		if p == "-" {
			n++
		}
	}
	if n == 0 && (o.Name == "" || len(o.Paths) > 0) {
		return nil, done, nil
	}
	if n != 1 || o.Name == "" && s.Kind == Rows {
		return nil, done, ErrUsage{"what comes from standard input needs one - and its name: ... | keep put " + s.Name + " --name " + map[string]string{Files: "page.txt", Rows: "OBJECT.jsonl"}[s.Kind] + " -"}
	}
	name := ""
	if o.Name != "" {
		if name, err = s.callIt(o.Name); err != nil {
			return nil, done, err
		}
	}
	f, err := os.CreateTemp("", "keep-") // for this user only
	if err != nil {
		return nil, done, err
	}
	done = func() { _ = os.Remove(f.Name()) }
	size, err := io.Copy(f, o.In)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, done, fmt.Errorf("standard input: %w. %s", err, nothingStored)
	}
	if size == 0 {
		return nil, done, ErrUsage{"standard input was empty; what should have written to it probably failed. " + nothingStored}
	}
	if name == "" {
		from := ""
		for _, n := range o.Notes {
			if v, ok := strings.CutPrefix(n, "from="); ok {
				from = v
			}
		}
		name = nameFor(from, f.Name(), now.In(s.Loc))
	}
	return []input{{from: f.Name(), path: name, piped: true}}, done, nil
}
