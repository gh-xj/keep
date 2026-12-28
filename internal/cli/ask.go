package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/gh-xj/keep/internal/store"
)

// noTask says that the tracker of the project does not have the task, and gives it. It is stored all the same.
func (g *cli) noTask(r *store.Record, place store.Goes, dry bool) string {
	task := g.home.NoTask(place.Source, place.Under)
	if task == "" {
		return ""
	}
	then := fmt.Sprintf("void arrival %d in %s, and store it again under the right one", r.Arrival, r.Yaml)
	if dry {
		then = "say the right one, nothing was stored yet"
	}
	fmt.Fprintf(g.err, "%s: note: %s has no %s in .work. If another task is meant: %s\n", r.Source, r.Source, task, then)
	return task
}

// jsonThen writes an object, and at its end what else there is to say: a name and its text, unless that is empty.
func (g *cli) jsonThen(v any, more ...string) error {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	err := e.Encode(v)
	for i := 0; i+1 < len(more) && err == nil; i += 2 {
		if more[i+1] == "" {
			continue
		}
		b.Truncate(b.Len() - len("}\n"))
		fmt.Fprintf(&b, ",%q:", more[i])
		err = e.Encode(more[i+1])
		b.Truncate(b.Len() - len("\n"))
		b.WriteString("}\n")
	}
	if err != nil {
		return err
	}
	g.answered = true
	_, err = g.out.Write(b.Bytes())
	return err
}

var bullet = regexp.MustCompile(`^-+\s+`)

// noBullet takes the bullet from a line of a note, or it would be read as a switch.
func noBullet(args []string) []string {
	args = slices.Clone(args)
	for i, a := range args {
		if a == "--" {
			break
		}
		if strings.Contains(a, "keep:") {
			args[i] = bullet.ReplaceAllString(a, "")
		}
	}
	return args
}

// citation finds the one citation in a line that was pasted whole. A name can have blanks, also keep: in it, so a text that
// begins with a citation stays as it is, unless there are two.
func (c *latestCmd) citation(g *cli) error {
	at := strings.Index(c.Source, "keep:")
	if at < 0 {
		return nil
	}
	text := strings.TrimSpace(c.Source + " " + c.Object)
	refs, err := store.RefsIn(strings.NewReader(text))
	if err != nil {
		return err
	}
	f, lines := g.home.Finder(), []string{}
	for _, r := range refs {
		if r.Source == "" || r.Name == "" || r.Sum == "" || r.Loose {
			continue
		}
		r, _ = f.Meant(r)
		if l := "keep:" + r.Source + "/" + r.Name + " sha256:" + r.Sum; !slices.Contains(lines, l) {
			lines = append(lines, l)
		}
	}
	switch {
	case len(lines) > 1:
		for i := range lines {
			lines[i] = store.ShellWord(lines[i])
		}
		return store.ErrUsage{Text: fmt.Sprintf("there are %d citations in that; give one of them: %s", len(lines), strings.Join(lines, " or "))}
	case at == 0:
	case len(lines) == 1:
		c.Source, c.Object = lines[0], ""
	default: // a citation that lacks something is told what
		c.Source, c.Object = strings.TrimSpace(text[at:]), ""
	}
	return nil
}
