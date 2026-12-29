// Package cli is the command line of keep: seven verbs over internal/store.
package cli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/kong"

	"github.com/gh-xj/keep/internal/citetext"
	"github.com/gh-xj/keep/internal/store"
)

var version = "0.13.0"

const (
	exitOK = iota
	exitProblem
	exitUsage
	exitMarked    // stored whole, but something about it looks wrong
	exitUnreached // it could not be done or looked up, whatever was handed over
)

type cli struct {
	Declare declareCmd `cmd:"" help:"Say once what a source is: who fetches it, how often, how long it may be silent. With --here: make the .keep of the project in this folder, for its originals."`
	Put     putCmd     `cmd:"" help:"Store what came in, whole or not at all. Also to say that you looked and there was nothing."`
	Add     addCmd     `cmd:"" help:"Store files, standard input or what a command printed into the folder of a task, and print the line to cite each by: keep add PROJECT:TASK FILE..., PROJECT:TASK - < FILE, PROJECT:TASK -- COMMAND ARGS.... A command that failed is stored too: exit 3."`
	Latest  latestCmd  `cmd:"" help:"Give back what is kept: every row or file once, in its newest version, rows in order of time. With only a SOURCE, list what there is."`
	Ls      lsCmd      `cmd:"" aliases:"list" help:"List the sources: last look (when the source was read, not when that was stored), newest item, size, number of problems, and when that was checked. Quick; what changed since is checked now."`
	Check   checkCmd   `cmd:"" help:"Look for holes, silence, and lost or changed files. Exits 1 when there is one, 4 when a source could not be looked at; one line each. With --refs-in: say whether every citation in a text holds."`
	Diff    diffCmd    `cmd:"" help:"Say what differs between two references, or between the newest version of a name and the one before it. Exits 0 when the same, 1 when different, 4 when it could not be compared."`

	Version kong.VersionFlag `help:"Print the version."`

	out, err io.Writer
	home     *store.Home
	code     int
	args     []string // as they were given
	command  []string // of add: what stands behind --
	dashed   bool     // add had a --
	answered bool     // some JSON went out
	last     func()   // what is said after everything else
	asked    string   // SOURCE/NAME, where the source stood before a name
}

// cannot says an error as JSON too, for whoever asked for JSON and has got none.
func (g *cli) cannot(args []string, text string, err error) {
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[:i]
	}
	if slices.Contains(args, "--json") && !g.answered {
		out := map[string]any{"error": text}
		if ran := (store.ErrRan{}); errors.As(err, &ran) {
			out["ran"], out["output"], out["put"], out["delete"] = true, ran.Output, ran.Put, ran.Delete
		}
		_ = g.json(out)
	}
}

type declareCmd struct {
	Name  string   `arg:"" optional:"" help:"Short name, a-z 0-9 and -. With --here it can be left out where a .keep is already."`
	Here  bool     `help:"In the .keep of the project in the current folder: its rules and originals then go where the project goes. Files only; needs NAME, --what and --who, or nothing when the .keep came with the project."`
	What  string   `help:"What it is, in a few words."`
	Who   string   `help:"Who fetches it and gets asked when it breaks."`
	Kind  string   `placeholder:"files|rows" help:"files: an export, a statement or a folder that comes again from time to time. rows: something that keeps growing (chats), one JSON object per line."`
	Every string   `help:"Somebody looks at least this often: 1d, 31d; or none."`
	Due   string   `help:"files with periods: how long after the end of a period the next one may take to arrive, such as 45d for a monthly statement that comes two weeks later; or none (default: every and a day)."`
	Quiet string   `help:"files: for how long put --nothing --covers PERIOD may stand for its period, such as 3d; longer rings, because a collector that no longer gets in says it too. rows, required: the longest silence of the whole source that is still normal, such as 30h; or none. One chat or account that falls silent among others does not ring; what must ring alone is declared as a source of its own."`
	ID    []string `help:"rows, required: the fields that make two rows the same item, such as local_id,timestamp."`
	Time  string   `help:"rows, required: the field that says when the item happened."`
	From  string   `help:"Data is expected from this date on (default: from the first item)."`
	Zone  string   `help:"The zone its days and months are counted in, such as Asia/Shanghai (default: this machine's)."`
	At    string   `type:"path" help:"Folder to keep it in (default ~/.local/share/keep/NAME, or $KEEP_ROOT/NAME)."`
	JSON  bool     `name:"json" help:"Answer with one JSON object."`
}

func (c *declareCmd) Run(g *cli) error {
	if c.Zone == "Local" { // each computer would read it as its own
		return store.ErrUsage{Text: "--zone takes a name, such as Asia/Shanghai; without it, it is that of this machine"}
	}
	s := &store.Source{Name: c.Name, What: c.What, Who: c.Who, Kind: c.Kind, Every: c.Every, Due: c.Due, Quiet: c.Quiet, ID: c.ID, Time: c.Time, From: c.From, Zone: c.Zone, Folder: c.At}
	if c.Here {
		if c.At != "" || c.Kind != "" && c.Kind != store.Files {
			return store.ErrUsage{Text: "--here is the folder .keep in this one, for files; leave out --at and --kind"}
		}
		at, err := os.Getwd()
		if err != nil {
			return err
		}
		s.Folder = filepath.Join(at, ".keep")
	} else {
		for _, f := range [][2]string{{"NAME", c.Name}, {"--what", c.What}, {"--who", c.Who}, {"--kind", c.Kind}, {"--every", c.Every}} {
			if f[1] == "" {
				return store.ErrUsage{Text: "missing: " + f[0] + ". A source needs NAME, --what, --who, --kind and --every; the .keep of a project needs --here, NAME, --what and --who"}
			}
		}
	}
	near, listed := []store.Loose{}, true
	if !c.Here { // before it is on the list itself
		near, listed = g.home.Near()
	}
	if err := g.home.Declare(s); err != nil {
		// Nothing to complain about: it is what --here is for, and what check sends to for a source that dropped off the list.
		if errors.Is(err, store.ErrBack) {
			if c.JSON {
				err = g.jsonThen(map[string]any{"source": s.Name, "folder": s.Folder, "zone": s.Zone, "kind": s.Kind}, "to_commit", g.rules(s))
			} else {
				fmt.Fprintf(g.out, "%s: %s is on the list of this computer; days and months are counted in %s\n", s.Name, s.Folder, s.Zone)
				g.rules(s)
				err = nil
			}
			return errors.Join(err, c.unused(s))
		}
		return err
	}
	if len(near) > 0 {
		names := []string{}
		for _, l := range near[:min(len(near), 5)] {
			names = append(names, l.Name+" ("+filepath.Dir(l.Folder)+")")
		}
		more, list := "", ""
		if n := len(near) - len(names); n > 0 {
			more = fmt.Sprintf(" and %d more", n)
		}
		if !listed {
			list = ". Not on the list of this computer yet? Once, in its folder: keep declare --here"
		}
		fmt.Fprintf(g.err, "%s: note: there are projects here that keep their own originals: %s%s. What a task of theirs rests on goes there, or its citations do not open on another computer: keep add PROJECT:TASK FILE%s\n", s.Name, strings.Join(names, ", "), more, list)
	}
	if c.JSON {
		out := map[string]any{"source": s.Name, "folder": s.Folder, "zone": s.Zone, "kind": s.Kind}
		return g.jsonThen(out, "to_commit", g.rules(s))
	}
	if text := s.Never(); text != "" && !c.Here {
		fmt.Fprintf(g.err, "%s: note: %s\n", c.Name, text)
	}
	fmt.Fprintf(g.out, "%s: declared in %s; days and months are counted in %s\n", c.Name, s.Yaml(), s.Zone)
	g.rules(s)
	return nil
}

