package cli

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/gh-xj/keep/internal/citetext"
	"github.com/gh-xj/keep/internal/store"
)

type diffCmd struct {
	Source string `arg:"" help:"A source; or a reference, such as 'keep:bank/a.pdf sha256:0123456789abcdef'."`
	Name   string `arg:"" optional:"" help:"A file, a chat or account, or OBJECT#ID for one row: its newest version is compared with the one before it. After a reference: a second reference."`
}

func (c *diffCmd) Run(g *cli) error {
	var d store.Diff
	var err error
	if c.Name == "" || strings.HasPrefix(c.Name, "sha256:") {
		return c.one(g)
	}
	c.Source, c.Name = citetext.Cited(c.Source), citetext.Cited(c.Name)
	if strings.HasPrefix(c.Source, "keep:") {
		a, ok := citetext.ParseRef(strings.TrimSpace(c.Source))
		b, ok2 := citetext.ParseRef(strings.TrimSpace(c.Name))
		if !ok || !ok2 {
			for _, x := range []string{c.Source, c.Name} {
				if text := g.home.Finder().Short(x); text != "" {
					return store.ErrUsage{Text: text}
				}
			}
			return store.ErrUsage{Text: "diff takes two references, each in quotes, such as 'keep:bank/a.pdf sha256:0123456789abcdef'; or SOURCE NAME"}
		}
		d, err = g.home.DiffRefs(a, b)
	} else {
		g.asked = c.Source + "/" + c.Name
		d, err = g.home.DiffNewest(c.Source, c.Name)
	}
	if err != nil {
		return err
	}
	if d.Warning != "" {
		fmt.Fprintf(g.err, "%s: note: %s\n", c.Source, d.Warning)
	}
	for _, side := range []store.Side{d.Old, d.New} {
		if side.Failure != "" {
			fmt.Fprintf(g.err, "%s was printed by a command that failed: %s\n", side.Title, side.Failure)
		}
	}
	if d.Passed {
		fmt.Fprintf(g.err, "%s: the newest version is doubtful (marked, or from a command that failed), so it is not one of the two\n", c.Source)
	}
	if d.Left > 0 {
		fmt.Fprintf(g.err, "%s: %d kept lines are not JSON and were left out\n", c.Source, d.Left)
	}
	if d.Same != nil {
		_, err = fmt.Fprintf(g.out, "the same: %s\n", d.Same)
		return err
	}
	if !d.ByID && d.Old.Sum() == d.New.Sum() {
		_, err = fmt.Fprintln(g.out, "the same")
		return err
	}
	g.code = exitProblem // different
	out := &strings.Builder{}
	fmt.Fprintf(out, "--- %s\n+++ %s\n", d.Old.Title, d.New.Title)
	switch {
	case d.ByID:
		for _, r := range d.Rows {
			what := "changed"
			if r.Old == nil {
				what = "added"
			}
			fmt.Fprintf(out, "@@ %s %s @@\n", what, r.ID)
			if r.Old != nil {
				fmt.Fprintf(out, "-%s\n", r.Old)
			}
			fmt.Fprintf(out, "+%s\n", r.New)
		}
	case d.Old.Empty() || d.New.Empty():
		small := &strings.Builder{}
		if !d.Old.Over && !d.New.Over && !binary(d.Old.Data) && !binary(d.New.Data) && unified(small, d.Old.Data, d.New.Data) {
			out.WriteString(small.String())
		} else if d.Old.Empty() {
			out.WriteString("the first one is empty, the second is not\n")
		} else {
			out.WriteString("the second one is empty, the first is not\n")
		}
	case binary(d.Old.Data) || binary(d.New.Data):
		out.WriteString("binary content differs\n")
	case d.Old.Over || d.New.Over || !unified(out, d.Old.Data, d.New.Data):
		out.WriteString("too large or too different to show\n")
	}
	_, err = fmt.Fprint(g.out, out)
	return err
}

// one says what to compare, when only one thing was given.
func (c *diffCmd) one(g *cli) error {
	source, name, there := g.home.Finder().Pasted(c.Source)
	switch text := "diff compares two versions"; {
	case !there:
		return store.ErrUsage{Text: text + ", so name a file, a chat or a row too: keep diff SOURCE NAME; or two references, each in quotes"}
	case strings.HasSuffix(name, "/"):
		return store.ErrUsage{Text: text + " of one file, and that is a folder. What is in it: keep latest " + source + " " + store.ShellWord(name)}
	default:
		return store.ErrUsage{Text: text + ". The newest one and the one before it: keep diff " + source + " " + store.ShellWord(name) + ". Others: two references, each in quotes"}
	}
}

func binary(b []byte) bool { return bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) }

// Above these, two files are only said to differ: time grows with lines times changes, memory with
// the changes squared.
const (
	diffLines   = 100_000 // of each side
	diffChanges = 2_000   // lines taken out and put in
	diffContext = 3
)

