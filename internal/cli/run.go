package cli

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

type runCmd struct {
	Source    string        `arg:"" help:"A source of files."`
	Command   []string      `arg:"" passthrough:"" name:"command" help:"After --: the command and its arguments. No shell reads them."`
	Name      string        `help:"What its standard output is to be called (default: a name made from the command, the same for the same command); its standard error, if any, is NAME.stderr."`
	Under     string        `placeholder:"FOLDER" help:"Put them into this folder of the source."`
	Covers    string        `help:"As for put: the period this covers, or none."`
	Timeout   time.Duration `default:"10m" help:"End the command, and what it started, after this long."`
	MustSay   []string      `sep:"none" placeholder:"TEXT" help:"What the output has to have in it, letter for letter and as whole words and numbers (5 is not in 5k, nor known in unknown); again for more. If it lacks one, the command counts as failed: exit 3, and no line to cite the output by."`
	OK        []string      `name:"ok" placeholder:"CODES" help:"Exit codes that are an answer too, such as 0,1 for grep or diff."`
	NotALogin []string      `name:"not-a-login" sep:"none" placeholder:"FIELD=WHY" help:"As for put, but only for the script that is kept: let this field of it through, with the reason."`
	Note      []string      `sep:"none" placeholder:"KEY=VALUE" help:"As for put."`
	By        string        `env:"KEEP_BY" help:"Who hands this over (default: $KEEP_BY)."`
	Refs      bool          `help:"As for put: print the line by which to cite each file."`
	JSON      bool          `help:"Answer with one JSON object."`
}

func (c *runCmd) Run(g *cli) error {
	command := c.Command
	c.MustSay, command = c.raw(g.args, command)
	if len(command) > 0 && command[0] == "--" {
		command = command[1:]
	}
	if len(c.Command) > 0 && strings.HasPrefix(c.Command[0], "-") && c.Command[0] != "--" { // or it would be taken for the program
		return store.ErrUsage{Text: "run has no " + c.Command[0] + "; its own switches are in keep run --help, and the command comes after --. Nothing was run"}
	}
	var ok []int
	for _, x := range c.OK {
		n, err := strconv.Atoi(strings.TrimSpace(x))
		if err != nil {
			return store.ErrUsage{Text: fmt.Sprintf("--ok takes exit codes, such as --ok 0,1; not %q. Nothing was run", x)}
		}
		ok = append(ok, n)
	}
	here, err := g.home.WhereAmI()
	how := ""
	if err == nil {
		c.Under, how, err = here.Folder(g.home, c.Source, c.Under)
	}
	if err != nil {
		return err
	}
	r, err := g.home.Run(c.Source, store.RunOptions{Command: command, Name: c.Name, Under: c.Under, Covers: c.Covers, Timeout: c.Timeout, Notes: c.Note, By: c.By, MustSay: c.MustSay, OK: ok, NotALogin: c.NotALogin})
	g.leftover(err)
	if r == nil {
		return err
	}
	g.folder(r, c.Under, how)
	if x := r.Run.Script; x != nil && x.Path != "" {
		fmt.Fprintf(g.err, "%s: kept with it: %s, as it was before the run\n", r.Source, x.Path)
	} else if x != nil {
		fmt.Fprintf(g.err, "%s: the script is too large to keep, or no text, so only its place and hash are written down: %s\n", r.Source, x.Origin)
	}
	for _, x := range r.NotALogin {
		fmt.Fprintf(g.err, "%s: let through in the script as no login: %s\n", r.Source, x.Field)
	}
	if len(r.Unwaived) > 0 {
		fmt.Fprintf(g.err, "%s: --not-a-login was not needed, nothing was let through for: %s\n", r.Source, strings.Join(r.Unwaived, ", "))
	}
	g.mayHold(r, false)
	for _, d := range r.Doubts {
		fmt.Fprintf(g.err, "%s: arrival %d is stored but marked: %s: %d. keep check stays red until source.yaml explains or voids it\n", r.Source, r.Arrival, d.What, d.Count)
		g.code = exitMarked
	}
	if r.Run.Failed() {
		open := ""
		if r.Said.Read != "" {
			open = fmt.Sprintf(" Read it: keep latest '%s'.", r.Said.Read)
		}
		good := "there is no good version of it yet"
		if r.Said.Before != "" {
			good = fmt.Sprintf("the good version from before is still there, and is what you get from: keep latest %s '%s'", r.Source, strings.ReplaceAll(r.Said.Before, "'", `'\''`))
		}
		failed := "THE COMMAND FAILED"
		if r.Run.Ended() {
			failed = "NO ANSWER"
		}
		fmt.Fprintf(g.err, "%s: %s: %s. What it printed is kept as arrival %d, but not taken for an answer.%s\n%s: %s. Mend the command and run it again\n", r.Source, failed, r.Run.How(), r.Arrival, open, r.Source, good)
		g.code = exitMarked
	}
	for _, l := range r.Said.Stderr {
		fmt.Fprintf(g.err, "%s: standard error: %s\n", r.Source, l)
	}
	if r.Run.Exit != 0 && !r.Run.Failed() {
		fmt.Fprintf(g.err, "%s: exit %d, which --ok takes for an answer\n", r.Source, r.Run.Exit)
	}
	if r.Said.Blank && r.Said.Quiet && !r.Run.Failed() {
		fmt.Fprintf(g.err, "%s: it printed nothing at all, neither output nor an error; if you expected something, look again\n", r.Source)
	}
	lines := r.Refs
	if !c.Refs {
		if r.Refs = nil; len(lines) > few || r.Run.Failed() {
			lines = nil
		}
	} else if r.Said.Blank && !r.Run.Failed() {
		fmt.Fprintf(g.err, "%s: no line to cite an empty output by: it looks the same when the word, the folder or the encoding was wrong. Let the same command also find something that must be there, and ask for it with --must-say\n", r.Source)
	}
	if r.Said.Zero && !r.Run.Failed() {
		fmt.Fprintf(g.err, "%s: it printed only 0. A wrong word, folder or encoding (UTF-16) gives that too: let the same command also count something that must be there, and ask for it with --must-say\n", r.Source)
	}
	size := fmt.Sprintf("%d lines, %d bytes", r.Said.Lines, r.Said.Bytes)
	if r.Said.Lines == 1 {
		size = strings.Replace(size, "lines", "line", 1)
	}
	if c.JSON {
		return errors.Join(err, g.json(map[string]any{"source": r.Source, "arrival": r.Arrival, "handed": r.Handed, "kept": r.Kept, "new_versions": r.Versions, "marked": len(r.Doubts) > 0, "refs": r.Refs, "may_hold_login": append([]string{}, r.MayHold...), "run": r.Run, "output": map[string]any{"lines": r.Said.Lines, "bytes": r.Said.Bytes}}))
	}
	if !r.Run.Failed() { // that would read as if all were well
		status := g.out
		if c.Refs {
			status = g.err
		}
		fmt.Fprintf(status, "%s: arrival %d: %d new files, %d already kept; it printed %s\n", r.Source, r.Arrival, r.Kept, r.Handed-r.Kept, size)
	}
	for _, l := range lines {
		fmt.Fprintln(g.out, l)
	}
	return err
}

