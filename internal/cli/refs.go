package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gh-xj/keep/internal/citetext"
	"github.com/gh-xj/keep/internal/store"
)

// The names below are a contract, like those of sourceJSON. No name of a file or object is given (INV-15).
type textJSON struct {
	File       string    `json:"file"`
	References int       `json:"references"`
	Bad        int       `json:"bad"`
	Older      int       `json:"older"`
	Examples   int       `json:"examples"`
	Bare       []int     `json:"without_hash,omitempty"` // lines that name something without a hash
	Refs       []refJSON `json:"refs"`
	Error      string    `json:"error,omitempty"`
	NotWhole   []string  `json:"projects_not_whole,omitempty"` // what is cited by an old name may be newer there
	Quotes     int       `json:"quotes"`                       // citation lines with a quotation, which is not compared
}

type refJSON struct {
	Line    int    `json:"line"`
	Source  string `json:"source"`
	SHA256  string `json:"sha256"`
	OK      bool   `json:"ok"`
	Older   bool   `json:"older"`
	Doubt   bool   `json:"doubtful,omitempty"` // it was read last, and latest passes over it
	Failed  bool   `json:"failed_command"`     // what a command printed that failed
	Moved   string `json:"found_in,omitempty"` // the source that has it, when it is not where the line says
	Void    string `json:"void,omitempty"`     // why the arrival it is cited from is void
	Problem string `json:"problem,omitempty"`
}

// Exit 1 goes with it: whoever asks expects citations, and 0 would read as if they had all been looked at.
const nothingToCheck = "there is no citation in it, so there was nothing to check"

// text is one thing to look through: a file, or one found in a folder that was named.
type text struct {
	name  string
	found bool // in a folder: nothing is said of one that cites nothing
	dark  bool // in a folder: a hidden folder, or a hidden file that may cite something; not looked into
	link  bool // in a folder: a link to another folder, which could lead anywhere
	faint bool // in a folder: a hidden file without "keep:" in it, or a pipe; of interest only to --citing
	err   error
}

func isKeep(p string) bool {
	_, err := os.Stat(filepath.Join(p, "config.yaml"))
	return filepath.Base(p) == ".keep" && err == nil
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
					if d.Name() != ".git" && !isKeep(p) { // what is kept there cites nothing for this project
						out = append(out, text{name: p, dark: true})
					}
					return fs.SkipDir
				}
				info, err := os.Stat(p)
				if err == nil && !info.Mode().IsRegular() && !info.IsDir() { // to open a pipe is to wait for whoever writes into it
					out = append(out, text{name: p, link: true, faint: true})
					return nil
				}
				var b []byte
				if err == nil {
					b, err = os.ReadFile(p)
				}
				if err != nil || bytes.Contains(b, []byte("keep:")) {
					out = append(out, text{name: p, dark: true})
				} else { // .DS_Store and the like are not worth a word
					out = append(out, text{name: p, faint: true})
				}
			case !d.IsDir():
				if info, err := os.Stat(p); err != nil { // a link that leads nowhere, or where nobody may look
					out = append(out, text{name: p, dark: true})
				} else if info.Mode().IsRegular() {
					out = append(out, text{name: p, found: true})
				} else if info.IsDir() {
					out = append(out, text{name: p, link: true})
				} else {
					out = append(out, text{name: p, link: true, faint: true})
				}
			}
			return nil
		})
	}
	return out
}

