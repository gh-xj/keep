package cli

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

type runCmd struct {
	Source  string        `arg:"" help:"A source of files."`
	Command []string      `arg:"" passthrough:"" name:"command" help:"After --: the command and its arguments. No shell reads them."`
	Name    string        `required:"" help:"What its standard output is to be called; its standard error, if any, is NAME.stderr."`
	Under   string        `placeholder:"FOLDER" help:"Put them into this folder of the source."`
	Covers  string        `help:"As for put: the period this covers, or none."`
	Timeout time.Duration `default:"10m" help:"End the command, and what it started, after this long."`
	Note    []string      `sep:"none" placeholder:"KEY=VALUE" help:"As for put."`
	By      string        `env:"KEEP_BY" help:"Who hands this over (default: $KEEP_BY)."`
	Refs    bool          `help:"As for put: print the line by which to cite each file."`
	JSON    bool          `help:"Answer with one JSON object."`
}

func (c *runCmd) Run(g *cli) error {
	command := c.Command
	if len(command) > 0 && command[0] == "--" {
		command = command[1:]
	}
	if len(c.Command) > 0 && strings.HasPrefix(c.Command[0], "-") && c.Command[0] != "--" { // or it would be taken for the program
		return store.ErrUsage{Text: "run has no " + c.Command[0] + "; its own switches are in keep run --help, and the command comes after --. Nothing was run"}
	}
	r, err := g.home.Run(c.Source, store.RunOptions{Command: command, Name: c.Name, Under: c.Under, Covers: c.Covers, Timeout: c.Timeout, Notes: c.Note, By: c.By})
	if r == nil {
		return err
	}
	for _, d := range r.Doubts {
		fmt.Fprintf(g.err, "%s: arrival %d is stored but marked: %s: %d. keep check stays red until source.yaml explains or voids it\n", r.Source, r.Arrival, d.What, d.Count)
		g.code = exitMarked
	}
	if r.Run.Failed() {
		open := ""
		if len(r.Refs) > 0 {
			open = fmt.Sprintf(" Read it: keep latest '%s'.", r.Refs[0])
		}
		good := "there is no good version of it yet"
		if r.Said.Before != "" {
			good = fmt.Sprintf("the good version from before is still there, and is what you get from: keep latest %s '%s'", r.Source, strings.ReplaceAll(r.Said.Before, "'", `'\''`))
		}
		fmt.Fprintf(g.err, "%s: THE COMMAND FAILED: %s. What it printed is kept as arrival %d, but not taken for an answer.%s\n%s: %s. Mend the command and run it again\n", r.Source, r.Run.How(), r.Arrival, open, r.Source, good)
		g.code = exitMarked
	}
	for _, l := range r.Said.Stderr {
		fmt.Fprintf(g.err, "%s: standard error: %s\n", r.Source, l)
	}
	if r.Said.Blank && r.Said.Quiet && !r.Run.Failed() {
		fmt.Fprintf(g.err, "%s: it printed nothing at all, neither output nor an error; if you expected something, look again\n", r.Source)
	}
	if !c.Refs {
		r.Refs = nil
	}
	size := fmt.Sprintf("%d lines, %d bytes", r.Said.Lines, r.Said.Bytes)
	if r.Said.Lines == 1 {
		size = strings.Replace(size, "lines", "line", 1)
	}
	if c.JSON {
		return errors.Join(err, g.json(map[string]any{"source": r.Source, "arrival": r.Arrival, "handed": r.Handed, "kept": r.Kept, "new_versions": r.Versions, "marked": len(r.Doubts) > 0, "refs": r.Refs, "run": r.Run, "output": map[string]any{"lines": r.Said.Lines, "bytes": r.Said.Bytes}}))
	}
	if !r.Run.Failed() { // that would read as if all were well
		status := g.out
		if c.Refs {
			status = g.err
		}
		fmt.Fprintf(status, "%s: arrival %d: %d new files, %d already kept; it printed %s\n", r.Source, r.Arrival, r.Kept, r.Handed-r.Kept, size)
	}
	for _, l := range r.Refs {
		fmt.Fprintln(g.out, l)
	}
	return err
}