// unused names what was given and differs from the rules that came with the project. These are what holds: a zone that is
// not taken, and not said, makes other days than the ones that were asked for.
func (c *declareCmd) unused(s *store.Source) error {
	out := []string{}
	for _, x := range [][3]string{{"--what", c.What, s.What}, {"--who", c.Who, s.Who}, {"--kind", c.Kind, s.Kind}, {"--zone", c.Zone, s.Zone}, {"--every", c.Every, s.Every}, {"--due", c.Due, s.Due}, {"--quiet", c.Quiet, s.Quiet}, {"--id", strings.Join(c.ID, ","), strings.Join(s.ID, ",")}, {"--time", c.Time, s.Time}, {"--from", c.From, s.From}} {
		if x[1] != "" && x[1] != x[2] {
			out = append(out, x[0])
		}
	}
	if len(out) == 0 {
		return nil
	}
	return fmt.Errorf("its rules were there before and are not changed, so this was not used: %s. They are edited by hand: %s", strings.Join(out, ", "), s.Yaml())
}

// rules says how the rules of a project get into git, and why at once: they are what keeps git clean off the originals.
func (g *cli) rules(s *store.Source) string {
	if !s.InProject() {
		return ""
	}
	line, open := s.ToCommit()
	if line != "" {
		fmt.Fprintf(g.err, "to commit: %s\n", line)
	}
	if line != "" && open {
		fmt.Fprintf(g.err, "%s: note: as long as git does not have .keep/.gitignore, git clean -fd deletes it, and run once more the originals too\n", s.Name)
	}
	return line
}

type putCmd struct {
	Source  string   `arg:"" optional:"" help:"Can be left out inside a project that has a .keep, or with --under PROJECT:TASK, for files that are there, --list and --saw."`
	Paths   []string `arg:"" optional:"" name:"path" help:"Files or folders. For rows: one OBJECT.jsonl per chat or account, or a folder of them."`
	Covers  string   `help:"files: the period this covers, such as 2026-03 or 2026-03-05..2026-03-31, or none. Missing months are found by it. Not needed for a source declared with --every none."`
	Taken   *string  `help:"When this was read at the source, if not now. For old exports. Without an offset it is a time in the zone of the source. file: nobody knows, so each file goes by its own time, and every answer says that it is only that."`
	Failed  []string `sep:"none" placeholder:"PART" help:"A part (a chat, a file) that could not be read this time; repeat for each. Needs no PATH if nothing else was read. It rings until the next put without it, which says that everything was read, also what this one missed."`
	Partial bool     `help:"You did not look at everything, so this does not count as a look at the whole source."`
	Nothing bool     `help:"You looked and there was nothing to hand over. With --covers PERIOD it stands for that period, in a source of files that declares quiet."`
	Saw     string   `type:"path" placeholder:"LIST" help:"A file, or - for standard input, with the name of everything that is at the source now, one a line; also what is neither new nor due. Files: the path as latest lists it. Rows: OBJECT#ID. latest --gone then tells what is gone."`
	Of      []string `sep:"none" placeholder:"PART" help:"The list has this part, and all of it: an object, a folder, or raw__* for the names that begin with raw__; repeat for each. Each is then compared by itself. Add --partial when these are not all parts of the source."`
	Name    string   `help:"What the one file is to be called, or the content of standard input, when PATH is - (default for that: a name made from its address, or from the time). Rows: OBJECT.jsonl."`
	Under   string   `placeholder:"FOLDER" help:"files: put them into this folder of the source, such as one for each piece of research; . is none. PROJECT:TASK is a task of a project, from any folder; then SOURCE can be left out."`
	Note    []string `sep:"none" placeholder:"KEY=VALUE" help:"Something worth knowing about this arrival that nobody can find out later, such as from=https://example.org/page; repeat for more. What may be a login is taken out of an address."`
	List    string   `type:"path" placeholder:"LIST" help:"files: more files, each with its own address. A file, or - for standard input; on each line a PATH, a tab and the address, or KEY=VALUE, with a tab before each."`
	By      string   `env:"KEEP_BY" help:"Who hands this over (default: $KEEP_BY)."`
	Refs    bool     `help:"Print only the lines by which to cite each file or row; without it they follow the answer, for up to three files. Paste the line into the report; keep latest opens it, keep check --refs-in verifies it."`
	JSON    bool     `help:"Answer with one JSON object."`

	DryRun bool `help:"Store nothing, only say what this would do, with the exit code it would have; with --refs also what each file would be called."`
}

// onlineOnly explains what macOS says when a program reads a file of iCloud or Dropbox that is not on this machine.
func onlineOnly(err error) error {
	if errors.Is(err, syscall.EDEADLK) {
		return fmt.Errorf("%w That file is only in the cloud: open it, or make it available offline, then put it again", err)
	}
	return err
}