// read gives the references of one text. A file found in a folder that is not text holds none.
func (t text) read() ([]citetext.Ref, error) {
	if t.err != nil {
		return nil, t.err
	}
	if t.name == "-" {
		return citetext.RefsIn(os.Stdin)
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
			return nil, errNoText
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
	}
	return citetext.RefsIn(f)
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
	all := texts(c.places())
	hidden, odd := []string{}, []string{}
	given := c.given()
	for _, t := range all {
		if t.faint {
			continue
		}
		name := t.name
		if t.dark {
			if !given[absolute(name)] {
				hidden = append(hidden, name)
			}
			continue
		}
		if name == "-" {
			name = "standard input"
		}
		if t.link {
			fmt.Fprintf(g.err, "%s: note: a link to a folder, not looked into; name it to have it checked\n", name)
			continue
		}
		found, err := t.read()
		if errors.Is(err, errNoText) {
			odd = append(odd, name)
			continue
		}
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
			fmt.Fprintf(g.out, "%s: %s\n", name, nothingToCheck)
		case j.Bad > 0:
			fmt.Fprintf(g.out, "%s: references: %d, of which %d do not hold\n", name, j.References, j.Bad)
		default:
			fmt.Fprintf(g.out, "%s: ok; references: %d, all bytes are there and unchanged", name, j.References)
			if j.Older > 0 {
				fmt.Fprintf(g.out, "; cited in an older version: %d", j.Older)
			}
			if j.Quotes > 0 {
				fmt.Fprintf(g.out, "; %d lines quote what the original says; keep did not compare that", j.Quotes)
			}
			fmt.Fprintln(g.out)
		}
	}
	if silent > 0 && total > 0 {
		fmt.Fprintf(g.err, "note: files that cite nothing: %d\n", silent)
	}
	last := map[string]any{}
	if total == 0 && g.code == exitOK { // only folders, and nothing in them cites anything; a text that was named has said so itself
		g.code = exitProblem
		if last["references"], last["note"] = 0, nothingToCheck; !c.JSON {
			fmt.Fprintf(g.out, "%s: %s\n", strings.Join(append(c.RefsIn, c.Sources...), ", "), nothingToCheck)
		}
	}
	if len(odd) > 0 {
		if last["not_text"] = odd; !c.JSON {
			fmt.Fprintf(g.err, "note: files that are no text (or UTF-16) were not looked into: %s\n", someOf(odd))
		}
	}
	if len(hidden) > 0 { // last, where nobody can miss it: this is where a green answer would mislead
		some := someOf(hidden)
		if last["hidden_not_read"] = hidden; !c.JSON {
			fmt.Fprintf(g.err, "note: hidden folders and files were NOT looked into: %s. Name one to have it checked too\n", some)
		}
	}
	if c.JSON && len(last) > 0 {
		return g.json(last)
	}
	return nil
}

