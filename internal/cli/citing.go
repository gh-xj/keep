package cli

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/gh-xj/keep/internal/store"
)

// placeJSON is one place that cites the original asked for. The text is a line of the file that was named.
type placeJSON struct {
	File string `json:"file"`
	Line int    `json:"line"`
	How  string `json:"how"` // "" for a citation of these very bytes under this name
	Text string `json:"text"`
}

// citing lists where an original is cited, so that a correction reaches every place. It does not say whether
// the citations hold. "Nowhere" is taken for leave to change something, so it says what it did not look at.
func (c *checkCmd) citing(g *cli) error {
	asked := strings.TrimSpace(*c.Citing)
	ref, full := store.ParseRef(asked)
	if !full {
		source, name, ok := strings.Cut(strings.TrimPrefix(asked, "keep:"), "/")
		if !strings.HasPrefix(asked, "keep:") || !ok || name == "" || strings.Contains(asked, "sha256:") {
			return store.ErrUsage{Text: "--citing takes 'keep:SOURCE/NAME sha256:HASH' for exactly those bytes, or 'keep:SOURCE/NAME' for every version, in quotes"}
		}
		ref = store.Ref{Source: source, Name: name}
	}
	if len(c.RefsIn) == 0 {
		return store.ErrUsage{Text: "--citing needs to know where to look: --refs-in FOLDER, more after it"}
	}
	f := g.home.Finder()
	original, err := f.Citing(ref)
	if err != nil { // a mistake in the question must not read as "nowhere"
		return err
	}
	if original.Damaged {
		fmt.Fprintln(g.err, "note: the original itself is damaged or missing; keep check says more")
	}
	if len(original.Also) > 0 {
		fmt.Fprintf(g.err, "note: the same bytes are kept as %s too; ask for that name as well, where the hash may have been left out\n", someOf(original.Also))
	}
	if original.Lost {
		fmt.Fprintln(g.err, "note: some of what this source keeps is damaged or missing, so a version may be left out here; keep check says more")
	}
	places, files, read, unread := 0, map[string]bool{}, 0, 0
	skipped, given, done, passed := []string{}, c.given(), map[string]bool{}, map[string]bool{}
	for _, t := range texts(c.places()) {
		at := absolute(t.name)
		if done[at] && t.name != "-" || (t.dark || t.faint) && given[at] { // the second is read under its own name
			continue
		}
		if t.dark || t.faint || t.link { // a hidden file can have another name, and is read under that one
			if passed[at] {
				continue
			}
			passed[at] = true
		} else {
			done[at] = true
		}
		if t.faint && !t.link { // hidden, so not read for you; but it is named when there is something in it
			if b, err := t.bytes(); err == nil && len(original.In(b)) == 0 || errors.Is(err, errNoText) {
				continue
			}
			t.dark = true
		}
		if t.dark || t.link {
			skipped = append(skipped, t.name)
			continue
		}
		b, err := t.bytes()
		if errors.Is(err, errNoText) {
			skipped = append(skipped, t.name)
			continue
		}
		if err != nil {
			unread++
			skipped = append(skipped, t.name)
			fmt.Fprintf(g.err, "keep: %s\n", err)
			continue
		}
		found, part := original.In(b), notWhole(b)
		if part {
			skipped = append(skipped, t.name)
		}
		if !part || len(found) > 0 {
			read++
		}
		var lines []string
		for _, place := range found {
			if lines == nil {
				lines = strings.Split(b, "\n")
			}
			p, how := placeJSON{File: t.title(), Line: place.Line, How: place.How, Text: strings.TrimSpace(lines[place.Line-1])}, ""
			places++
			files[t.name] = true
			if c.JSON {
				if err := g.json(p); err != nil {
					return err
				}
				continue
			}
			p.Text = piece(lines[place.Line-1], place.At)
			if p.How != "" {
				how = "[" + p.How + "] "
			}
			fmt.Fprintf(g.out, "%s:%d: %s%s\n", p.File, p.Line, how, p.Text)
		}
	}
	if places == 0 {
		g.code = exitProblem
		fmt.Fprintf(g.err, "NOT FOUND in the %d files that were read, which does not show that nothing cites it\n", read)
	} else {
		fmt.Fprintf(g.err, "cited in %d places, in %d of the %d files that were read\n", places, len(files), read)
	}
	if len(skipped) > 0 {
		list := someOf(skipped)
		fmt.Fprintf(g.err, "NOT everything was looked at. Hidden, not plain UTF-8 text (PDF, pictures, base64 mail, GBK), a link to a folder or to nowhere, or not to be read: %s\n", list)
		if len(skipped) > 10 {
			fmt.Fprintln(g.err, "note: --json names them all")
		}
	}
	if c.JSON {
		last := map[string]any{"places": places, "files_read": read, "not_read": skipped}
		if places == 0 {
			last["note"] = "not found in the files that were read, which does not show that nothing cites it"
		}
		if err := g.json(last); err != nil {
			return err
		}
	}
	if unread > 0 || original.Lost {
		g.code = exitUnreached
	}
	fmt.Fprintln(g.err, "note: a text that says so without citing it, or that cites it in short, is not found this way: search for the file name and the words too")
	return nil
}

func (t text) title() string {
	if t.name == "-" {
		return "standard input"
	}
	return t.name
}

var errNoText = errors.New("it is no text")

// bytes gives the whole text; what holds a NUL at its beginning is none.
func (t text) bytes() (string, error) {
	if t.err != nil {
		return "", t.err
	}
	f := os.Stdin
	if t.name != "-" {
		var err error
		if f, err = os.Open(t.name); err != nil {
			return "", err
		}
		defer f.Close()
	}
	r := bufio.NewReader(f)
	if head, _ := r.Peek(4096); bytes.IndexByte(head, 0) >= 0 {
		return "", errNoText
	}
	b, err := io.ReadAll(r)
	if bytes.IndexByte(b, '\n') < 0 { // lines of an old Mac
		b = bytes.ReplaceAll(b, []byte("\r"), []byte("\n"))
	}
	return string(b), err
}

var inBase64 = regexp.MustCompile(`(?im)^content-transfer-encoding:[ \t]*base64`)

// notWhole says that a text may hold what cannot be seen in it as it stands.
func notWhole(b string) bool {
	return strings.HasPrefix(b, "%PDF-") || strings.IndexByte(b, 0) >= 0 || !utf8.ValidString(b) || strings.Contains(b, "ase64") && inBase64.MatchString(b)
}

// piece is what is shown of a line: all of it, or what stands around the place.
func piece(line string, at int) string {
	if utf8.RuneCountInString(line) <= 300 {
		return strings.TrimSpace(line)
	}
	before, after := []rune(line[:at]), []rune(line[at:])
	out := ""
	if len(before) > 60 {
		before, out = before[len(before)-60:], "..."
	}
	if out += string(before); len(after) > 300 {
		return out + string(after[:300]) + "..."
	}
	return strings.TrimSpace(out + string(after))
}
