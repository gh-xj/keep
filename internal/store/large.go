package store

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"
)

// Reading a TB from a USB disk takes 20 minutes, and a daily check has to end. So a large file that was
// read and found whole is not read again for a month, as long as it is the very same file: size, times
// and inode as they were at that reading. Any program that writes to it, and any copy put in its place,
// changes one of them. What is left for a month is a disk that goes bad by itself.
//
// Whatever goes wrong with this memory, files are read more often, not less: what is not in it is read.
const (
	large   = 64 << 20
	again   = 30 // days after which it is read again
	tooLong = 90 // days after which not having read it is a problem
	damaged = "damaged"
)

var perCheck int64 = 64 << 30 // bytes of large files that are due, read in one check of a source: over a minute on a USB disk

func (h *Home) today() string { return h.daysAgo(0) }

func (h *Home) daysAgo(n int) string { return h.Now().UTC().AddDate(0, 0, -n).Format(time.DateOnly) }

// stamp tells one state of one file from every other.
func stamp(i fs.FileInfo) string {
	out := fmt.Sprintf("%d-%d", i.Size(), i.ModTime().UnixNano())
	if t, ok := i.Sys().(*syscall.Stat_t); ok {
		sec, nsec := changed(t)
		out += fmt.Sprintf("-%d.%d-%d", sec, nsec, t.Ino)
	}
	return out
}

// The memory is on this machine and not in the folder of the source, so a copy of that folder does not
// claim to have been read. First line: the day it began and the folder it speaks of. Then one line per
// reading: the day or "damaged", the stamp, the file. The last line about a file counts.
func (h *Home) memoryOf(s *Source) string { return filepath.Join(h.State, "read-"+s.Name) }

type read struct{ day, stamp string }

// line begins with the line break, so that one that was cut off does not swallow the next.
func (r read) line(at string) string { return "\n" + r.day + " " + r.stamp + " " + escape.Replace(at) }

func (h *Home) recall(s *Source) (began string, last map[string]read) {
	last = map[string]read{}
	b, _ := os.ReadFile(h.memoryOf(s))
	all := strings.Split(string(b), "\n")
	began, folder, _ := strings.Cut(all[0], " ")
	if folder != escape.Replace(s.Folder) {
		return h.today(), last
	}
	for _, l := range all[1:] {
		if p := strings.SplitN(l, " ", 3); len(p) == 3 {
			last[unescape.Replace(p[2])] = read{p[0], p[1]}
		}
	}
	return began, last
}

// openMemory gives what is remembered. It writes all of it anew, one line per file: that shows whether
// anything can be written, on a full disk too, before check takes a file on trust.
func (h *Home) openMemory(s *Source) (string, map[string]read, error) {
	began, last := h.recall(s)
	if err := os.MkdirAll(h.State, 0o700); err != nil {
		return began, last, err
	}
	unlock, err := lock(h.memoryOf(s) + ".lock")
	if err != nil {
		return began, last, err
	}
	defer unlock()
	began, last = h.recall(s)
	f, err := os.OpenFile(h.memoryOf(s), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) // may it be written to at all
	if err != nil {
		return began, last, err
	}
	f.Close()
	var b strings.Builder
	b.WriteString(began + " " + escape.Replace(s.Folder))
	for _, at := range slices.Sorted(maps.Keys(last)) {
		b.WriteString(last[at].line(at))
	}
	fresh := h.memoryOf(s) + ".new"
	os.Remove(fresh)
	if err := writeNew(fresh, []byte(b.String()), 0o600); err != nil {
		os.Remove(fresh)
		return began, last, err
	}
	return began, last, os.Rename(fresh, h.memoryOf(s))
}

