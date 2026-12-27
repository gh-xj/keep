package store

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// A reference is the line by which something kept is cited: see docs/format.md. The hash decides,
// the source and the name say where to look first.
var refRule = regexp.MustCompile(`keep:([a-z0-9][a-z0-9-]*)/([^\n]*?) sha256:([0-9a-f]{16,64})\b`)

type Ref struct {
	Source, Name, Sum string
	Line              int
}

func ParseRef(text string) (Ref, bool) {
	m := refRule.FindStringSubmatch(text)
	if m == nil {
		return Ref{}, false
	}
	return Ref{Source: m[1], Name: m[2], Sum: m[3]}, true
}

// RefsIn gives the references in a text file.
func RefsIn(file string) (out []Ref, err error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	for n := 1; ; n++ {
		l, err := r.ReadString('\n')
		for _, m := range refRule.FindAllStringSubmatch(l, -1) {
			out = append(out, Ref{m[1], m[2], m[3], n})
		}
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// ErrNoBytes says that no kept bytes have that hash.
var ErrNoBytes error = ErrUnreached{errors.New("nothing that is kept has that hash")}

// Finder opens references. It remembers what it hashed, so a report with many of them is read once.
type Finder struct {
	home    *Home
	loaded  map[string]*shelf
	pointed map[string]bool // hashes that were found only by a pointer
}

type shelf struct {
	source *Source
	all    []*arrival
	files  map[string][]string // first 16 characters of the hash -> arrival/path
	rows   map[string][][]byte // the same for rows, for the objects read so far
	read   map[string]bool
	now    map[string]kept
}

func (h *Home) Finder() *Finder { return &Finder{h, map[string]*shelf{}, map[string]bool{}} }

func (f *Finder) shelf(name string) (*shelf, error) {
	if s, ok := f.loaded[name]; ok {
		return s, nil
	}
	src, err := f.home.Open(name)
	if err != nil {
		return nil, err
	}
	all, _, err := src.load()
	if err != nil {
		return nil, ErrUnreached{err}
	}
	s := &shelf{src, all, map[string][]string{}, map[string][][]byte{}, map[string]bool{}, nil}
	for _, a := range all {
		for p, sum := range a.sums {
			if src.Kind == Files && len(sum) == 64 {
				s.files[sum[:16]] = append(s.files[sum[:16]], number(a.Arrival)+"/"+p)
			}
		}
	}
	f.loaded[name] = s
	return s, nil
}

// Look says more about a reference to a file whose bytes are there: false when the source it names
// never had them under that name, so the line misleads whoever reads it; newer when that name has
// other bytes by now. A source that is unknown by that name may have been renamed, and passes.
func (f *Finder) Look(r Ref) (e *Entry, named, newer bool) {
	s, err := f.shelf(r.Source)
	if err != nil || s.source.Kind != Files {
		return nil, true, false
	}
	a := firstWith(s.all, r.Name, r.Sum)
	if a == nil {
		for _, p := range pointers(s.all) { // it vouches for the name, also when the bytes came in under another
			if p.Path == r.Name && strings.HasPrefix(p.SHA256, r.Sum) {
				e := p.entry(s.source)
				return &e, true, false
			}
		}
		return nil, len(s.files[r.Sum[:16]]) == 0, false
	}
	if s.now == nil {
		s.now = s.source.current(s.all)
	}
	x := s.source.entry(a, r.Name, r.Sum)
	return &x, true, !strings.HasPrefix(s.now[r.Name].SHA256, r.Sum)
}

func (s *shelf) readRows(h *Home, object string) {
	if s.read[object] {
		return
	}
	s.read[object] = true
	for _, a := range s.all {
		if _, ok := a.sums[rowsPath(object)]; !ok {
			continue
		}
		b, err := a.readKept(rowsPath(object))
		if err != nil {
			_ = h.found(s.source, "", 0)
			continue // check says so; here it is bytes that are not there
		}
		for _, l := range bytes.Split(b, []byte{'\n'}) {
			if len(bytes.TrimSpace(l)) > 0 {
				k := hash(l)[:16]
				s.rows[k] = append(s.rows[k], l)
			}
		}
	}
}

// Open writes the bytes a reference stands for. Nothing is written unless they are the right ones.
func (f *Finder) Open(r Ref, w io.Writer) error {
	names, err := f.home.Names()
	if err != nil {
		return err
	}
	var last error
	for i, n := range append([]string{r.Source}, names...) {
		if i > 0 && n == r.Source {
			continue
		}
		s, err := f.shelf(n)
		if err != nil {
			if i == 0 {
				last = err
			}
			continue
		}
		if err := s.open(f.home, r, w); err == nil {
			return nil
		} else if !errors.Is(err, ErrNoBytes) {
			last = err
		}
	}
	if s := f.loaded[r.Source]; s != nil { // only when no source has kept the bytes
		for _, p := range pointers(s.all) {
			if p.at == "" && strings.HasPrefix(p.SHA256, r.Sum) && p.Path == r.Name {
				if last = p.give(f.home.Now(), w); last == nil {
					f.pointed[r.Sum] = true
					return nil
				}
			}
		}
	}
	var gone ErrUndeclared
	if last != nil && !errors.As(last, &gone) {
		return last
	}
	return ErrNoBytes
}

func (s *shelf) open(h *Home, r Ref, w io.Writer) error {
	if s.source.Kind == Rows {
		for i := len(r.Name); i > 0 && s.rows[r.Sum[:16]] == nil; i = strings.LastIndexByte(r.Name[:i], '#') { // both may hold a #
			s.readRows(h, r.Name[:i])
		}
		if s.rows[r.Sum[:16]] == nil && s.source.Name == r.Source { // the object may have another name by now
			for _, o := range objects(s.all) {
				s.readRows(h, o)
			}
		}
		for _, l := range s.rows[r.Sum[:16]] {
			if strings.HasPrefix(hash(l), r.Sum) {
				_, err := w.Write(append(l[:len(l):len(l)], '\n'))
				return err
			}
		}
		return ErrNoBytes
	}
	bad := false
	var forgot error
	for _, at := range s.files[r.Sum[:16]] {
		p := filepath.Join(s.source.arrivalsDir(), filepath.FromSlash(at))
		if sum, err := hashFile(p); err != nil || !strings.HasPrefix(sum, r.Sum) {
			bad = true
			if i, e := os.Stat(p); e == nil {
				forgot = errors.Join(forgot, h.found(s.source, at, i.Size()))
			}
			continue
		}
		if w == io.Discard {
			return nil
		}
		k, err := os.Open(p)
		if err != nil {
			return err
		}
		defer k.Close()
		_, err = io.Copy(w, k)
		return err
	}
	if bad {
		return errors.Join(fmt.Errorf("%s keeps it, but its bytes are missing or were changed; run keep check %s", s.source.Name, s.source.Name), forgot)
	}
	return ErrNoBytes
}

// firstNames gives, by hash, what the bytes were called in the first arrival that has them.
func firstNames(all []*arrival) map[string][]string {
	out := map[string][]string{}
	for _, a := range all {
		if a.void {
			continue
		}
		here := map[string][]string{}
		for _, m := range a.Set {
			if out[m.SHA256] == nil {
				here[m.SHA256] = append(here[m.SHA256], m.Path)
			}
		}
		maps.Copy(out, here)
	}
	return out
}
