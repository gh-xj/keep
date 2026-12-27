package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
)

// A pointer says that on a day certain bytes were at a certain place, and that they were not kept. It is
// in a field of its own in record.json, never in the set, so that nothing takes it for something kept.
type Pointers struct {
	Why   string     `json:"why"`
	Until *time.Time `json:"until,omitempty"` // from this moment on nobody expects them to be there
	Files []Pointer  `json:"files"`
}

type Pointer struct {
	Path     string    `json:"path"`  // what it is called in the source
	Where    string    `json:"where"` // where it is
	Modified time.Time `json:"modified"`
	SHA256   string    `json:"sha256"`
	Bytes    int64     `json:"bytes"`

	by *arrival
	at string // the place of the same bytes in arrivals/, when they were handed over after all
}

var (
	errMoved = errors.New("only a pointer, its bytes were not kept, and the file is no longer there")
	errOther = errors.New("only a pointer, its bytes were not kept, and the file has other bytes now")
	errAway  = ErrUnreached{errors.New("only a pointer, and the disk the file is on is not attached")}
)

// pointTo reads --pointer and --until before anything is looked at.
func (s *Source) pointTo(o *PutOptions, now time.Time) (*Pointers, error) {
	if o.Pointer == nil && o.Until == "" {
		return nil, nil
	}
	if o.Pointer == nil || strings.TrimSpace(*o.Pointer) == "" {
		return nil, ErrUsage{"--pointer needs the reason why the bytes are not kept, and --until goes with it"}
	}
	if s.Kind == Rows || o.Covers != "" || o.Taken != nil || o.Nothing || o.List != nil || len(o.Paths) == 0 || o.Name != "" || slices.Contains(o.Paths, "-") {
		return nil, ErrUsage{"--pointer is for files that are there now; it goes without --covers, --taken, --nothing, --list and standard input"}
	}
	p := &Pointers{Why: *o.Pointer}
	if o.Until != "" {
		_, to, err := parseUnit(o.Until, s.Loc)
		if err != nil || !to.After(now) {
			return nil, ErrUsage{"--until takes a day that is not over yet, such as 2027-01-31"}
		}
		to = to.UTC()
		p.Until = &to
	}
	o.Partial = true // it brings nothing, so it is no look and fills no period
	return p, nil
}

// point writes down what is there. A file that changes meanwhile is refused.
func (s *Source) point(r *Record, in []input) error {
	for _, i := range in {
		before, err := os.Stat(i.from)
		if err != nil {
			return err
		}
		sum, err := hashFile(i.from)
		if err != nil {
			return err
		}
		if after, err := os.Stat(i.from); err != nil || stamp(after) != stamp(before) {
			return fmt.Errorf("%s: it changed while it was read", i.from)
		}
		r.Pointers.Files = append(r.Pointers.Files, Pointer{Path: i.path, Where: i.from, Modified: before.ModTime().UTC(), SHA256: sum, Bytes: before.Size()})
		r.Refs = append(r.Refs, reference(s.Name, i.path, sum))
	}
	return nil
}

// pointers gives those of all arrivals that count, oldest first.
func pointers(all []*arrival) (out []Pointer) {
	kept := map[string]string{}
	for _, a := range all {
		for p, sum := range a.sums {
			if strings.HasPrefix(p, "files/") && !a.void {
				kept[sum] = number(a.Arrival) + "/" + p
			}
		}
	}
	for _, a := range inOrder(all) {
		if a.Pointers != nil {
			for _, p := range a.Pointers.Files {
				p.by, p.at = a, kept[p.SHA256]
				out = append(out, p)
			}
		}
	}
	return out
}

func (p Pointer) over(now time.Time) bool {
	u := p.by.Pointers.Until
	return u != nil && !now.Before(*u)
}

// look says whether the bytes are still there. Unless read is set, the same size and time will do.
func (p Pointer) look(read bool) error {
	i, err := os.Stat(p.Where)
	if err != nil {
		if attached(p.Where) != nil {
			return errAway
		}
		if isGone(err) || strings.Contains(err.Error(), "not a directory") {
			return errMoved
		}
		return ErrUnreached{fmt.Errorf("only a pointer, and the file cannot be read: %w", errors.Unwrap(err))}
	}
	if i.Size() != p.Bytes || !i.Mode().IsRegular() {
		return errOther
	}
	if !read && i.ModTime().Equal(p.Modified) {
		return nil
	}
	sum, err := hashFile(p.Where)
	if err != nil {
		return ErrUnreached{fmt.Errorf("only a pointer, and the file cannot be read: %w", errors.Unwrap(err))}
	}
	if sum != p.SHA256 {
		return errOther
	}
	return nil
}