func (c *putCmd) Run(g *cli) error {
	if c.Source == "" && c.List == "" && c.Saw == "" {
		return store.ErrUsage{Text: `expected "<source> [<path> ...]"`}
	}
	var saw, list []byte
	if c.Saw == "-" && c.List == "-" || (c.Saw == "-" || c.List == "-") && slices.Contains(c.Paths, "-") {
		return store.ErrUsage{Text: "only one of --saw, --list and PATH can be standard input, not both; write the others to a file"}
	}
	for _, l := range []struct {
		flag, from string
		to         *[]byte
	}{{"--saw", c.Saw, &saw}, {"--list", c.List, &list}} {
		if l.from != "" {
			b, err := readList(l.from)
			if err != nil {
				return store.ErrUsage{Text: l.flag + ": " + err.Error()}
			}
			*l.to = append([]byte{}, b...) // empty is not the same as not given
		}
	}
	here, err := g.home.WhereAmI(c.Source, c.Under)
	if err != nil {
		return err
	}
	g.home.Named = c.Name
	if _, err := os.Stat(c.Source); (here.Source != "" || here.Whose(c.Under)) && (err == nil && (len(c.Paths) == 0 || g.home.Alike(c.Source) == "") || c.Source == "-") && !g.home.Finder().Known(c.Source) { // put FILE, and the source is worked out
		c.Source, c.Paths = "", append([]string{c.Source}, c.Paths...)
	}
	place, err := here.Place(c.Source, c.Under, len(c.Paths) > 0 || c.List != "")
	if err != nil {
		return here.NoSource(err, false)
	}
	if place.Source == "" {
		names, _ := g.home.Names()
		return store.ErrUsage{Text: "which source? There is no .keep in this folder or above it, so say it: keep put SOURCE ..., or --under PROJECT:TASK. Nothing was stored. Known: " + cmp.Or(strings.Join(names, ", "), "none yet")}
	}
	c.Source, c.Under = place.Source, place.Under
	return c.store(g, here, place, saw, list)
}

// store hands over what put, or add, has settled on, and says what came of it.
func (c *putCmd) store(g *cli, here *store.Here, place store.Goes, saw, list []byte) error {
	r, err := g.home.Put(c.Source, store.PutOptions{Paths: c.Paths, Covers: c.Covers, Taken: c.Taken, Failed: c.Failed, Partial: c.Partial, Nothing: c.Nothing,
		Under: c.Under, Notes: c.Note, List: list, By: c.By, Saw: saw, Of: c.Of, Name: c.Name, In: os.Stdin, DryRun: c.DryRun})
	if r == nil {
		return onlineOnly(here.NoSource(err, false))
	}
	g.folder(place)
	cite := "" // of what came by standard input: there is no file to hand over again
	if slices.Contains(c.Paths, "-") && len(r.Refs) == 1 {
		cite = r.Refs[0]
	}
	noTask := g.noTask(r, place, c.DryRun, cite)
	it, arrival := fmt.Sprintf("arrival %d", r.Arrival), any(r.Arrival)
	if c.DryRun { // nothing that could be cited: it is not there. The names are for whoever asks for lines
		if c.Refs {
			names := []string{}
			for _, m := range r.Set {
				names = append(names, m.Path)
			}
			for _, n := range names {
				fmt.Fprintf(g.err, "%s: it would be called %s\n", r.Source, n)
			}
			for _, l := range r.Refs { // not on standard output, or somebody pastes it
				fmt.Fprintf(g.err, "%s: not stored yet; it would be cited as %s\n", r.Source, l)
			}
		}
		it, arrival, r.Refs = "dry run, nothing was stored", nil, nil
	}
	if c.DryRun && r.NoGit != "" {
		fmt.Fprintf(g.err, "%s: note: %s\n", r.Source, r.NoGit)
	}
	if !c.DryRun {
		g.unsaid(r)
	}
	if len(r.Days) == 2 {
		days := r.Days[0].Format(store.Printed)
		if !r.Days[1].Equal(r.Days[0]) {
			days = "each file by its own time, " + days + " to " + r.Days[1].Format(store.Printed)
		}
		fmt.Fprintf(g.err, "%s: note: taken: %s. That is only the time of the files; nobody said when they were read, and it says so from now on. You know it? --taken DAY\n", r.Source, days)
	}
	if !r.Ahead.IsZero() {
		fmt.Fprintf(g.err, "%s: note: a file has a time that is in the future, %s, so the time of storing stands for it\n", r.Source, r.Ahead.Format(store.Printed))
	}
	if n := len(r.Older); n > 0 {
		fmt.Fprintf(g.err, "%s: note: not the newest version, so latest goes on giving the one that was read later: %s%s\n", r.Source, r.Older[0], others(n-1))
	}
	if n := len(r.NoFrom); n > 0 {
		more := ""
		if n > 1 {
			more = fmt.Sprintf(" and %d more", n-1)
		}
		fmt.Fprintf(g.err, "%s: note: the version before it has a note from, and this one has none: %s%s. If it came from the same address, say so next time: --note from=ADDRESS\n", r.Source, r.NoFrom[0], more)
	}
	if len(r.Twice) > 0 {
		fmt.Fprintf(g.err, "%s: note: the same bytes were handed over more than once under one name, and are kept once: %s\n", r.Source, strings.Join(r.Twice, ", "))
	}
	g.unasked(r, c.DryRun)
	for _, d := range r.Doubts {
		if c.DryRun {
			fmt.Fprintf(g.err, "%s: this would be marked: %s: %d\n", r.Source, d.Text(), d.Count)
		} else {
			fmt.Fprintf(g.err, "%s: %s is stored but marked: %s: %d. keep check stays red until %s explains or voids it\n", r.Source, it, d.Text(), d.Count, r.Yaml)
		}
		g.code = exitMarked
	}
	if r.Unread != "" {
		fmt.Fprintf(g.err, "%s: the first row like that: %s\n", r.Source, r.Unread)
	}
	if r.Doubtful != "" {
		fmt.Fprintf(g.err, "%s: note: %s\n", r.Source, r.Doubtful)
	}
	if n := len(r.Unshown); n > 0 && !c.DryRun {
		x, more := r.Unshown[0], ""
		if n > 1 {
			more = fmt.Sprintf(" and %d more", n-1)
		}
		fmt.Fprintf(g.err, "%s: these bytes were kept before, and latest goes on showing the notes of arrival %d, not yours: %s%s. If those are wrong: void that arrival in %s, and put all of its files again\n", r.Source, x.Arrival, x.Path, more, r.Yaml)
	}
	lines, many := r.Refs, false
	if !c.Refs {
		if r.Refs = nil; len(lines) > few || r.Declared.Kind == store.Rows {
			many, lines = r.Declared.Kind == store.Files, nil
		}
	} else if r.Renamed > 0 {
		fmt.Fprintf(g.err, "%s: the bytes were kept before under another name, %s; the new name is on record too%s\n", r.Source, r.Before, others(r.Renamed-1))
	}
	if c.JSON {
		out := map[string]any{"source": r.Source, "arrival": arrival, "dry_run": c.DryRun, "handed": r.Handed, "kept": r.Kept, "new_versions": r.Versions, "marked": len(r.Doubts) > 0, "refs": r.Refs}
		g.doubts(out, r)
		if r.Covers != "" {
			out["covers"], out["counts_up_to"] = r.Covers, r.Filled // null: check does not count it
		}
		if r.TakenFrom != "" {
			out["taken_from"] = r.TakenFrom
		}
		g.commit(r)
		return errors.Join(err, g.jsonThen(out, "to_commit", r.ToCommit, "no_task", noTask))
	}
	status := g.out
	if c.Refs { // L=$(keep put ... --refs) is to hold the lines and nothing else
		status = g.err
	}
	unit := "files"
	if r.Declared.Kind == store.Rows {
		unit = "rows"
	}
	fmt.Fprintf(status, "%s: %s: %d new %s", r.Source, it, r.Kept, unit)
	if r.Versions > 0 {
		fmt.Fprintf(status, " (%d are new versions)", r.Versions)
	}
	fmt.Fprintf(status, ", %d already kept", r.Handed-r.Kept)
	if len(r.Failed) > 0 {
		fmt.Fprintf(status, ", %d parts not read", len(r.Failed))
	}
	switch {
	case r.Covers == "" || r.Partial:
	case len(r.Failed) > 0:
		fmt.Fprint(status, "; not all of it was read, so it fills no period")
	case r.Counts && r.TooLong:
		fmt.Fprintf(status, "; for longer than quiet %s there was only \"nothing\", so keep check rings: look at the source yourself, a collector that no longer gets in says it too", r.Declared.Quiet)
	case r.Counts:
		fmt.Fprintf(status, "; on record: nothing new for %s. After more than %s of that in a row it rings (quiet %s)", r.Covers, r.Declared.Quiet, r.Declared.Quiet)
	case r.Filled == nil && c.Nothing && r.Declared.Quiet == "":
		fmt.Fprintf(status, "; \"nothing\" does not show that %s is there, so check will miss it. If days without anything are normal here, say for how long: a line quiet: 3d in source.yaml, and under changed: {what: quiet, from: none, to: 3d, on: FIRST-SUCH-DAY, why: \"...\"}; then say this again. Or the next file holds both: --covers FROM..TO", r.Covers)
	case r.Filled == nil:
		fmt.Fprintf(status, "; nothing in it is new, so it does not show that %s is there. If nothing came in that time, that is --covers none; if the next one holds both, give it --covers FROM..TO", r.Covers)
	default:
		if early := r.Early(); early != "" {
			fmt.Fprintf(status, "; %s counts only up to %s, when it was read", r.Covers, early)
		}
	}
	if r.Partial {
		fmt.Fprint(status, "; partial, so it does not count as a look and fills no period")
	}
	fmt.Fprintln(status)
	for _, l := range lines {
		fmt.Fprintln(g.out, l)
	}
	if many {
		g.howToCite(r.Source, c.Under)
	}
	g.commit(r)
	return err
}

