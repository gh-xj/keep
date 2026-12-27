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

// accepted holds the doubtful files that source.yaml says are right after all, by path and bytes.
func (s *Source) accepted(all []*arrival) map[string]bool {
	ok := map[string]bool{}
	for _, a := range all {
		for _, e := range s.Explained {
			for _, m := range a.Set {
				if e.Arrival == a.Arrival && m.Shrunk {
					ok[m.key()] = true
				}
			}
		}
	}
	return ok
}

func (m Member) key() string { return m.Path + "\x00" + m.SHA256 }

// current gives every file once, by path, as last read; a doubtful version is passed over.
// A file that is no longer at the source is still here: that is what it was kept for.
func (s *Source) current(all []*arrival) map[string]Member {
	fine := s.accepted(all)
	now := map[string]Member{}
	for _, a := range inOrder(all) {
		for _, m := range a.Set {
			if !m.Shrunk || fine[m.key()] {
				now[m.Path] = m
			}
		}
	}
	return now
}

type Latest struct {
	Objects, Items int
	Left           int // lines that are not JSON, which a reader cannot use
	Passed         int // files whose newest version is doubtful, so an older one was given
}

// Latest gives the current state of a source: one object to w, everything into an empty folder,
// or, with neither, the names of what there is.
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
	list := object == "" && to == ""
	if s.Kind == Files {
		now := s.current(all)
		at := map[string]*arrival{}
		newest := map[string]Member{}
		for _, a := range all {
			at[number(a.Arrival)] = a
		}
		for _, a := range inOrder(all) {
			for _, m := range a.Set {
				newest[m.Path] = m
			}
		}
		paths := make([]string, 0, len(now))
		for p := range now {
			paths = append(paths, p)
		}
		sort.Strings(paths)
		for _, path := range paths {
			m := now[path]
			if list {
				fmt.Fprintln(w, path)
				continue
			}
			if object != "" && path != object {
				continue
			}
			found = true
			n, p, _ := strings.Cut(m.At, "/")
			if at[n] == nil || at[n].sums[p] != m.SHA256 {
				return l, errors.New("a kept file is missing or was changed; run keep check")
			}
			b, err := at[n].readKept(p)
			if err != nil {
				return l, err
			}
			if err := put(path, b); err != nil {
				return l, err
			}
			l.Objects++
			if newest[path].SHA256 != m.SHA256 {
				l.Passed++
			}
		}
	} else {
		order := inOrder(all)
		for _, o := range objects(order) {
			if list {
				fmt.Fprintln(w, o)
				continue
			}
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
		return l, fmt.Errorf("%s holds nothing called %q; keep latest %s lists what there is", s.Name, object, s.Name)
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
