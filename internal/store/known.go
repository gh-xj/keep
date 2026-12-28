package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Reading everything takes a minute, and a list that takes a minute is not asked for. So ls gives what the
// last check of a source found, with its date, as long as every file in the folder is the very same one:
// size, times and inode, as in large.go. That covers whatever came in and every edit of source.yaml. Then a
// check would find the same again, but for a disk that goes bad by itself and what time alone changes.
//
// This memory can only cost time: it holds for these files and this program or not at all, its hash
// covers all of it, and whatever does not fit is read again.
func (h *Home) knownOf(name string) string { return filepath.Join(h.State, "check-"+name) }

// mark tells one state of a source, and of the program that judges it, from every other. "" is a state that
// cannot be told: something is not a plain file or cannot be read, or git has a say and its rules are elsewhere.
func (h *Home) mark(name string) string {
	m, _ := h.folders()
	folder := resolved(m[name])
	if m[name] == "" || workTree(m[name]) != "" {
		return ""
	}
	program, err := os.Executable()
	if err != nil {
		return ""
	}
	i, err := os.Stat(program)
	if err != nil {
		return ""
	}
	sum := sha256.New()
	fmt.Fprintf(sum, "%s\n%q\n", stamp(i), m[name])
	err = filepath.WalkDir(folder, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			fmt.Fprintf(sum, "%q\n", p)
			return nil
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		if !i.Mode().IsRegular() {
			return errors.New("what it leads to can change unseen")
		}
		fmt.Fprintf(sum, "%q %s\n", p, stamp(i))
		return nil
	})
	if err != nil {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// Overview gives the given sources, or every one, as the last check found them, and checks those that are
// not as they were then. Of several that run at once, one reads a source again and the others wait for it.
func (h *Home) Overview(names []string) ([]*Report, error) {
	return h.each(names, 4, func(name string) *Report {
		if r := h.known(name); r != nil {
			return r
		}
		if s, err := h.Open(name); err == nil && os.MkdirAll(h.State, 0o700) == nil {
			if unlock, err := lock(h.knownOf(s.Name) + ".lock"); err == nil {
				defer unlock()
				if r := h.known(name); r != nil {
					return r
				}
			}
		}
		return h.look(name, false)
	})
}

// look checks a source and remembers what was found. The mark is taken before anything is read, so
// whatever changes meanwhile is read again.
func (h *Home) look(name string, full bool) *Report {
	mark := h.mark(name)
	r := h.check(name, full)
	if !r.Blind {
		if err := h.learn(r, mark); err != nil {
			r.note("what this check found cannot be written down, so keep ls is slow or shows an earlier one: %s", oneLine(err))
		}
	}
	return r
}

// learn writes no more than one line of hash and one of JSON; a line cut off, or two writers at once, does not fit its hash.
func (h *Home) learn(r *Report, mark string) error {
	if r.Coming+r.Cloud+r.NotRead > 0 || r.Early || len(r.Source.outside) > 0 { // a link does not tell what became of the file // what is let pass today may be a problem tomorrow, and nothing here changes by then
		return h.forget(r.Source)
	}
	b, err := json.Marshal(r)
	if err == nil {
		err = os.MkdirAll(h.State, 0o700)
	}
	if err != nil {
		return err
	}
	return os.WriteFile(h.knownOf(r.Name), []byte(hash([]byte(mark+string(b)))+"\n"+string(b)), 0o600)
}

func (h *Home) known(name string) *Report {
	b, err := os.ReadFile(h.knownOf(name))
	if err != nil {
		return nil
	}
	mark, r := h.mark(name), &Report{}
	sum, body, _ := strings.Cut(string(b), "\n")
	if mark == "" || sum != hash([]byte(mark+body)) || json.Unmarshal([]byte(body), r) != nil || r.Checked.After(h.Now()) {
		return nil
	}
	if r.Source, err = h.Open(name); err != nil {
		return nil
	}
	if !r.LastLook.IsZero() { // whether a look is overdue is a matter of now
		r.Problems = slices.DeleteFunc(r.Problems, func(p Problem) bool { return p.Code == NotLooked })
		r.Source.checkOverdue(r, nil, h.Now())
	}
	return r
}

// forget is called when a reader ran into damage, which nothing about the file may tell.
func (h *Home) forget(s *Source) error {
	if err := os.Remove(h.knownOf(s.Name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