// commit says what to add to git after something went into a project.
func (g *cli) commit(r *store.Record) {
	if r.ToCommit != "" {
		fmt.Fprintf(g.err, "to commit: %s\n", r.ToCommit)
	}
}

// folder says which folder was worked out, so that a wrong one is seen at once. add says it every time.
func (g *cli) folder(p store.Goes) {
	how := ""
	if p.How != "" {
		how = " (" + p.How + ")"
	}
	if how != "" || len(g.args) > 0 && g.args[0] == "add" {
		fmt.Fprintf(g.err, "%s: folder %s%s\n", p.Source, cmp.Or(p.Under, "none"), how)
	}
}

// howToCite is for whoever stored more files than are cited at once.
func (g *cli) howToCite(source, under string) {
	line := "keep latest " + source
	if under != "" {
		line += " " + store.ShellWord(strings.TrimSuffix(under, "/")+"/")
	}
	fmt.Fprintf(g.err, "%s: the lines to cite them by: %s --refs\n", source, line)
}

const few = 3 // so many files are cited at once, also when nobody asked for the lines

func others(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("; the same for %d more", n)
}

func readList(p string) ([]byte, error) {
	if p == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(p)
}

type latestCmd struct {
	Source string       `arg:"" help:"A source; or a reference, such as 'keep:bank/a.pdf sha256:0123456789abcdef', to get exactly those bytes."`
	Object string       `arg:"" optional:"" help:"One chat, account or file, written to standard output. OBJECT#ID: one row, in its newest version; several id fields are joined with commas. With a / at its end: everything in that folder. Put -- before a name that begins with a dash."`
	To     string       `type:"path" help:"Write everything, or what OBJECT names (a file, a folder), into this empty folder."`
	Since  store.Number `placeholder:"ARRIVAL" help:"Only what came in, or in a newer version, after this arrival. The answer says which arrival to give next time."`
	Refs   bool         `help:"Not the content, but the line by which to cite it, for each file or row asked for."`
	JSON   bool         `help:"The list, or the one file, row or reference asked for, as one JSON object per line: name, reference, arrival, who, notes, where it came from."`
	Gone   bool         `help:"Not the content, but what put --saw found out, a line each: gone, back, or owed (it is there, and its bytes were never handed over), since when, and the name. OBJECT is a part, as in put --of."`
}

