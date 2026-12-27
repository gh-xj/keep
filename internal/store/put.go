package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

type PutOptions struct {
	Paths   []string
	Covers  string
	Taken   *string // nil is now; an empty one is a mistake, usually an unset variable
	Failed  []string
	Partial bool
	Nothing bool
}

// ErrUsage is a call that cannot be understood; nothing was looked at.
type ErrUsage struct{ Text string }

func (e ErrUsage) Error() string { return e.Text }

type input struct {
	from string // where it is now
	path string // what it is called inside the arrival
}

const nothingStored = "Nothing was stored."

// gather lists the files behind the arguments. A folder handed to a rows source stands for its
// contents; a files source keeps the folder's own name, so two folders cannot run into each other.
func (s *Source) gather(paths []string) (out []input, err error) {
	seen := map[string]bool{}
	add := func(from, name string) error {
		name = slash(name)
		if s.Kind == Rows && !strings.HasSuffix(name, rowsExt) {
			return fmt.Errorf("%s: a rows source takes <object>.jsonl files only. %s", from, nothingStored)
		}
		if seen[name] {
			return fmt.Errorf("%s: two files would be called %s. %s", from, name, nothingStored)
		}
		seen[name] = true
		out = append(out, input{from, name})
		return nil
	}
	own, err := filepath.EvalSymlinks(s.Folder)
	if err != nil {
		return nil, err
	}
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			return nil, err
		}
		real, err := filepath.EvalSymlinks(abs)
		if err != nil {
			return nil, fmt.Errorf("%s: %w. %s", p, errors.Unwrap(err), nothingStored)
		}
		if real == own || strings.HasPrefix(real, own+"/") || strings.HasPrefix(own, real+"/") {
			return nil, fmt.Errorf("%s: that is where keep stores this source. %s", p, nothingStored)
		}
		info, err := os.Stat(real)
		if err != nil {
			return nil, err
		}
		if filepath.Base(abs) == ".DS_Store" {
			continue
		}
		if info.Mode().IsRegular() {
			if err := add(real, filepath.Base(abs)); err != nil {
				return nil, err
			}
			continue
		}
		err = filepath.WalkDir(real, func(f string, d fs.DirEntry, err error) error {
			if err != nil {
				return fmt.Errorf("%w. %s", err, nothingStored)
			}
			if d.IsDir() || d.Name() == ".DS_Store" {
				return nil
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("%s: it is a link or a device, not a file. %s", f, nothingStored)
			}
			rel, err := filepath.Rel(real, f)
			if err != nil {
				return err
			}
			if s.Kind == Files {
				rel = filepath.Join(filepath.Base(abs), rel)
			}
			return add(f, rel)
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// copyWhole copies a file that may be in use and gives its hash. A file that keeps changing is refused.
func copyWhole(from, to string) (sum string, info fs.FileInfo, err error) {
	for try := 0; try < 5; try++ {
		if try > 0 {
			time.Sleep(200 * time.Millisecond)
			if err := os.Remove(to); err != nil {
				return "", nil, err
			}
		}
		in, err := os.Open(from)
		if err != nil {
			return "", nil, err
		}
		before, err := in.Stat()
		if err != nil {
			in.Close()
			return "", nil, err
		}
		out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			in.Close()
			return "", nil, err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(out, h), in)
		in.Close()
		if err = errors.Join(err, out.Sync(), out.Close()); err != nil {
			return "", nil, err
		}
		after, err := os.Stat(from)
		if err != nil {
			return "", nil, err
		}
		if n == before.Size() && after.Size() == before.Size() && after.ModTime().Equal(before.ModTime()) {
			return hex.EncodeToString(h.Sum(nil)), before, errors.Join(os.Chtimes(to, before.ModTime(), before.ModTime()), os.Chmod(to, 0o400))
		}
	}
	return "", nil, errors.New("it is still being written; stop the writer or hand over a copy")
}

// Put stores one arrival, whole or not at all.
func (h *Home) Put(name string, o PutOptions) (*Record, error) {
	s, err := h.Open(name)
	if err != nil {
		return nil, err
	}
	if o.Nothing && len(o.Paths) > 0 {
		return nil, ErrUsage{"--nothing says there was nothing to hand over, but files were given"}
	}
	if s.Kind == Files && !o.Nothing && o.Covers == "" {
		return nil, ErrUsage{"which period does this cover? Add --covers 2026-03 or --covers 2026-03-05..2026-03-31, or --covers none if it has no period. Missing months are found by it"}
	}
	if o.Covers == "none" {
		o.Covers = ""
	}
	if o.Covers != "" {
		if s.Kind == Rows {
			return nil, ErrUsage{"--covers is for files; a rows source takes the time from each row"}
		}
		if _, _, err := ParsePeriod(o.Covers, s.Loc); err != nil {
			return nil, ErrUsage{"--covers: " + err.Error()}
		}
	}
	now := h.Now()
	taken := now
	for _, f := range o.Failed {
		if f == "" {
			return nil, ErrUsage{"--failed needs the name of the part"}
		}
	}
	if o.Taken != nil {
		if taken, err = ParseMoment(*o.Taken, s.Loc); err != nil {
			return nil, ErrUsage{"--taken: " + err.Error()}
		}
		if taken.After(now) {
			return nil, ErrUsage{"--taken is in the future"}
		}
	}
	if from, _, _ := ParsePeriod(o.Covers, s.Loc); o.Covers != "" && from.After(taken) {
		return nil, ErrUsage{"--covers: that period had not started when this was read"}
	}
	in, err := s.gather(o.Paths)
	if err != nil {
		return nil, err
	}
	if len(o.Paths) == 0 && len(o.Failed) > 0 {
		o.Nothing = true // the whole message is that a part could not be read
	}
	if len(in) == 0 && !o.Nothing {
		return nil, ErrUsage{"no file was found to store. If you looked and there was nothing new, say so with --nothing"}
	}

	unlock, err := lock(filepath.Join(s.Folder, ".lock"))
	if err != nil {
		return nil, err
	}
	defer unlock()
	all, _, err := s.load()
	if err != nil {
		return nil, err
	}
	r := &Record{Arrival: 1, Source: s.Name, Put: now.UTC(), Taken: taken.UTC(), Covers: o.Covers, Failed: o.Failed, Partial: o.Partial,
		Declared: s.declared()}
	lastNumber, lastSum := s.last()
	if len(all) > 0 {
		last := all[len(all)-1]
		r.Arrival = last.Arrival + 1
		if last.raw != nil {
			r.Previous = hash(last.raw)
		}
	}
	if lastNumber >= r.Arrival-1 && lastNumber > 0 { // what .last remembers wins over what is on disk now
		r.Arrival, r.Previous = lastNumber+1, lastSum
	}
	if n := s.ahead(r.Arrival - 1); n > 0 {
		return nil, fmt.Errorf("source.yaml has a line for arrival %d, which does not exist yet; correct it first. %s", n, nothingStored)
	}

	incoming := filepath.Join(s.Folder, ".incoming") // only ever holds an arrival that was never finished
	if err := os.RemoveAll(incoming); err != nil {
		return nil, err
	}
	defer os.RemoveAll(incoming)
	stage := filepath.Join(incoming, number(r.Arrival))
	if err := os.MkdirAll(filepath.Join(stage, "files"), 0o700); err != nil {
		return nil, err
	}
	for _, i := range in {
		if name, err := credentialIn(i.from); err != nil {
			return nil, fmt.Errorf("%s: %w. %s", i.from, err, nothingStored)
		} else if name != "" {
			return nil, fmt.Errorf("%s: the field %q holds a login credential. Take that field out in the collector and hand over the rest. %s", i.from, name, nothingStored)
		}
	}
	sums := map[string]string{}
	if s.Kind == Rows {
		err = s.stageRows(r, all, in, stage, sums)
	} else {
		err = s.stageFiles(r, all, in, stage, sums)
	}
	if err != nil {
		return nil, fmt.Errorf("%w. %s", err, nothingStored)
	}
	empty := r.Handed == 0 // rows
	for _, m := range r.Set {
		if empty = m.Bytes == 0; !empty {
			break
		}
	}
	if empty && !o.Nothing { // what a collector that broke hands over
		return nil, ErrUsage{"what you handed over is empty, so it does not count as a look. If you looked and there was nothing, say so with --nothing. " + nothingStored}
	}
	target := filepath.Join(s.arrivalsDir(), number(r.Arrival))
	paths := []string{filepath.Join(target, "record.json"), filepath.Join(target, "SHA256SUMS")}
	for p := range sums {
		paths = append(paths, filepath.Join(target, filepath.FromSlash(p)))
	}
	if n, err := inPlainGit(s.Folder, paths); err != nil {
		return nil, fmt.Errorf("%w. %s", err, nothingStored)
	} else if n > 0 {
		return nil, fmt.Errorf("git would hold %d files in plain text. Add %s to the encryption rules in .gitattributes, or put the source outside the repository. %s", n, s.Folder, nothingStored)
	}

	list := formatSums(sums)
	r.Sums = hash(list)
	b, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return nil, err
	}
	err = errors.Join(writeNew(filepath.Join(stage, "SHA256SUMS"), list, 0o400), writeNew(filepath.Join(stage, "record.json"), append(b[:len(b):len(b)], '\n'), 0o400))
	if err != nil {
		return nil, fmt.Errorf("%w. %s", err, nothingStored)
	}
	err = filepath.WalkDir(stage, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			err = syncDir(p)
		}
		return err
	})
	if err == nil {
		err = os.MkdirAll(s.arrivalsDir(), 0o700)
	}
	if err == nil {
		err = os.Rename(stage, target)
	}
	if err != nil {
		return nil, fmt.Errorf("%w. %s", err, nothingStored)
	}
	return r, errors.Join(syncDir(s.arrivalsDir()), s.setLast(r.Arrival, hash(append(b, '\n'))), syncDir(s.Folder))
}