// open follows the references of one text, saying on the way what is wrong unless the answer is JSON.
func (g *cli) open(f *store.Finder, name string, found []citetext.Ref, quiet bool) textJSON {
	j := textJSON{File: name, Refs: []refJSON{}}
	var bare []citetext.Ref
	cites := map[string]bool{} // SOURCE/NAME up to the first blank
	quotes := map[int]bool{}   // lines
	unsure := map[string]int{} // note -> how many citations
	for _, r := range found {
		if r.Shown {
			j.Examples++
			continue
		}
		if r.Loose && !f.Known(r.Source) { // We keep src/main.go (sha256 ...)
			if len(r.Sum) <= 24 {
				bare = append(bare, citetext.Ref{Line: r.Line, Sum: r.Sum})
			}
			continue
		}
		if r.Bare {
			bare = append(bare, r)
			continue
		}
		was := r
		r, meant := f.Meant(r)
		if r.Name == was.Name {
			bare = append(bare, was.Longer...)
		}
		if !meant {
			j.Examples++
			continue
		}
		j.References++
		if was.Quotes {
			quotes[was.Line] = true
		}
		cites[r.Source+"/"+r.Word] = true
		x := refJSON{Line: r.Line, Source: r.Source, SHA256: r.Sum}
		var err error
		if r.Odd {
			err = errors.New("this looks like a reference and cannot be read; it is written keep:SOURCE/NAME sha256:HASH, with one blank between and 16 to 64 of 0-9 a-f")
		} else if r.Cut {
			err = errors.New("the hash is cut short or mistyped, so nothing can be verified; it takes 16 to 64 of 0-9 a-f")
		} else {
			err = f.Open(r, io.Discard)
		}
		if project, note := f.Unsure(r); note != "" {
			if unsure[note]++; !slices.Contains(j.NotWhole, project) {
				j.NotWhole = append(j.NotWhole, project)
			}
		}
		switch {
		case err != nil:
			if errors.As(err, new(store.ErrUnreached)) && !errors.Is(err, store.ErrNoBytes) {
				g.code = exitUnreached
			}
			x.Problem = err.Error()
		default:
			if m := f.Moved(r); m.Source != "" {
				if x.Moved, x.Void = m.Source, m.Void; !quiet {
					fmt.Fprintf(g.err, "%s:%d: note: %s\n", name, r.Line, m.How(r))
				}
			}
			e, named, age := f.Look(r)
			x.OK = named
			if e != nil && e.Failure() != "" {
				x.Failed = true
				if !quiet {
					fmt.Fprintf(g.err, "%s:%d: note: printed by a command that failed: %s\n", name, r.Line, e.Failure())
				}
			}
			if !named {
				x.Problem, x.Void = f.Void(r)
			}
			if in := f.MovedOn(r); age == store.Older || in != "" {
				x.Older = true
				j.Older++
				if !quiet {
					if in != "" {
						in = ", in the project " + in
					}
					fmt.Fprintf(g.err, "%s:%d: note: a newer version of what is cited came in since%s\n", name, r.Line, in)
				}
			} else if age == store.Doubtful {
				if x.Doubt = true; !quiet {
					fmt.Fprintf(g.err, "%s:%d: note: what is cited is doubtful (marked, or from a command that failed), so latest gives the version before it: keep check %s\n", name, r.Line, r.Source)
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
	for _, note := range slices.Sorted(maps.Keys(unsure)) {
		if !quiet {
			fmt.Fprintf(g.err, "%s: note: %s; citations by the old name: %d\n", name, note, unsure[note])
		}
	}
	var hashes, again []int
	for _, r := range bare {
		to := &j.Bare
		switch {
		case r.Source == "": // a hash, and nothing before it that can be read
			to = &hashes
		case r.Word == "" || strings.HasSuffix(r.Word, "/") || strings.Contains(r.Word, "...") || citetext.Placeholder(r.Word):
			continue
		case cites[r.Source+"/"+r.Word]:
			to = &again
		}
		if n := len(*to); n == 0 || (*to)[n-1] != r.Line { // they come line by line, but for a few
			*to = append(*to, r.Line)
		}
	}
	for _, x := range []struct {
		lines []int
		text  string
	}{
		{j.Bare, "names without a hash, so not looked at"},
		{again, "names without a hash, but cited in full elsewhere in this text"},
		{hashes, "a hash as in a reference, but no reference that can be read"},
	} {
		slices.Sort(x.lines)
		if x.lines = slices.Compact(x.lines); len(x.lines) > 0 && !quiet {
			some, more := x.lines, ""
			if n := len(some); n > 20 {
				some, more = some[:20], fmt.Sprintf(" and %d more", n-20)
			}
			fmt.Fprintf(g.err, "%s: note: %s, on line %s%s\n", name, x.text, strings.Trim(strings.Join(strings.Fields(fmt.Sprint(some)), ", "), "[]"), more)
		}
	}
	j.Bare = append(append(j.Bare, again...), hashes...)
	slices.Sort(j.Bare)
	j.Bare = slices.Compact(j.Bare)
	j.Quotes = len(quotes)
	return j
}

// places is what the shell makes of --refs-in *.md too.
func (c *checkCmd) places() []string { return append(slices.Clone(c.RefsIn), c.Sources...) }

// given holds what was named itself, so that it is read although it is hidden.
func (c *checkCmd) given() map[string]bool {
	out := map[string]bool{}
	for _, n := range c.places() {
		out[absolute(n)] = true
	}
	return out
}

func absolute(p string) string {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	p, _ = filepath.Abs(p)
	return p
}

// someOf sorts the paths, the outermost first, and names ten of them.
func someOf(paths []string) string {
	slices.SortStableFunc(paths, func(a, b string) int { return strings.Count(a, "/") - strings.Count(b, "/") })
	if n := len(paths); n > 10 {
		return fmt.Sprintf("%d: %s and %d more", n, strings.Join(paths[:10], ", "), n-10)
	}
	return fmt.Sprintf("%d: %s", len(paths), strings.Join(paths, ", "))
}