func (c *latestCmd) Run(g *cli) error {
	if err := c.citation(g); err != nil {
		return err
	}
	if x := strings.TrimSpace(c.Source + " " + c.Object); citetext.Cited(x) != x {
		c.Source, c.Object = citetext.Cited(x), ""
	}
	if strings.HasPrefix(c.Source, "keep:") {
		ref, ok := citetext.ParseRef(strings.TrimSpace(c.Source + " " + c.Object))
		given := strings.TrimSpace(c.Source + " " + c.Object)
		if source, name := g.home.Finder().Where(strings.TrimPrefix(given, "keep:")); source != "" { // also with the source left out
			given = "keep:" + source + "/" + name
		} else if source, _, _ := strings.Cut(strings.TrimPrefix(given, "keep:"), "/"); citetext.WithoutHash(given) != "" {
			if _, err := g.home.Open(source); err != nil {
				g.asked = strings.TrimPrefix(given, "keep:")
				return err
			}
		}
		if source, name, _ := g.home.Finder().Pasted(given); source != "" && name == "" {
			return store.ErrUsage{Text: "the name of a source stands alone: keep latest " + source}
		}
		if text := citetext.WithoutHash(given); text != "" {
			return store.ErrUsage{Text: text}
		}
		if ok && (c.To != "" || c.Refs) {
			return tooMuch(given, ref.Name, c.To, c.Refs)
		}
		if text := g.home.Finder().Short(given); !ok && text != "" {
			return store.ErrUsage{Text: text}
		}
		if !ok || c.Since > 0 || c.Gone {
			return store.ErrUsage{Text: "a reference looks like 'keep:bank/a.pdf sha256:0123456789abcdef', in quotes, with nothing else; its bytes go to standard output"}
		}
		f := g.home.Finder()
		say := func(err error) error {
			var other store.ErrMisnamed
			if errors.As(err, &other) && other.Ref != "" {
				return fmt.Errorf("%w. They are kept as: %s", err, other.Ref)
			}
			if m := f.Moved(ref); err == nil && m.Source != "" {
				fmt.Fprintln(g.err, "note: "+m.How(ref))
			}
			return err
		}
		if !c.JSON {
			err := say(f.Open(ref, g.guarded()))
			if errors.Is(err, errBinary) {
				size := int64(0)
				if e, _, _ := f.Look(ref); e != nil {
					size = e.Bytes
				}
				return noScreen(size)
			}
			e, named, _ := f.Look(ref)
			if err == nil && !named {
				text, _ := f.Void(ref)
				fmt.Fprintln(g.err, "note: "+text)
			}
			if err == nil && e != nil && e.Failure() != "" {
				fmt.Fprintf(g.err, "printed by a command that failed: %s\n", e.Failure())
			}
			return err
		}
		if err := say(f.Open(ref, io.Discard)); err != nil {
			return err
		}
		e, named, _ := f.Look(ref)
		if !named {
			text, _ := f.Void(ref)
			return errors.New(text)
		}
		if e == nil {
			return errors.New("the bytes are there, but not as a file under that name, so there is nothing more to say about them")
		}
		return g.json(e)
	}
	if c.Gone {
		return c.gone(g)
	}
	if (c.JSON || c.Refs) && c.To != "" {
		return store.ErrUsage{Text: "--json and --refs say what there is, --to writes it; take one of them"}
	}
	if c.Object != "" {
		g.asked = c.Source + "/" + c.Object
	}
	l, err := g.home.Latest(c.Source, store.LatestOptions{Object: c.Object, To: c.To, Since: int(c.Since), Cite: c.JSON || c.Refs}, g.guarded())
	if errors.Is(err, errBinary) {
		size := int64(0)
		if l, err := g.home.Latest(c.Source, store.LatestOptions{Object: c.Object, Cite: true}, io.Discard); err == nil && len(l.List) == 1 {
			size = l.List[0].Bytes
		}
		return noScreen(size)
	}
	if err != nil {
		return err
	}
	for _, e := range l.List {
		if c.JSON {
			if err := g.json(e); err != nil {
				return err
			}
		} else if c.Refs && e.Ref == "" {
			return store.ErrUsage{Text: "in " + c.Source + " it is the rows that are cited; name one, OBJECT#ID, or an OBJECT for all of its rows"}
		} else if c.Refs {
			fmt.Fprintln(g.out, e.Ref)
		} else {
			fmt.Fprintln(g.out, e.Name)
		}
	}
	if !c.JSON {
		g.dated(c.Source, &l)
	}
	if l.Warning != "" {
		fmt.Fprintf(g.err, "%s: note: %s\n", c.Source, l.Warning)
	}
	for _, f := range l.Failed {
		fmt.Fprintf(g.err, "%s: printed by a command that failed %s\n", c.Source, f)
	}
	if l.Since != "" {
		fmt.Fprintf(g.err, "%s: note: %s\n", c.Source, l.Since)
	}
	if l.Passed > 0 {
		fmt.Fprintf(g.err, "%s: files whose newest version is doubtful (marked, or from a command that failed), so you get the one before it: %d\n", c.Source, l.Passed)
	}
	if l.Left > 0 {
		fmt.Fprintf(g.err, "%s: %d kept lines are not JSON and were left out\n", c.Source, l.Left)
	}
	if c.To != "" {
		fmt.Fprintf(g.out, "%s: %d files in %s", c.Source, l.Objects, c.To)
		if l.Items > 0 {
			fmt.Fprintf(g.out, ", %d rows", l.Items)
		}
		fmt.Fprintln(g.out)
	}
	if c.Since > 0 {
		fmt.Fprintf(g.err, "%s: after arrival %d, up to arrival %d\n", c.Source, c.Since, l.Newest)
	}
	return nil
}

// dated says that nobody looked at a date: it is that of the file, which a copy may have changed.
func (g *cli) dated(source string, l *store.Latest) {
	for _, x := range []struct {
		n     int
		maybe string
	}{{l.Dated, ""}, {l.Perhaps, "perhaps "}} {
		switch {
		case x.n == 1:
			fmt.Fprintf(g.err, "%s: note: %s is %sonly the time of the file itself; nobody said when it was read\n", source, l.Day.Format(store.Printed), x.maybe)
		case x.n > 1:
			fmt.Fprintf(g.err, "%s: note: the date of %d of them is %sonly the time of the file itself; nobody said when they were read\n", source, x.n, x.maybe)
		}
	}
}