// leftover speaks of what runs before this one printed and keep refused: it may hold a login, and nobody else will.
func (g *cli) leftover(err error) {
	var ran store.ErrRan
	errors.As(err, &ran)
	dirs := slices.DeleteFunc(store.Leftover(), func(d string) bool { return d == ran.Output })
	if len(dirs) == 0 {
		return
	}
	for i := range dirs {
		dirs[i] = store.ShellWord(dirs[i])
	}
	some, more := dirs, ""
	if n := len(dirs) - 3; n > 0 {
		some, more = dirs[:3], fmt.Sprintf(" and %d more", n)
	}
	fmt.Fprintf(g.err, "note: what earlier runs printed and could not be stored may hold a login, and still lies there: %d: %s%s. It may be of another session, and the only copy: run.json in it has the command. Delete only what you left there yourself\n", len(dirs), strings.Join(some, ", "), more)
}

// raw gives the texts and the command as they were given. The library that reads the command line turns
// bytes that are not UTF-8 into other ones.
func (c *runCmd) raw(args, command []string) (mustSay, given []string) {
	if len(command) > len(args) {
		return c.MustSay, command
	}
	given = args[len(args)-len(command):]
	own := args[:len(args)-len(command)]
	for i, a := range own {
		if v, ok := strings.CutPrefix(a, "--must-say="); ok {
			mustSay = append(mustSay, v)
		} else if a == "--must-say" && i+1 < len(own) {
			mustSay = append(mustSay, own[i+1])
		}
	}
	if len(mustSay) != len(c.MustSay) {
		mustSay = c.MustSay
	}
	return mustSay, given
}