// give hands on the bytes, which are read twice, as in handOn.
func (p Pointer) give(now time.Time, w io.Writer) error {
	if err := p.look(true); err != nil {
		if p.over(now) && !errors.As(err, new(ErrUnreached)) {
			err = fmt.Errorf("%w; it was expected to last until %s only", err, p.by.Pointers.Until.Add(-time.Second).In(p.by.zone(&Source{Loc: time.UTC})).Format(time.DateOnly))
		}
		return err
	}
	if w == io.Discard {
		return nil
	}
	f, err := os.Open(p.Where)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(w, io.TeeReader(f, h)); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != p.SHA256 {
		return errors.New("the file changed while it was read; throw away what you got")
	}
	return nil
}

// checkPointers rings for each arrival whose files are gone or changed before their day.
func (s *Source) checkPointers(r *Report, all []*arrival, now time.Time, full bool) {
	type kind struct {
		arrival int
		code    Code
	}
	n, order := map[kind]int{}, []kind{}
	for _, p := range pointers(all) {
		if p.at != "" {
			continue
		}
		r.Pointed++
		if p.over(now) || s.explains(p.by.Arrival) {
			continue
		}
		k := kind{p.by.Arrival, PointerGone}
		switch err := p.look(full); {
		case err == nil:
			continue
		case errors.As(err, new(ErrUnreached)):
			r.Away++
			continue
		case errors.Is(err, errOther):
			k.code = PointerChanged
		}
		if n[k]++; n[k] == 1 {
			order = append(order, k)
		}
	}
	for _, k := range order {
		text := map[Code]string{PointerGone: "are no longer there", PointerChanged: "have other bytes now"}[k.code]
		p := r.add(k.code, "arrival %d: files that were not kept, only pointed at, %s: %d", k.arrival, text, n[k])
		p.Arrival, p.Count = k.arrival, n[k]
		r.Hints = append(r.Hints, fmt.Sprintf("hand over the original if there is still one; if nobody needs it, add under explained: in %s:  - {arrival: %d, why: ...}", s.yaml(), k.arrival))
	}
}

// pointedAt gives by path the pointers that are newer than anything kept under that name.
func (s *Source) pointedAt(all []*arrival, now map[string]kept) map[string]Pointer {
	place := map[*arrival]int{}
	for i, a := range inOrder(all) {
		place[a] = i
	}
	out := map[string]Pointer{}
	for _, p := range pointers(all) {
		if k, ok := now[p.Path]; !ok || place[k.by] < place[p.by] || !s.sound(k.by) {
			out[p.Path] = p
		}
	}
	return out
}

// Pointed says of a reference that holds whether it does so only by a pointer.
func (f *Finder) Pointed(r Ref) bool { return f.pointed[r.Sum] }

func (p Pointer) entry(s *Source) Entry {
	e := Entry{Name: p.Path, Ref: reference(s.Name, p.Path, p.SHA256), Bytes: p.Bytes, Modified: s.local(p.Modified), Arrival: p.by.Arrival, Taken: p.by.Taken.In(s.Loc), By: p.by.By, Notes: p.by.Notes}
	if p.at == "" {
		e.Pointer = p.Where
		if u := p.by.Pointers.Until; u != nil {
			e.Until = s.local(*u)
		}
	}
	return e
}

// whereabouts says in words where the file is, or was.
func (p Pointer) whereabouts(s *Source) string {
	if err := p.look(false); err != nil {
		return fmt.Sprintf("%s was at %s: %s", p.Path, p.Where, err)
	}
	until := ""
	if u := p.by.Pointers.Until; u != nil {
		until = ", until " + u.Add(-time.Second).In(p.by.zone(s)).Format(time.DateOnly)
	}
	return fmt.Sprintf("%s is at %s%s", p.Path, p.Where, until)
}