// split keeps the line breaks, so that a last line without one is not the same as with one.
func split(b []byte) []string {
	l := strings.SplitAfter(string(b), "\n")
	if l[len(l)-1] == "" {
		l = l[:len(l)-1]
	}
	return l
}

type edit struct {
	op   byte // ' ', '-' or '+'
	line string
}

// unified writes the hunks of a unified diff, or gives false, with nothing written, above the limits.
func unified(out *strings.Builder, a, b []byte) bool {
	x, y := split(a), split(b)
	if len(x) > diffLines || len(y) > diffLines {
		return false
	}
	edits, ok := script(x, y)
	if !ok {
		return false
	}
	ax, by := 0, 0 // lines of each side before edits[i]
	for i := 0; i < len(edits); {
		if edits[i].op == ' ' {
			i, ax, by = i+1, ax+1, by+1
			continue
		}
		from := max(0, i-diffContext)
		end := i // after the last change of this hunk
		for j := i; j < len(edits) && j-end <= 2*diffContext; j++ {
			if edits[j].op != ' ' {
				end = j + 1
			}
		}
		to := min(len(edits), end+diffContext)
		a0, b0 := ax-(i-from), by-(i-from)
		var body strings.Builder
		n, m := 0, 0
		for j := from; j < to; j++ {
			e := edits[j]
			if e.op != '+' {
				n++
			}
			if e.op != '-' {
				m++
			}
			body.WriteByte(e.op)
			body.WriteString(e.line)
			if !strings.HasSuffix(e.line, "\n") {
				body.WriteString("\n\\ No newline at end of file\n")
			}
		}
		fmt.Fprintf(out, "@@ -%s +%s @@\n%s", span(a0, n), span(b0, m), body.String())
		ax, by, i = a0+n, b0+m, to
	}
	return true
}

// span is how a hunk says where it is: the first line and how many.
func span(before, n int) string {
	switch n {
	case 0:
		return fmt.Sprintf("%d,0", before)
	case 1:
		return fmt.Sprint(before + 1)
	}
	return fmt.Sprintf("%d,%d", before+1, n)
}

// script is the shortest way from x to y, by Myers' algorithm, given up after diffChanges.
func script(x, y []string) (out []edit, ok bool) {
	head := 0
	for head < len(x) && head < len(y) && x[head] == y[head] {
		out = append(out, edit{' ', x[head]})
		head++
	}
	x, y = x[head:], y[head:]
	tail := 0
	for tail < len(x) && tail < len(y) && x[len(x)-1-tail] == y[len(y)-1-tail] {
		tail++
	}
	common := x[len(x)-tail:]
	x, y = x[:len(x)-tail], y[:len(y)-tail]
	n, m := len(x), len(y)
	// trace[d][(k+d)/2] is how far in x one gets on diagonal k = i-j with d changes.
	var trace [][]int32
	at := func(d, k int) int { return int(trace[d][(k+d)/2]) }
	down := func(d, k int) bool { return k == -d || k != d && at(d-1, k-1) < at(d-1, k+1) }
	found := false
	for d := 0; !found; d++ {
		if d > diffChanges {
			return nil, false
		}
		trace = append(trace, make([]int32, d+1))
		for k := -d; k <= d && !found; k += 2 {
			i := 0
			if d > 0 && down(d, k) {
				i = at(d-1, k+1)
			} else if d > 0 {
				i = at(d-1, k-1) + 1
			}
			for i < n && i-k < m && x[i] == y[i-k] {
				i++
			}
			trace[d][(k+d)/2] = int32(i)
			found = i >= n && i-k >= m
		}
	}
	var back []edit
	i, j := n, m
	for d := len(trace) - 1; i > 0 || j > 0; d-- {
		k, pi, pj := i-j, 0, 0
		insert := d > 0 && down(d, k)
		if insert {
			pi = at(d-1, k+1)
			pj = pi - k - 1
		} else if d > 0 {
			pi = at(d-1, k-1)
			pj = pi - k + 1
		}
		for i > pi && j > pj && x[i-1] == y[j-1] {
			i, j = i-1, j-1
			back = append(back, edit{' ', x[i]})
		}
		if d == 0 {
			break
		}
		if insert {
			j--
			back = append(back, edit{'+', y[j]})
		} else {
			i--
			back = append(back, edit{'-', x[i]})
		}
	}
	// Within one run of changes, what goes comes before what comes in, as diff writes it.
	var plus []edit
	for h := len(back) - 1; h >= 0; h-- {
		switch e := back[h]; e.op {
		case '+':
			plus = append(plus, e)
		case '-':
			out = append(out, e)
		default:
			out = append(append(out, plus...), e)
			plus = nil
		}
	}
	out = append(out, plus...)
	for _, l := range common {
		out = append(out, edit{' ', l})
	}
	return out, true
}
