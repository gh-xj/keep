package cli

import (
	"errors"
	"fmt"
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
		fmt.Fprintf(g.err, "%s: THE COMMAND FAILED: %s. What it printed is stored all the same, as arrival %d.%s It is no look and fills no period, and keep latest goes on giving an earlier good version if there is one\n", r.Source, r.Run.How(), r.Arrival, open)
		g.code = exitMarked
	}
	if !c.Refs {
		r.Refs = nil
	} else if r.Renamed > 0 {
		fmt.Fprintf(g.err, "%s: kept before under another name, and cited by that one: %d\n", r.Source, r.Renamed)
	}
	if c.JSON {
		return errors.Join(err, g.json(map[string]any{"source": r.Source, "arrival": r.Arrival, "handed": r.Handed, "kept": r.Kept, "new_versions": r.Versions, "marked": len(r.Doubts) > 0, "refs": r.Refs, "run": r.Run}))
	}
	fmt.Fprintf(g.out, "%s: arrival %d: %d new files, %d already kept\n", r.Source, r.Arrival, r.Kept, r.Handed-r.Kept)
	for _, l := range r.Refs {
		fmt.Fprintln(g.out, l)
	}
	return err
}
