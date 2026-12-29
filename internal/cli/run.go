package cli

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

type addCmd struct {
	Folder string   `arg:"" optional:"" help:"Where it goes: the folder of a task, such as trips:W-0137 (a task is always said whole); . is no folder. Always the first word."`
	Paths  []string `arg:"" optional:"" name:"file" help:"Files or folders, or - for standard input. Instead: -- COMMAND ARGS..., which is run, and what it printed is stored; no shell reads it."`

	Source  string         `placeholder:"NAME" help:"A source of files that is not the project whose .keep is here."`
	From    *string        `placeholder:"ADDRESS" help:"Where it came from; the same as --note from=ADDRESS."`
	Note    []string       `sep:"none" placeholder:"KEY=VALUE" help:"As for put."`
	Name    string         `help:"What the one file is to be called, or standard input, or what the command prints (default for that: a name made from the command, the same for the same command); its standard error, if any, is NAME.stderr."`
	By      string         `env:"KEEP_BY" help:"Who hands this over (default: $KEEP_BY)."`
	Taken   *string        `help:"Files: as for put."`
	JSON    bool           `help:"Answer with one JSON object."`
	DryRun  bool           `help:"Files: store nothing, only say what this would do and what each file would be called."`
	MustSay []string       `sep:"none" placeholder:"TEXT" help:"Commands: what the output has to have in it, letter for letter and as whole words and numbers (5 is not in 5k, nor known in unknown); again for more. With a line break before and after it, it has to be a whole line: $'\\nTEXT\\n'. If it lacks one, the command counts as failed: exit 3, and no line to cite the output by."`
	Timeout *time.Duration `help:"Commands: end the command, and what it started, after this long (default 10m)."`

	Under   *string `hidden:""` // the rest are words of put, only to say what to do instead
	Covers  *string `hidden:""`
	Refs    bool    `hidden:""`
	Nothing bool    `hidden:""`
}

// call writes a call of add, for a message.
func call(folder string, words ...string) string {
	out := "keep add " + folder
	for _, w := range words {
		out += " " + store.ShellWord(w)
	}
	return out
}

// at writes the folder of a suggested call: a task is said whole, and whose it is nobody can tell from here.
func (c *addCmd) at(folder string) string {
	if c.Source == "" && bareTask.MatchString(folder) {
		return "PROJECT:" + folder
	}
	return store.ShellWord(folder)
}