// tooMuch names the switch that a reference does not take, and writes the line that does what was meant.
func tooMuch(ref, name, to string, refs bool) error {
	line := "keep latest " + store.ShellWord(ref)
	if refs {
		return store.ErrUsage{Text: "--refs is too much with a reference, which is the line to cite by already; its bytes go to standard output: " + line}
	}
	file := filepath.Join(to, path.Base(name))
	if _, err := os.Lstat(file); err == nil { // it is not to be written over
		line += " > FILE (" + file + " is there already)"
	} else {
		line = "mkdir -p " + store.ShellWord(to) + " && " + line + " > " + store.ShellWord(file)
	}
	return store.ErrUsage{Text: "--to is too much with a reference; its bytes go to standard output: " + line}
}

func noScreen(size int64) error {
	return store.ErrUsage{Text: fmt.Sprintf("%s: %d bytes. Write it to a file: the same line with > FILE at its end (not 2>&1), or keep latest SOURCE NAME --to EMPTY-FOLDER", errBinary, size)}
}

func (c *latestCmd) gone(g *cli) error {
	if c.To != "" || c.Since > 0 {
		return store.ErrUsage{Text: "--gone gives names, not content; leave out --to and --since"}
	}
	found, err := g.home.Gone(c.Source, c.Object)
	for _, x := range found {
		if c.JSON {
			err = errors.Join(err, g.json(x))
		} else {
			fmt.Fprintf(g.out, "%s\t%s\t%s\n", x.State, x.Since.Format(store.Printed), x.Name)
		}
	}
	return err
}

type lsCmd struct {
	Sources  []string `arg:"" optional:"" name:"source" help:"Default: every declared source."`
	JSON     bool     `name:"json" help:"One JSON object per source and line, the same as check --json, and no array: jq -s makes one. docs/format.md lists its fields."`
	Arrivals bool     `help:"Instead: one line for each arrival of the one SOURCE, oldest first: when, by whom, how much came, and what is marked or void."`
}

func (c *lsCmd) Run(g *cli) error {
	c.Sources = asOne(c.Sources)
	if c.Arrivals {
		return c.arrivals(g)
	}
	defer g.leftover()
	rs, err := g.home.Overview(c.Sources)
	if err != nil {
		return err
	}
	if len(c.Sources) > 0 && slices.ContainsFunc(rs, func(r *store.Report) bool { return r.Blind }) {
		g.code = exitUnreached // it was asked for by name
	}
	if c.JSON {
		return g.reports(rs)
	}
	if len(rs) == 0 {
		fmt.Fprintln(g.out, "no sources yet; see keep declare --help")
		return nil
	}
	t := table{{"SOURCE", "KIND", "WHO", "LAST LOOK", "NEWEST", "ITEMS", "ARRIVALS", "MB", "PROBLEMS", "CHECKED"}}
	for _, r := range rs {
		kind, who, look, newest, checked := "?", "?", "-", "-", "-"
		if s := r.Source; s != nil {
			kind, who, checked = s.Kind, s.Who, r.Checked.In(s.Loc).Format("2006-01-02 15:04")
			if !r.LastLook.IsZero() {
				look = r.LastLook.In(s.Loc).Format("2006-01-02 15:04")
			} else if !r.InPart.IsZero() {
				look = "part " + r.InPart.In(s.Loc).Format("2006-01-02 15:04")
			}
			if !r.Newest.IsZero() {
				newest = lastMoment(r).Format("2006-01-02 15:04")
			}
		}
		t = append(t, []string{r.Name, kind, who, look, newest, strconv.Itoa(r.Items), strconv.Itoa(r.Arrivals), fmt.Sprintf("%.1f", float64(r.Bytes)/1e6), strconv.Itoa(len(r.Problems)), checked})
	}
	if err := t.print(g.out); err != nil {
		return err
	}
	for _, r := range rs {
		if len(c.Sources) == 0 || !r.Blind {
			continue
		}
		for _, p := range r.Problems { // the table only counts them
			fmt.Fprintln(g.err, problemLine(r, p))
		}
		for _, h := range hintLines(r) {
			fmt.Fprintln(g.err, h)
		}
	}
	return nil
}

// asOne puts a citation together again that came without quotes, as two words.
func asOne(names []string) (out []string) {
	for _, n := range names {
		if i := len(out) - 1; i >= 0 && strings.HasPrefix(n, "sha256:") {
			out[i] += " " + n
			continue
		}
		out = append(out, n)
	}
	return out
}

type checkCmd struct {
	Sources []string `arg:"" optional:"" name:"source" help:"Default: every declared source."`
	RefsIn  []string `type:"path" placeholder:"FILE" help:"Instead: open every reference in this text and say which ones do not hold. Also a folder (every text in it that cites something), or - for standard input. More texts can follow: --refs-in reports/*.md. Exits 0 when all hold, 1 when one does not or there is none, 4 when one cannot be looked up now; a script goes by that, or by --json, for each line begins with the name of the text."`
	Citing  *string  `placeholder:"REFERENCE" help:"With --refs-in FOLDER: only list where this original is cited, file, line and text, to correct every place. 'keep:SOURCE/NAME sha256:HASH' for those bytes, 'keep:SOURCE/NAME' for every version, and for all rows of an object. Exits 1 when it is not found. What repeats it without citing it is not seen."`
	Full    bool     `help:"Read every byte. Otherwise a file of 64 MB or more that was read within 30 days passes by its size and time. A TB on a USB disk takes about 20 minutes. Do this on a copy."`
	JSON    bool     `name:"json" help:"One JSON object per source and line, also for a source without a problem; with --refs-in, one per text. No array: jq -s makes one. docs/format.md lists the fields and the code of each kind of problem."`
}

func (c *checkCmd) Run(g *cli) error {
	if c.Citing != nil {
		return c.citing(g)
	}
	if len(c.RefsIn) > 0 {
		return c.refs(g)
	}
	c.Sources = asOne(c.Sources)
	defer g.leftover()
	rs, err := g.home.CheckAll(c.Sources, c.Full)
	if err != nil {
		return err
	}
	if len(rs) == 0 {
		return store.ErrUnreached{Err: errors.New("no source is declared, so there is nothing to vouch for")}
	}
	g.code = verdict(rs)
	if c.JSON {
		return g.reports(rs)
	}
	if len(c.Sources) == 0 {
		defer g.notHere(rs)
	}
	for _, r := range rs {
		for _, p := range r.Problems {
			fmt.Fprintln(g.out, problemLine(r, p))
		}
		if len(r.Problems) == 0 {
			if text := notRead(r); text != "" { // which is neither good nor lost
				fmt.Fprintf(g.out, "%s: %s; the rest is ok%s\n", r.Name, text, reach(r))
			} else {
				fmt.Fprintf(g.out, "%s: ok%s\n", r.Name, reach(r))
			}
		}
		for _, n := range append(noteLines(r, len(r.Problems) > 0), hintLines(r)...) {
			fmt.Fprintln(g.err, n)
		}
	}
	return nil
}

