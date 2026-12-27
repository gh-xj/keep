package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
)

// shrink is one event: a file that came back small, and stayed so for as long as it was handed over
// with the same bytes. Explaining one of its arrivals settles this event and no later one.
type shrink struct {
	sum   string
	first int
	fine  bool
}

type memberOf struct {
	arrival int
	path    string
}

func (s *Source) shrinks(all []*arrival) map[memberOf]*shrink {
	out, open := map[memberOf]*shrink{}, map[string]*shrink{}
	for _, a := range inOrder(all) {
		for _, m := range a.Set {
			if !m.Shrunk {
				delete(open, m.Path)
				continue
			}
			e := open[m.Path]
			if e == nil || e.sum != m.SHA256 {
				e = &shrink{sum: m.SHA256, first: a.Arrival}
				open[m.Path] = e
			}
			e.fine = e.fine || s.explains(a.Arrival)
			out[memberOf{a.Arrival, m.Path}] = e
		}
	}
	return out
}

// explains says that source.yaml accepts a marked arrival.
func (s *Source) explains(arrival int) bool {
	return slices.ContainsFunc(s.Explained, func(e Explained) bool { return e.Arrival == arrival })
}

type kept struct {
	Member
	by *arrival
}

// current gives every file once, by path, as last read; a doubtful version is passed over.
// A file that is no longer at the source is still here: that is what it was kept for.
func (s *Source) current(all []*arrival) map[string]kept {
	small := s.shrinks(all)
	now := map[string]kept{}
	for _, a := range inOrder(all) {
		for _, m := range a.Set {
			if e := small[memberOf{a.Arrival, m.Path}]; e == nil || e.fine {
				now[m.Path] = kept{m, a}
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
	all, bad, err := s.load()
	if err != nil {
		return l, err
	}
	if why := s.unsure(all, bad); why != "" {
		return l, fmt.Errorf("%s, so what is current is not known; run keep check", why)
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
	put := func(name string, from io.Reader) error {
		if to == "" {
			_, err := io.Copy(w, from)
			return err
		}
		p := filepath.Join(to, filepath.FromSlash(name))
		err := os.MkdirAll(filepath.Dir(p), 0o700)
		if err == nil {
			err = writeFrom(p, from, 0o600)
		}
		if err != nil && !errors.Is(err, syscall.ENOSPC) {
			err = fmt.Errorf("%s cannot stand next to the others: two names are one name on this disk, or it was a file once and a folder later (%w). Take it by itself; %s is not complete", name, err, to)
		}
		return err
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
			if err := h.handOn(s, at[n], p, m.Member, func(r io.Reader) error { return put(path, r) }); err != nil {
				return l, err
			}
			l.Objects++
			if newest[path].SHA256 != m.SHA256 {
				l.Passed++
			}
		}
	} else {
		for _, o := range objects(all) {
			if list {
				fmt.Fprintln(w, o)
				continue
			}
			if object != "" && o != object {
				continue
			}
			found = true
			past, _, lost, err := s.history(all, o, true)
			if err != nil {
				return l, err
			}
			if lost > 0 {
				return l, errors.New("rows that were seen again are no longer there; run keep check")
			}
			rows, left := currentRows(past)
			var b []byte
			for _, r := range rows {
				b = append(append(b, r.line...), '\n')
			}
			if err := put(o+rowsExt, bytes.NewReader(b)); err != nil {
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

// handOn gives the bytes of a kept file. It reads them twice: once before the first byte is handed on,
// because damaged bytes must not leave, and once more while they are, because they may change under it.
func (h *Home) handOn(s *Source, a *arrival, path string, m Member, to func(io.Reader) error) error {
	kept := filepath.Join(a.dir, filepath.FromSlash(path))
	if sum, err := hashFile(kept); err != nil || sum != m.SHA256 {
		return errors.Join(errDamaged(a.Arrival), h.found(s, m.At, m.Bytes))
	}
	f, err := os.Open(kept)
	if err != nil {
		return err
	}
	defer f.Close()
	sum := sha256.New()
	if err := to(io.TeeReader(f, sum)); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != m.SHA256 {
		return errors.Join(fmt.Errorf("arrival %d: a kept file was changed while it was read; throw away what you got and run keep check", a.Arrival), h.found(s, m.At, m.Bytes))
	}
	return nil
}

// currentRows gives every item once, as last read, ordered by when it happened.
func currentRows(past []reading) (out []row, left int) {
	place, broken := map[string]int{}, map[string]bool{}
	for _, p := range past {
		for _, r := range p.rows {
			if !r.json {
				broken[r.id] = true
				continue
			}
			if i, ok := place[r.id]; ok {
				out[i] = r
				continue
			}
			place[r.id] = len(out)
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Before(out[j].at) })
	return out, len(broken)
}