// wrong says what was probably meant, when the words are not those of add.
func (c *addCmd) wrong(g *cli) string {
	words := c.Paths
	if c.Folder != "" {
		words = append([]string{c.Folder}, c.Paths...)
	}
	if g.dashed {
		words = append(slices.Clone(words), "--")
		words = append(words, g.command...)
	}
	line := call("PROJECT:TASK", words...)
	switch {
	case strings.HasPrefix(c.Folder, "keep:"):
		return c.cited(g)
	case c.Under != nil:
		if names, _ := g.home.Names(); c.Source == "" && slices.Contains(names, c.Folder) {
			return "add has no --under, the folder is the first word: " + call(store.ShellWord(*c.Under), c.Paths...) + " --source " + c.Folder
		}
		return "add has no --under, the folder is the first word: " + call(c.at(*c.Under), words...)
	case c.Covers != nil:
		return "add has no --covers: a source that needs a period is for put, as in keep put SOURCE FILE --covers 2026-03"
	case c.Refs:
		return "add has no --refs: it always prints the line to cite each file by, so leave it out"
	case c.Nothing:
		return "add has no --nothing: to say that you looked and there was nothing: keep put SOURCE --nothing"
	case g.dashed && len(g.command) == 0:
		return "there is no command behind --: " + call("PROJECT:TASK", "page.html") + ", or keep add PROJECT:TASK -- COMMAND ARGS..."
	case c.Folder == "" && len(words) == 0:
		return "say the folder, then what to store: keep add PROJECT:TASK FILE..., or keep add PROJECT:TASK -- COMMAND ARGS..."
	case c.Folder == "":
		return "the folder comes first, and . is no folder: " + line
	case !g.dashed && !taskLike.MatchString(c.Folder) && c.missing():
		if _, err := exec.LookPath(c.Folder); err == nil {
			return "the folder comes first, and a command after --: " + call("PROJECT:TASK", append([]string{"--"}, words...)...)
		}
	}
	if info, err := os.Stat(c.Folder); c.Folder != "." && err == nil && !info.IsDir() || c.Folder == "-" || len(words) == 1 && !taskLike.MatchString(c.Folder) && filepath.Ext(c.Folder) != "" {
		if len(c.Paths) > 0 && taskLike.MatchString(c.Paths[0]) {
			return "the folder comes first: " + call(c.at(c.Paths[0]), append([]string{c.Folder}, c.Paths[1:]...)...)
		}
		return "the folder comes first, and . is no folder: " + line
	}
	names, _ := g.home.Names()
	switch {
	case c.Source == "" && slices.Contains(names, c.Folder):
		rest := call("PROJECT:TASK", words[1:]...)
		if len(words) == 1 {
			rest = "keep add PROJECT:TASK FILE, or keep add PROJECT:TASK -- COMMAND ARGS..."
		}
		instead := "keep add FOLDER --source " + c.Folder
		if s, err := g.home.Open(c.Folder); err == nil && filepath.Base(s.Folder) == ".keep" { // a project is named before its task
			instead = "keep add " + c.Folder + ":TASK"
		}
		return c.Folder + " is a source, and the first word is a folder: " + strings.ReplaceAll(rest, "keep add PROJECT:TASK", instead)
	case filepath.IsAbs(c.Folder) || strings.HasPrefix(filepath.Clean(c.Folder)+"/", "../"):
		return "the first word is a folder inside the source, such as W-0137: " + call("PROJECT:TASK", c.Paths...)
	case g.dashed && len(c.Paths) > 0:
		return "files or a command, not both: " + call(c.at(c.Folder), c.Paths...) + ", and then " + call(c.at(c.Folder), append([]string{"--"}, g.command...)...)
	case g.dashed:
		if x := g.command[0]; len(g.command) == 1 && strings.ContainsRune(x, ' ') {
			if _, err := os.Stat(x); err != nil {
				return "no quotes around the whole command (for a pipe: -- sh -c '...'): keep add " + c.at(c.Folder) + " -- " + x
			}
		}
	case len(c.Paths) == 0:
		return "there is nothing to store: " + call(c.at(c.Folder), "page.html") + ", or keep add " + c.at(c.Folder) + " -- COMMAND ARGS..."
	case len(c.Paths) > 1 && slices.Contains(c.Paths, "-"):
		return "- is standard input and stands alone: " + call(c.at(c.Folder), "-") + " < page.html"
	default:
		x := c.Paths[0]
		if _, err := os.Stat(x); err != nil && x != "-" {
			program, _, spaced := strings.Cut(x, " ")
			if _, err := exec.LookPath(program); err == nil {
				if spaced && len(c.Paths) == 1 {
					return "a command comes after --, without quotes around the whole of it (for a pipe: -- sh -c '...'): keep add " + c.at(c.Folder) + " -- " + x
				}
				return "there is no file " + x + "; a command comes after --: " + call(c.at(c.Folder), append([]string{"--"}, c.Paths...)...)
			}
		}
	}
	given := []string{}
	if !g.dashed {
		for flag, on := range map[string]bool{"--timeout": c.Timeout != nil, "--must-say": len(c.MustSay) > 0} {
			if on {
				given = append(given, flag)
			}
		}
		slices.Sort(given)
		if len(given) > 0 {
			value := map[string]string{"--timeout": "10m", "--must-say": "TEXT"}[given[0]]
			return given[0] + " is for a command, and there is none: keep add " + c.at(c.Folder) + " " + given[0] + " " + value + " -- COMMAND ARGS..."
		}
		return ""
	}
	switch {
	case c.DryRun:
		return "--dry-run is for files: what a command would print is not known without running it, so leave it out"
	case c.Taken != nil:
		return "--taken is for files: what a command prints is read when it runs, so leave it out"
	}
	return ""
}

// cited is for a citation in place of the folder: what is meant is the folder that it is in.
func (c *addCmd) cited(g *cli) string {
	text := "the first word is a folder in the source, not a citation or SOURCE/FOLDER"
	source, name, there := g.home.Finder().Pasted(c.Folder)
	s, err := g.home.Open(source)
	if err != nil {
		return text + ": " + call("PROJECT:TASK", "FILE")
	}
	folder := strings.TrimSuffix(name, "/")
	if there && folder == name {
		folder = path.Dir(name)
	}
	rest := slices.DeleteFunc(slices.Clone(c.Paths), func(p string) bool { return strings.HasPrefix(p, "sha256:") })
	if g.dashed {
		rest = append([]string{"--"}, g.command...)
	} else if len(rest) == 0 {
		rest = []string{"FILE"}
	}
	if s.InProject() {
		return text + ": " + call(store.ShellWord(source+":"+folder), rest...)
	}
	return text + ": " + call(store.ShellWord(folder), append([]string{"--source", source}, rest...)...)
}