// notHere says to whoever stands in a project that is fine that the problems are of other sources: check looks at all of them.
func (g *cli) notHere(rs []*store.Report) {
	here := g.home.HereIs()
	fine := false
	for _, r := range rs {
		if r.Name == here {
			if len(r.Problems) > 0 {
				return
			}
			fine = true
		}
	}
	if fine && g.code != exitOK {
		fmt.Fprintf(g.err, "note: %s, the project here, has no problem; those above are of other sources. This one alone: keep check %s\n", here, here)
	}
}

// json writes one object on one line.
func (g *cli) json(v any) error {
	g.answered = true
	e := json.NewEncoder(g.out)
	e.SetEscapeHTML(false)
	return e.Encode(v)
}

func notRead(r *store.Report) string {
	out := []string{}
	if r.NotRead > 0 {
		out = append(out, fmt.Sprintf("not read: %d files (%s)", r.NotRead, strings.Join(r.Why, "; ")))
	}
	if r.Cloud > 0 {
		out = append(out, fmt.Sprintf("%d arrivals are only in the cloud, and this program cannot read them", r.Cloud))
		if r.Unseen > 0 {
			out = append(out, fmt.Sprintf("files of these that nothing here could be compared with: %d", r.Unseen))
		}
	}
	if r.Coming > 0 {
		out = append(out, fmt.Sprintf("not here whole yet: %d arrivals of another computer", r.Coming))
	}
	return strings.Join(out, "; ")
}

// reach says what an ok covers, so that nobody reads more into it.
func reach(r *store.Report) string { return covered(r) }

func covered(r *store.Report) string {
	if !r.InPart.IsZero() {
		return "; only parts were handed over so far, so nothing says that this is all of it" + unread(r)
	}
	s := ""
	if !r.Newest.IsZero() {
		s = "; every day is covered"
		if r.Source.Kind == store.Rows {
			s = "; the source as a whole was never silent for more than " + r.Source.Quiet
			if r.Source.Quiet == "none" {
				s = "; silences are not looked at"
			}
		}
		since := r.Oldest
		if from, err := store.ParseMoment(r.Source.From, r.Source.Loc); err == nil && from.After(since) {
			since = from // what is older is kept, but nobody looked for holes there
		}
		s += fmt.Sprintf(", %s to %s", since.In(r.Source.Loc).Format(time.DateOnly), lastMoment(r).Format(time.DateOnly))
		if r.Known > 0 {
			s += fmt.Sprintf(", but for %d known holes", r.Known)
		}
	}
	s += unread(r)
	if !r.Next.IsZero() {
		s += "; next look by " + r.Next.In(r.Source.Loc).Format("2006-01-02 15:04")
	}
	return s
}

// unread says how many large files were taken on trust, and since when.
func unread(r *store.Report) string {
	if r.Unread == 0 {
		return ""
	}
	if r.Since == "" {
		return fmt.Sprintf("; large files not read this time: %d, some of them never yet; --full reads all", r.Unread)
	}
	return fmt.Sprintf("; large files not read this time: %d, all read on %s or later", r.Unread, r.Since)
}

// lastMoment is the newest item, or the last second of the newest period.
func lastMoment(r *store.Report) time.Time {
	t := r.Newest.In(r.Source.Loc)
	if r.Source.Kind == store.Files {
		t = t.Add(-time.Second)
	}
	return t
}