func syncDir(p string) error {
	f, err := os.Open(p)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func (s *Source) declared() Declared {
	return Declared{Kind: s.Kind, Every: s.Every, Quiet: s.Quiet, From: s.From, Zone: s.Zone, ID: s.ID, Time: s.Time}
}

// ahead gives an arrival number that source.yaml speaks of and that is higher than any there has been.
func (s *Source) ahead(last int) int {
	for _, v := range s.Void {
		if v.Arrival > last {
			return v.Arrival
		}
	}
	for _, e := range s.Explained {
		if e.Arrival > last {
			return e.Arrival
		}
	}
	return 0
}

func (s *Source) stageRows(r *Record, all []*arrival, in []input, stage string, sums map[string]string) error {
	broken, future := 0, 0
	store := func(p string, b []byte) error {
		if len(b) == 0 {
			return nil
		}
		to := filepath.Join(stage, filepath.FromSlash(p))
		sums[p] = hash(b)
		return errors.Join(os.MkdirAll(filepath.Dir(to), 0o700), writeNew(to, b, 0o400))
	}
	for _, i := range in {
		b, err := os.ReadFile(i.from)
		if err != nil {
			return err
		}
		object := strings.TrimSuffix(i.path, rowsExt)
		handed := lines(b, s.Loc, r.Declared)
		r.Handed += len(handed)
		past, bytesOf, _, err := s.history(all, object, false) // a damaged file must not keep a good copy out
		if err != nil {
			return err
		}
		add, again, versions, twice := sift(past, bytesOf, handed)
		r.Versions += versions
		r.doubt("items handed over twice in different words, so id may not name a row", twice)
		var out []byte
		for _, a := range add {
			if !a.whole {
				broken++
			} else if a.at.After(r.latestItem()) {
				future++
			}
			out = append(append(out, a.line...), '\n')
		}
		r.Kept += len(add)
		seen := strings.Join(again, "\n")
		if seen != "" {
			seen += "\n"
		}
		if err := errors.Join(store(rowsPath(object), out), store(seenPath(object), []byte(seen))); err != nil {
			return fmt.Errorf("%s: %w", i.from, err)
		}
	}
	r.doubt("rows without a readable id or time", broken)
	r.doubt("rows dated after they were read", future)
	return nil
}

// latestItem is the last moment an item of this arrival can honestly carry. Anything later is a
// broken clock or a misread field, and must not make the source look alive.
func (r *Record) latestItem() time.Time { return r.Taken.Add(24 * time.Hour) }

func (r *Record) doubt(what string, n int) {
	if n == 0 {
		return
	}
	for i := range r.Doubts {
		if r.Doubts[i].What == what {
			r.Doubts[i].Count += n
			return
		}
	}
	r.Doubts = append(r.Doubts, Doubt{what, n})
}

const shrunk = "files that came back at less than half their size"

func (s *Source) stageFiles(r *Record, all []*arrival, in []input, stage string, sums map[string]string) error {
	where := map[string]string{} // hash -> bytes already kept, relative to arrivals/
	checked := map[string]bool{}
	for _, a := range all {
		for p, sum := range a.sums {
			if where[sum] == "" {
				where[sum] = number(a.Arrival) + "/" + p
			}
		}
	}
	for _, i := range in {
		p := path.Join("files", i.path)
		to := filepath.Join(stage, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		sum, info, err := copyWhole(i.from, to)
		if err != nil {
			return fmt.Errorf("%s: %w", i.from, err)
		}
		if at := where[sum]; at != "" && !checked[at] { // point only at bytes that are still good
			if now, err := hashFile(filepath.Join(s.arrivalsDir(), filepath.FromSlash(at))); err != nil || now != sum {
				where[sum] = ""
			}
			checked[at] = true
		}
		m := Member{Path: i.path, Modified: info.ModTime().UTC(), At: where[sum], SHA256: sum, Bytes: info.Size()}
		if m.At == "" {
			m.At = number(r.Arrival) + "/" + p
			where[sum] = m.At
			sums[p] = sum
			r.Kept++
		} else if err := os.Remove(to); err != nil {
			return err
		}
		r.Set = append(r.Set, m)
	}
	r.Handed = len(in)
	now := s.current(all)
	n := 0
	for i, m := range r.Set {
		if was, ok := now[m.Path]; ok && m.Bytes*2 < was.Bytes {
			r.Set[i].Shrunk = true
			n++
		}
	}
	r.doubt(shrunk, n)
	if !r.Partial && len(r.Failed) == 0 {
		was, is := map[string]int{}, folders(r.Set)
		for _, a := range inOrder(all) {
			if !a.Partial && len(a.Failed) == 0 {
				for f, n := range folders(a.Set) {
					was[f] = n
				}
			}
		}
		n = 0
		for f := range is {
			if is[f]*2 < was[f] {
				n++
			}
		}
		r.doubt("folders that came back with less than half their files", n)
	}
	return nil
}

// folders counts the files per folder as it was handed over. Files handed over one by one have none.
func folders(set []Member) map[string]int {
	out := map[string]int{}
	for _, m := range set {
		if f, _, ok := strings.Cut(m.Path, "/"); ok {
			out[f]++
		}
	}
	return out
}