var bareTask = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,9}-[0-9]+(/|$)`)

var taskLike = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*[:/])?[A-Z][A-Z0-9]{0,9}-[0-9]+(/|$)`)

// missing says that one of the files is not there.
func (c *addCmd) missing() bool {
	return slices.ContainsFunc(c.Paths, func(p string) bool {
		_, err := os.Stat(p)
		return p != "-" && err != nil
	})
}

func (c *addCmd) Run(g *cli) error {
	here, err := g.home.WhereAmI(c.Source, c.Folder)
	if err != nil {
		return err
	}
	g.home.Adds, g.home.Named = true, c.Name
	if text := c.wrong(g); text != "" {
		return store.ErrUsage{Text: text + "; nothing was stored or run"}
	}
	place, err := here.Place(c.Source, c.Folder, true)
	if err == nil && place.Source == "" {
		names, _ := g.home.Names()
		example := "keep add PROJECT:" + c.Folder + " ..."
		if !taskLike.MatchString(c.Folder) {
			example = "keep add " + c.at(c.Folder) + " ... --source NAME"
		}
		if source, _, _ := g.home.Finder().Pasted(c.Folder); source != "" {
			return store.ErrUsage{Text: c.cited(g) + ". Nothing was stored or run"}
		}
		err = store.ErrUsage{Text: "which project? There is no .keep in this folder or above it, so say it: " + example + ". Nothing was stored or run. Known: " + cmp.Or(strings.Join(names, ", "), "none yet")}
	}
	if err != nil {
		return here.NoSource(err, true)
	}
	if place.Under == "." {
		place.Under = ""
	}
	s, err := g.home.Open(place.Source)
	if err != nil {
		return here.NoSource(err, true)
	}
	if s.Kind == store.Rows {
		return store.ErrUsage{Text: s.Name + " takes rows, and add is for files: keep put " + s.Name + " OBJECT.jsonl. Nothing was stored or run"}
	}
	if s.Every != "none" || s.Due != "" {
		return store.ErrUsage{Text: s.Name + " needs the period that a file covers, so it is for put: keep put " + s.Name + " FILE --covers 2026-03. Nothing was stored or run"}
	}
	notes := c.Note
	if c.From != nil {
		notes = append(slices.Clone(notes), "from="+*c.From)
	}
	if !g.dashed {
		p := &putCmd{Source: place.Source, Under: place.Under, Paths: c.Paths, Note: notes, Name: c.Name, By: c.By, Taken: c.Taken, JSON: c.JSON, DryRun: c.DryRun, Refs: true}
		return p.store(g, here, place, nil, nil)
	}
	return c.command(g, here, place, notes)
}