// Execute runs one command line and gives the exit code.
func Execute(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		args = []string{"--help"}
	}
	g := &cli{out: stdout, err: stderr, args: args}
	exited, code := false, 0
	p, err := kong.New(g, kong.Name("keep"),
		kong.Description("One door for data that comes in: stores it as it came, recognises what it has, says what is missing.\n\nA project can carry its originals: its folder .keep is a source that goes where the project goes. keep declare NAME --here makes it, keep add PROJECT:TASK FILE (or keep put --under PROJECT:TASK FILE) stores into it from any folder, keep latest PROJECT TASK/ lists what is there. was: in its config.yaml is the name that a folder of it had before; citations by that name still open.\n\nIt does not fetch, read, change or delete anything. Exit codes: 0 fine, 1 refused, a problem found or a difference (diff), 2 not understood, 3 stored but marked, 4 could not be done or looked up at all (no such source or object; the list, a declaration, a folder or a disk that cannot be read).\n\nSet both KEEP_ROOT (the folder for what is kept) and KEEP_SOURCES (the file that lists the sources) to try it without touching the real ones."),
		kong.Writers(stdout, stderr), kong.Vars{"version": version}, kong.Exit(func(c int) { exited, code = true, c }))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitProblem
	}
	if args[0] == "run" {
		text := "run is now add: keep add PROJECT:TASK -- COMMAND ARGS..., where the first word is always the folder (. for none) and --source NAME names a source that is not a project"
		fmt.Fprintf(stderr, "keep: %s. Nothing was run\n", text)
		g.cannot(args, text, nil)
		return exitUsage
	}
	given := args
	if i := slices.Index(args, "--"); i >= 0 && args[0] == "add" { // all behind it is the command, byte for byte
		given, g.command, g.dashed = args[:i], args[i+1:], true
	}
	if args[0] == "latest" {
		given = noBullet(args)
	}
	ctx, err := p.Parse(given)
	if exited {
		return code
	}
	if err != nil {
		say := err.Error()
		if args[0] == "add" && !g.dashed && len(args) > 2 && !strings.HasPrefix(args[1], "-") { // most likely the switches of a command
			say += "; a command comes after --: " + call((&addCmd{}).at(args[1]), append([]string{"--"}, args[2:]...)...)
		}
		fmt.Fprintf(stderr, "keep: %s\n", say)
		g.cannot(args, say, err)
		if slices.Contains([]string{"search", "find", "grep", "rg", "query"}, args[0]) {
			fmt.Fprintln(stderr, "keep does not look inside what it holds. To search a source: keep latest SOURCE --to EMPTY-FOLDER, then: rg WORD EMPTY-FOLDER. keep latest SOURCE lists the names.")
		}
		if strings.HasPrefix(err.Error(), "unexpected argument") && ctx != nil {
			fmt.Fprintln(stderr, "Commands: declare, put, add, latest, ls, check, diff. keep COMMAND --help says more.")
		}
		return exitUsage
	}
	if say := twice(ctx); say != "" {
		fmt.Fprintf(stderr, "keep: %s\n", say)
		g.cannot(args, say, nil)
		return exitUsage
	}
	defer func() {
		if g.last != nil {
			g.last()
		}
	}()
	if g.home, err = store.NewHome(); err == nil {
		g.home.Program = "keep " + version
		g.home.Moved = g.aside
		g.home.Anew = func(name, note string) { fmt.Fprintf(stderr, "%s: note: %s\n", name, note) }
		if now := os.Getenv("KEEP_NOW"); now != "" {
			fmt.Fprintf(stderr, "keep: KEEP_NOW is set, pretending it is %s\n", now)
		}
		err = ctx.Run(g)
	}
	if err != nil {
		text := err.Error()
		var none store.ErrUndeclared
		if c := ctx.Command(); errors.As(err, &none) && !strings.HasPrefix(c, "put") && !strings.HasPrefix(c, "add") {
			text = strings.Replace(text, none.Error(), none.Short(), 1) // how to declare one is no help to a reader
			path := none.Name
			if g.asked != "" {
				path = g.asked
			}
			went := g.home.Finder().Went(none.Name, strings.Replace(strings.Fields(c)[0], "diff", "latest", 1)) // diff needs a name
			if g.asked == "" && len(went) > 0 {                                                                 // a folder of that name somewhere else is not what was meant
				text += ". " + strings.Join(went, ". ")
			} else if source, name := g.home.Finder().Where(path); source != "" && !strings.HasPrefix(c, "ls") && !strings.HasPrefix(c, "list") {
				if strings.HasPrefix(c, "check") {
					text += ". That is written: keep:" + source + "/" + name
				} else {
					text += ". That is written: keep " + strings.Fields(c)[0] + " " + source + " " + store.ShellWord(name)
				}
			} else if project, name := g.home.Finder().MovedTo(path); project != "" && !strings.HasPrefix(c, "check") {
				if text += ". That has moved: keep " + strings.Fields(c)[0] + " " + project; name != "" {
					text += " " + store.ShellWord(name)
				}
			} else if len(went) > 0 {
				text += ". " + strings.Join(went, ". ")
			}
			if text2 := g.home.Finder().NotASource(none.Name); text2 != "" && len(went) == 0 && (strings.HasPrefix(c, "ls") || strings.HasPrefix(c, "list")) {
				text += ".\n" + text2
			}
			for _, l := range g.home.OffList(none.Name) {
				text += ".\n" + l // each ends with a command
			}
		}
		fmt.Fprintf(stderr, "keep: %s\n", text)
		g.cannot(args, text, err)
		var usage store.ErrUsage
		if errors.As(err, &usage) {
			return exitUsage
		}
		if errors.As(err, new(store.ErrUnreached)) {
			return exitUnreached
		}
		return exitProblem
	}
	return g.code
}

// twice names a flag that holds one value and was given more than one: only the last would count, and nobody would know.
func twice(ctx *kong.Context) string {
	seen := map[*kong.Flag]bool{}
	for _, p := range ctx.Path {
		if p.Flag == nil || p.Resolved || p.Flag.IsCumulative() || p.Flag.IsBool() {
			continue
		}
		if seen[p.Flag] {
			say := "--" + p.Flag.Name + " was given twice and holds one value"
			if p.Flag.Name == "covers" {
				say += "; one period from the first day to the last: --covers FROM..TO. Periods with a gap between them need a put each"
			}
			return say + ". Nothing was done"
		}
		seen[p.Flag] = true
	}
	return ""
}

// unasked says in one line with which sources nobody could compare what went into a project, though it may be theirs and have to stay here.
func (g *cli) unasked(r *store.Record, dry bool) {
	if text := g.home.Unsure; text != "" {
		stored := "stored here"
		if dry {
			stored = "it would be stored here"
		}
		fmt.Fprintf(g.err, "%s: %s, but %s: keep check\n", r.Source, stored, text)
		g.code = exitMarked
	}
	if len(r.Unasked) == 0 {
		return
	}
	names, stored, look := []string{}, "stored", "keep check"
	for _, x := range r.Unasked {
		names = append(names, x.Source)
	}
	if dry {
		stored = "it would be stored"
	}
	if len(names) == 1 {
		look += " " + names[0]
	}
	fmt.Fprintf(g.err, "%s: %s, but not compared with %s, which cannot be read whole and may hold what must stay here: %s\n", r.Source, stored, strings.Join(names, ", "), look)
	g.code = exitMarked
}

// doubts gives a program the reasons that unasked prints.
func (g *cli) doubts(out map[string]any, r *store.Record) {
	if len(r.Unasked) > 0 {
		out["not_compared_with"] = r.Unasked
	}
	if g.home.Unsure != "" {
		out["may_have_moved"] = g.home.Unsure
	}
}

// aside says where a put has moved what a killed one left in the folder for large files, as soon as it is moved and before anything
// is copied: said only at the end, a put that was killed while it copied had moved it without a word, and no later one named the
// folder, because nothing was left for it to move.
func (g *cli) aside(r *store.Record) {
	fmt.Fprintf(g.err, "%s: note: a put that was killed had left large files under arrival %d. They are in %s now, and no arrival of this project speaks of them: keep them or delete them. %s\n", r.Source, r.Arrival, r.Aside, r.Others())
}

func (g *cli) unsaid(r *store.Record) {
	for _, note := range []string{r.NoGit, r.OffList} {
		if note != "" {
			fmt.Fprintf(g.err, "%s: note: %s\n", r.Source, note)
		}
	}
	how := map[string]string{"from": "where it is from (--note from=ADDRESS)", "by": "who stored it (--by NAME, or KEEP_BY)"}
	said := []string{}
	for _, w := range r.Unsaid {
		if w != "from" || len(r.NoFrom) == 0 { // that has its own note
			said = append(said, how[w])
		}
	}
	if len(said) > 0 {
		fmt.Fprintf(g.err, "%s: note: not said: %s\n", r.Source, strings.Join(said, ", and "))
	}
}
