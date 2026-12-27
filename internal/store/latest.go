package store

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// look is the fingerprint of a set: same paths, same bytes.
func (r *Record) look() string {
	m := map[string]string{}
	for _, f := range r.Set {
		m[f.Path] = f.SHA256
	}
	return hash(formatSums(m))
}

func (s *Source) accepted(all []*arrival) map[string]bool {
	ok := map[string]bool{}
	for _, a := range all {
		for _, e := range s.Explained {
			if e.Arrival == a.Arrival && a.raw != nil {
				ok[a.look()] = true
			}
		}
	}
	return ok
}

func (r *Record) marked(what string) bool {
	for _, d := range r.Doubts {
		if d.What == what {
			return true
		}
	}
	return false
}

// current is the newest complete set nobody has a doubt about.
func (s *Source) current(all []*arrival) (good *arrival) {
	fine := s.accepted(all)
	for _, a := range inOrder(all) {
		if len(a.Set) > 0 && !a.Partial && (!a.marked(shrunk) || fine[a.look()]) {
			good = a
		}
	}
	return good
}

type Latest struct {
	Objects, Items, Left int // Left: lines that are not JSON, which a reader cannot use
	Arrival, Marked      int // files: the arrival given, and a newer one passed over
}

// Latest gives the current state of a source: one object to w, or everything into an empty folder.
func (h *Home) Latest(name, object, to string, w io.Writer) (l Latest, err error) {
	s, err := h.Open(name)
	if err != nil {
		return l, err
	}
	all, _, err := s.load()
	if err != nil {
		return l, err
	}
	for _, a := range all {
		if a.raw == nil && !a.void {
			return l, fmt.Errorf("arrival %d cannot be read, so what is current is not known; run keep check", a.Arrival)
		}
	}
	if to != "" {
		if left, err := os.ReadDir(to); err == nil && len(left) > 0 {
			return l, fmt.Errorf("%s is not empty", to)
		}
		if to, err = filepath.Abs(to); err != nil {
			return l, err
		}
		if strings.HasPrefix(to+"/", s.Folder+"/") {
			return l, errors.New("that is inside the folder of the source")
		}
		if err := os.MkdirAll(to, 0o700); err != nil {
			return l, err
		}
	}
	put := func(name string, b []byte) error {
		if to == "" {
			_, err := w.Write(b)
			return err
		}
		p := filepath.Join(to, filepath.FromSlash(name))
		return errors.Join(os.MkdirAll(filepath.Dir(p), 0o700), os.WriteFile(p, b, 0o600))
	}
	found := false
	if s.Kind == Files {
		good := s.current(all)
		if good == nil {
			return l, errors.New("there is no set to give")
		}
		l.Arrival = good.Arrival
		order := inOrder(all)
		if last := order[len(order)-1]; last.marked(shrunk) && last != good && !s.accepted(all)[last.look()] {
			l.Marked = last.Arrival
		}
		at := map[string]*arrival{}
		for _, a := range all {
			at[number(a.Arrival)] = a
		}
		for _, m := range good.Set {
			if object != "" && m.Path != object {
				continue
			}
			found = true
			n, p, _ := strings.Cut(m.At, "/")
			if at[n] == nil || at[n].sums[p] != m.SHA256 {
				return l, fmt.Errorf("arrival %d: a kept file is missing or was changed; run keep check", good.Arrival)
			}
			b, err := at[n].readKept(p)
			if err != nil {
				return l, err
			}
			if err := put(m.Path, b); err != nil {
				return l, err
			}
			l.Objects++
		}
	} else {
		order := inOrder(all)
		for _, o := range objects(order) {
			if object != "" && o != object {
				continue
			}
			found = true
			rows, err := s.kept(order, o)
			if err != nil {
				return l, err
			}
			rows, left := currentRows(rows)
			var b []byte
			for _, r := range rows {
				b = append(append(b, r.line...), '\n')
			}
			if err := put(o+rowsExt, b); err != nil {
				return l, err
			}
			l.Objects++
			l.Items += len(rows)
			l.Left += left
		}
	}
	if object != "" && !found {
		return l, fmt.Errorf("%s holds nothing called %q", s.Name, object)
	}
	return l, nil
}

// currentRows gives every item once, as last read, ordered by when it happened.
func currentRows(kept []row) (out []row, left int) {
	place := map[string]int{}
	for _, r := range kept {
		if !r.json {
			left++
			continue
		}
		if i, ok := place[r.id]; ok {
			out[i] = r
			continue
		}
		place[r.id] = len(out)
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Before(out[j].at) })
	return out, left
}