// command runs what stands behind -- and stores what it printed.
func (c *addCmd) command(g *cli, here *store.Here, place store.Goes, notes []string) error {
	timeout := 10 * time.Minute
	if c.Timeout != nil {
		timeout = *c.Timeout
	}
	r, err := g.home.Run(place.Source, store.RunOptions{Command: g.command, Name: c.Name, Under: place.Under, Timeout: timeout, Notes: notes, By: c.By, MustSay: c.raw(g.args)})
	noTask := ""
	if r != nil {
		g.folder(place)
		cite := "" // of what the command printed, when that is an answer: one that failed is run again
		if !r.Run.Failed() && len(r.Set) > 0 && r.Set[0].Bytes > 0 {
			cite = r.Said.Read
		}
		noTask = g.noTask(r, place, false, cite)
	}
	if r == nil {
		return here.NoSource(err, true)
	}
	if x := r.Run.Script; x != nil && x.Path != "" {
		fmt.Fprintf(g.err, "%s: kept with it: %s, as it was before the run\n", r.Source, x.Path)
	} else if x != nil {
		fmt.Fprintf(g.err, "%s: the script is too large to keep, or no text, so only its place and hash are written down: %s\n", r.Source, x.Origin)
	}
	g.unasked(r, false)
	for _, d := range r.Doubts {
		fmt.Fprintf(g.err, "%s: arrival %d is stored but marked: %s: %d. keep check stays red until %s explains or voids it\n", r.Source, r.Arrival, d.Text(), d.Count, r.Yaml)
		g.code = exitMarked
	}
	if r.Run.Failed() {
		open := ""
		if r.Said.Read != "" {
			open = " Read it: keep latest " + store.ShellWord(r.Said.Read) + "." // a name can have a ' in it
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
	for _, x := range r.Run.NotSaid {
		if strings.HasPrefix(x, "^") || strings.HasSuffix(x, "$") {
			fmt.Fprintf(g.err, "%s: ^ and $ are looked for as they are; a whole line is written with its line breaks: --must-say $'\\nTEXT\\n'\n", r.Source)
			break
		}
	}
	for _, l := range r.Said.Found {
		fmt.Fprintf(g.err, "%s: %s\n", r.Source, l)
	}
	if r.Run.Failed() || c.JSON {
		g.wroteErrors(r)
	}
	if r.Said.Blank && r.Said.Quiet && !r.Run.Failed() {
		fmt.Fprintf(g.err, "%s: it printed nothing at all, neither output nor an error; if you expected something, look again\n", r.Source)
	}
	lines := r.Refs
	if r.Run.Failed() { // REF=$(keep add ...) is to get nothing from a command that failed
		lines = nil
	} else if r.Said.Blank {
		fmt.Fprintf(g.err, "%s: no line to cite an empty output by: it looks the same when the word, the folder or the encoding was wrong. Let the same command also find something that must be there, and ask for it with --must-say\n", r.Source)
	}
	if r.Said.Zero && !r.Run.Failed() {
		fmt.Fprintf(g.err, "%s: it printed only 0. A wrong word, folder or encoding (UTF-16) gives that too: let the same command also count something that must be there, and ask for it with --must-say\n", r.Source)
	}
	if r.Said.Header && !r.Run.Failed() {
		fmt.Fprintf(g.err, "%s: it printed only one row, which looks like the names of columns, and nothing below it; if you expected rows, look again\n", r.Source)
	}
	size := fmt.Sprintf("%d lines, %d bytes", r.Said.Lines, r.Said.Bytes)
	if r.Said.Lines == 1 {
		size = strings.Replace(size, "lines", "line", 1)
	}
	defer g.commit(r)
	defer g.unsaid(r)
	if c.JSON {
		out := map[string]any{"source": r.Source, "arrival": r.Arrival, "handed": r.Handed, "kept": r.Kept, "new_versions": r.Versions, "marked": len(r.Doubts) > 0, "refs": r.Refs, "run": r.Run, "output": map[string]any{"lines": r.Said.Lines, "bytes": r.Said.Bytes}}
		g.doubts(out, r)
		return errors.Join(err, g.jsonThen(out, "to_commit", r.ToCommit, "no_task", noTask))
	}
	if !r.Run.Failed() { // that would read as if all were well
		fmt.Fprintf(g.err, "%s: arrival %d: %d new files, %d already kept; it printed %s\n", r.Source, r.Arrival, r.Kept, r.Handed-r.Kept, size)
	}
	if !r.Run.Failed() { // right beside the line to cite, where it is not missed
		g.wroteErrors(r)
	}
	for _, l := range lines {
		fmt.Fprintln(g.out, l)
	}
	return err
}

// wroteErrors says once that the command wrote to standard error, and how that begins.
func (g *cli) wroteErrors(r *store.Record) {
	n := len(r.Said.Stderr)
	if n == 0 {
		return
	}
	more := ""
	if r.Said.Errors > n {
		more = fmt.Sprintf(" ... (%d lines)", r.Said.Errors)
	}
	where := ""
	if !r.Run.Failed() {
		where = ". That is kept too, and cited by the line that has .stderr in it"
	}
	fmt.Fprintf(g.err, "%s: note: the command also wrote to standard error: %s%s%s\n", r.Source, strings.Join(r.Said.Stderr, " | "), more, where)
}

// leftover speaks of what add ran and keep could not store. ls and check say it, and no longer each add: it is seldom of whoever stores now.
func (g *cli) leftover() {
	dirs := store.Leftover()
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
	fmt.Fprintf(g.err, "note: what earlier runs printed and could not be stored still lies there: %d: %s%s. It may be of another session, and the only copy: run.json in it has the command. Delete only what you left there yourself\n", len(dirs), strings.Join(some, ", "), more)
}

// raw gives the texts of --must-say as they were given. The library that reads the command line turns
// bytes that are not UTF-8 into other ones.
func (c *addCmd) raw(args []string) (mustSay []string) {
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[:i]
	}
	for i, a := range args {
		if v, ok := strings.CutPrefix(a, "--must-say="); ok {
			mustSay = append(mustSay, v)
		} else if a == "--must-say" && i+1 < len(args) {
			mustSay = append(mustSay, args[i+1])
		}
	}
	if len(mustSay) != len(c.MustSay) {
		return c.MustSay
	}
	return mustSay
}