// remember adds one reading, right after it: a check that is cut off goes on from there, and what
// another command found in the meantime is not overwritten by an older reading.
func (h *Home) remember(s *Source, at string, r read) error {
	unlock, err := lock(h.memoryOf(s) + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	f, err := os.OpenFile(h.memoryOf(s), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(r.line(at))
	return errors.Join(err, f.Close())
}

// found is told of a damaged file that put or latest ran into: ls has to look again, and a large file is
// remembered, so that the next check reads it. Without a memory there is nothing to do: then check reads it anyway.
func (h *Home) found(s *Source, at string, bytes int64) error {
	err := h.forget(s)
	if bytes >= large {
		if e := h.remember(s, at, read{damaged, "-"}); !errors.Is(e, fs.ErrNotExist) {
			err = errors.Join(err, e)
		}
	}
	if err != nil {
		return fmt.Errorf("this could not be written down, so run keep check %s --full: %w", s.Name, err)
	}
	return nil
}

// rest names the large files of a source, and which of them are not read this time: those read within a
// month, and, when more are due than one check reads, those that were read last.
func (h *Home) rest(s *Source, r *Report, all []*arrival, full bool) map[string]bool {
	type file struct {
		at, day, put string
		bytes        int64
		info         fs.FileInfo
		other        bool // not the file that was read
	}
	out, files := map[string]bool{}, []file{}
	for _, a := range all {
		for _, m := range a.Set {
			own, ok := strings.CutPrefix(m.At, number(a.Arrival)+"/")
			if _, seen := out[m.At]; seen || !ok || a.sums[own] != m.SHA256 || m.Bytes < large {
				continue
			}
			out[m.At] = false
			p := filepath.Join(a.dir, filepath.FromSlash(own))
			info, err := os.Lstat(p)
			if err != nil || info.Size() != m.Bytes {
				continue // known to be wrong already
			}
			if f, err := os.Open(p); err == nil {
				f.Close()
				files = append(files, file{at: m.At, put: a.Put.UTC().Format(time.DateOnly), bytes: m.Bytes, info: info})
			}
		}
	}
	if len(out) == 0 {
		return out
	}
	began, last, err := h.openMemory(s)
	if err != nil {
		r.cannotRemember(err)
	}
	if full {
		return out
	}
	pass := func(f file) {
		out[f.at] = true
		day := f.day
		if f.other {
			day = "" // this one never was
		}
		if r.Unread++; r.Unread == 1 || day < r.Since {
			r.Since = day
		}
	}
	var due []file
	for _, f := range files {
		was, known := last[f.at]
		if was.day == damaged {
			continue
		}
		f.day, f.other = was.day, known && was.stamp != stamp(f.info)
		if !f.other && f.day > h.daysAgo(again) && f.day <= h.today() {
			pass(f)
		} else {
			due = append(due, f)
		}
	}
	sort.SliceStable(due, func(i, j int) bool {
		return due[i].other && !due[j].other || due[i].other == due[j].other && due[i].day < due[j].day
	})
	budget, behind, limit := perCheck, 0, h.daysAgo(tooLong)
	for _, f := range due {
		if budget > 0 {
			budget -= f.bytes
			continue
		}
		if pass(f); f.day != "" && f.day < limit || max(f.put, began) < limit && f.day == "" {
			behind++
		}
	}
	if behind > 0 {
		r.add(LargeNotRead, "large files not read for more than %d days: %d", tooLong, behind).Count = behind
		r.Hints = append(r.Hints, "keep check "+s.Name+" --full reads them all, about 20 minutes per TB on a USB disk")
	}
	return out
}

// cannotRemember is said once, however many files it is about.
func (r *Report) cannotRemember(err error) {
	if !slices.ContainsFunc(r.Problems, func(p Problem) bool { return p.Code == StateNotWritten }) {
		r.add(StateNotWritten, "which large files were read cannot be written down, so damage found now may be forgotten: %s", oneLine(err))
		r.Hints = append(r.Hints, "when it can be written again, run keep check "+r.Name+" --full")
	}
}

// attached tells a disk that is not there from a folder that is gone.
func attached(folder string) error {
	if l, err := os.Readlink(folder); err == nil {
		folder = l
	}
	if p := strings.Split(folder, "/"); len(p) > 3 && p[1] == "Volumes" {
		if _, err := os.Stat("/Volumes/" + p[2]); errors.Is(err, fs.ErrNotExist) {
			return errNotAttached
		}
	}
	return nil
}
