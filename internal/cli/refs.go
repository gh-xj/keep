package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gh-xj/keep/internal/store"
)

// The names below are a contract, like those of sourceJSON. No name of a file or object is given (INV-15).
type textJSON struct {
	File       string    `json:"file"`
	References int       `json:"references"`
	Bad        int       `json:"bad"`
	Older      int       `json:"older"`
	Pointed    int       `json:"pointed"`
	Examples   int       `json:"examples"`
	Refs       []refJSON `json:"refs"`
	Error      string    `json:"error,omitempty"`
}

type refJSON struct {
	Line    int    `json:"line"`
	Source  string `json:"source"`
	SHA256  string `json:"sha256"`
	OK      bool   `json:"ok"`
	Older   bool   `json:"older"`
	Pointed bool   `json:"pointed"`
	Failed  bool   `json:"failed_command"` // what a command printed that failed
	Problem string `json:"problem,omitempty"`
}

// text is one thing to look through: a file, or one found in a folder that was named.
type text struct {
	name  string
	found bool // in a folder: nothing is said of one that cites nothing
	err   error
}

// texts turns what was named into the texts to read.
func texts(named []string) (out []text) {
	for _, n := range named {
		if info, err := os.Stat(n); n == "-" || err != nil || !info.IsDir() {
			out = append(out, text{name: n})
			continue
		}
		root, err := filepath.EvalSymlinks(n) // a link to a folder is that folder
		if err != nil {
			root = n
		}
		_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				out = append(out, text{name: p, err: err})
			case p != root && strings.HasPrefix(d.Name(), "."):
				if d.IsDir() {
					return fs.SkipDir
				}
			case !d.IsDir():
				if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
					out = append(out, text{name: p, found: true})
				}
			}
			return nil
		})
	}
	return out
}

// read gives the references of one text. A file found in a folder that is not text holds none.
func (t text) read() ([]store.Ref, error) {
	if t.err != nil {
		return nil, t.err
	}
	if t.name == "-" {
		return store.RefsIn(os.Stdin)
	}
	f, err := os.Open(t.name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if t.found {
		head := make([]byte, 8192)
		n, _ := io.ReadFull(f, head)
		if bytes.IndexByte(head[:n], 0) >= 0 {
			return nil, nil
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
	}
	return store.RefsIn(f)
}

// refs opens every reference in the given texts. No reference at all is no success: somebody expected some.
func (c *checkCmd) refs(g *cli) error {
	names, err := g.home.Names()
	if err != nil {
		return err
	}
	for _, s := range c.Sources { // what the shell makes of --refs-in *.md
		if _, err := os.Stat(s); err != nil && slices.Contains(names, s) {
			return store.ErrUsage{Text: "--refs-in looks wherever the references point; leave out the source " + s}
		}
	}
	f := g.home.Finder()
	total, silent := 0, 0
	all := texts(append(slices.Clone(c.RefsIn), c.Sources...))
	for _, t := range all {
		name := t.name
		if name == "-" {
			name = "standard input"
		}
		found, err := t.read()
		if err != nil {
			g.code = exitUnreached
			if c.JSON {
				if err := g.json(textJSON{File: name, Refs: []refJSON{}, Error: err.Error()}); err != nil {
					return err
				}
			} else {
				fmt.Fprintf(g.err, "keep: %s\n", err)
			}
			continue
		}
		j := g.open(f, name, found, c.JSON)
		total += j.References
		if j.References == 0 {
			if t.found {
				silent++
				continue
			}
			g.code = max(g.code, exitProblem)
		}
		if c.JSON {
			if err := g.json(j); err != nil {
				return err
			}
			continue
		}
		if j.Examples > 0 {
			fmt.Fprintf(g.err, "%s: note: written as an example and not opened: %d\n", name, j.Examples)
		}
		switch {
		case j.References == 0:
			fmt.Fprintf(g.out, "%s: holds no reference\n", name)
		case j.Bad > 0:
			fmt.Fprintf(g.out, "%s: references: %d, of which %d do not hold\n", name, j.References, j.Bad)
		default:
			fmt.Fprintf(g.out, "%s: ok; references: %d, all bytes are there and unchanged", name, j.References)
			if j.Pointed > 0 {
				fmt.Fprintf(g.out, "; of these not kept, only pointed at: %d", j.Pointed)
			}
			if j.Older > 0 {
				fmt.Fprintf(g.out, "; cited in an older version: %d", j.Older)
			}
			fmt.Fprintln(g.out)
		}
	}
	if silent > 0 {
		fmt.Fprintf(g.err, "note: files in these folders that hold no reference: %d\n", silent)
	}
	if total == 0 && g.code == exitOK { // only folders, and nothing in them cites anything
		g.code = exitProblem
		if !c.JSON && !slices.ContainsFunc(all, func(t text) bool { return !t.found }) {
			fmt.Fprintf(g.out, "%s: holds no reference\n", strings.Join(append(c.RefsIn, c.Sources...), ", "))
		}
	}
	return nil
}

// open follows the references of one text, saying on the way what is wrong unless the answer is JSON.
func (g *cli) open(f *store.Finder, name string, found []store.Ref, quiet bool) textJSON {
	j := textJSON{File: name, Refs: []refJSON{}}
	for _, r := range found {
		r, meant := f.Meant(r)
		if !meant {
			j.Examples++
			continue
		}
		j.References++
		x := refJSON{Line: r.Line, Source: r.Source, SHA256: r.Sum}
		var err error
		if r.Cut {
			err = errors.New("the hash is cut short or mistyped, so nothing can be verified; it takes 16 to 64 of 0-9 a-f")
		} else {
			err = f.Open(r, io.Discard)
		}
		switch {
		case err != nil:
			if errors.As(err, new(store.ErrUnreached)) && !errors.Is(err, store.ErrNoBytes) {
				g.code = exitUnreached
			}
			x.Problem = err.Error()
		case f.Pointed(r):
			x.OK, x.Pointed = true, true
			j.Pointed++
			if !quiet {
				fmt.Fprintf(g.err, "%s:%d: note: only a pointer, its bytes are not kept\n", name, r.Line)
			}
		default:
			e, named, newer := f.Look(r)
			x.OK = named
			if e != nil && e.Run.Failed() {
				x.Failed = true
				if !quiet {
					fmt.Fprintf(g.err, "%s:%d: note: printed by a command that failed: %s\n", name, r.Line, e.Run.How())
				}
			}
			if !named {
				x.Problem = "these bytes were never kept under that name; name or hash is wrong"
			}
			if newer {
				x.Older = true
				j.Older++
				if !quiet {
					fmt.Fprintf(g.err, "%s:%d: note: a newer version of what is cited came in since\n", name, r.Line)
				}
			}
		}
		if !x.OK {
			j.Bad++
			g.code = max(g.code, exitProblem)
			if !quiet {
				fmt.Fprintf(g.out, "%s:%d: keep:%s/... sha256:%.16s: %s\n", name, r.Line, r.Source, r.Sum, x.Problem)
			}
		}
		j.Refs = append(j.Refs, x)
	}
	return j
}
