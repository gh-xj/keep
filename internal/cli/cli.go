// Package cli is the command line of keep: seven verbs over internal/store.
package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/alecthomas/kong"

	"github.com/gh-xj/keep/internal/store"
)

var version = "0.5.7"

const (
	exitOK = iota
	exitProblem
	exitUsage
	exitMarked    // stored whole, but something about it looks wrong
	exitUnreached // it could not be done or looked up, whatever was handed over
)

type cli struct {
	Declare declareCmd `cmd:"" help:"Say once what a source is: who fetches it, how often, how long it may be silent."`
	Put     putCmd     `cmd:"" help:"Store what came in, whole or not at all. Also to say that you looked and there was nothing."`
	Run     runCmd     `cmd:"" help:"Run a command and store what it printed, with the command line and how it ended. A command that failed is stored too: exit 3."`
	Latest  latestCmd  `cmd:"" help:"Give back what is kept: every row or file once, in its newest version, rows in order of time. With only a SOURCE, list what there is."`
	Ls      lsCmd      `cmd:"" aliases:"list" help:"List the sources: last look, newest item, size, number of problems, and when that was checked. Quick; what changed since is checked now."`
	Check   checkCmd   `cmd:"" help:"Look for holes, silence, and lost or changed files. Exits 1 when there is one, 4 when a source could not be looked at; one line each."`
	Diff    diffCmd    `cmd:"" help:"Say what differs between two references, or between the newest version of a name and the one before it. Exits 0 when the same, 1 when different, 4 when it could not be compared."`

	Version kong.VersionFlag `help:"Print the version."`

	out, err io.Writer
	home     *store.Home
	code     int
	args     []string // as they were given
	answered bool     // some JSON went out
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
	Name  string   `arg:"" help:"Short name, a-z 0-9 and -."`
	What  string   `required:"" help:"What it is, in a few words."`
	Who   string   `required:"" help:"Who fetches it and gets asked when it breaks."`
	Kind  string   `required:"" enum:"files,rows" help:"files: an export, a statement or a folder that comes again from time to time. rows: something that keeps growing (chats), one JSON object per line."`
	Every string   `required:"" help:"Somebody looks at least this often: 1d, 31d; or none."`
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
	s := &store.Source{Name: c.Name, What: c.What, Who: c.Who, Kind: c.Kind, Every: c.Every, Due: c.Due, Quiet: c.Quiet, ID: c.ID, Time: c.Time, From: c.From, Zone: c.Zone, Folder: c.At}
	if err := g.home.Declare(s); err != nil {
		return err // also store.ErrBack: nothing given now was used
	}
	if c.JSON {
		return g.json(map[string]any{"source": s.Name, "folder": s.Folder, "zone": s.Zone, "kind": s.Kind})
	}
	if text := s.Never(); text != "" {
		fmt.Fprintf(g.err, "%s: note: %s\n", c.Name, text)
	}
	fmt.Fprintf(g.out, "%s: declared in %s/source.yaml; days and months are counted in %s\n", c.Name, s.Folder, s.Zone)
	return nil
}

type putCmd struct {
	Source  string   `arg:"" help:"Can be left out where places.yaml names it, for files that are there."`
	Paths   []string `arg:"" optional:"" name:"path" help:"Files or folders. For rows: one OBJECT.jsonl per chat or account, or a folder of them."`
	Covers  string   `help:"files: the period this covers, such as 2026-03 or 2026-03-05..2026-03-31, or none. Missing months are found by it. Not needed for a source declared with --every none."`
	Taken   *string  `help:"When this was read at the source, if not now. For old exports. Without an offset it is a time in the zone of the source."`
	Failed  []string `sep:"none" placeholder:"PART" help:"A part (a chat, a file) that could not be read this time; repeat for each. Needs no PATH if nothing else was read. It rings until the next put without it, which says that everything was read, also what this one missed."`
	Partial bool     `help:"You did not look at everything, so this does not count as a look at the whole source."`
	Nothing bool     `help:"You looked and there was nothing to hand over. With --covers PERIOD it stands for that period, in a source of files that declares quiet."`
	Saw     string   `type:"path" placeholder:"LIST" help:"A file, or - for standard input, with the name of everything that is at the source now, one a line; also what is neither new nor due. Files: the path as latest lists it. Rows: OBJECT#ID. latest --gone then tells what is gone."`
	Of      []string `sep:"none" placeholder:"PART" help:"The list has this part, and all of it: an object, a folder, or raw__* for the names that begin with raw__; repeat for each. Each is then compared by itself. Add --partial when these are not all parts of the source."`
	Pointer *string  `placeholder:"WHY" help:"files: do not keep the bytes, only write down where they are and their hash; for what is too large or will not last. Say why. The file can then be lost: when in doubt leave this out."`
	Until   string   `placeholder:"DAY" help:"With --pointer: after this day it is no problem when the file is gone."`
	Name    string   `help:"What the one file is to be called, or the content of standard input, when PATH is - (default for that: a name made from its address, or from the time). Rows: OBJECT.jsonl."`
	Under   string   `placeholder:"FOLDER" help:"files: put them into this folder of the source, such as one for each piece of research. Where places.yaml has a line for the current folder: TASK goes below the folder named there, and what has a / in it is taken as it stands."`
	Note    []string `sep:"none" placeholder:"KEY=VALUE" help:"Something worth knowing about this arrival that nobody can find out later, such as from=https://example.org/page; repeat for more. What may be a login is taken out of an address."`
	List    string   `type:"path" placeholder:"LIST" help:"files: more files, each with its own address. A file, or - for standard input; on each line a PATH, a tab and the address, or KEY=VALUE, with a tab before each."`
	By      string   `env:"KEEP_BY" help:"Who hands this over (default: $KEEP_BY)."`
	Refs    bool     `help:"Print only the lines by which to cite each file or row; without it they follow the answer, for up to three files. Paste the line into the report; keep latest opens it, keep check --refs-in verifies it."`
	JSON    bool     `help:"Answer with one JSON object."`

	DryRun    bool     `help:"Store nothing, only say what this would do, with the exit code it would have; with --refs also what each file would be called."`
	NotALogin []string `name:"not-a-login" sep:"none" placeholder:"FIELD=WHY" help:"Only in a source with logins: sure or strict, and for a value that is no login: after a refusal let this field through, in these files, and say why; repeat for more. Kept on record and shown at every check, in place of a warning. A cookie file is never let through."`
}

// onlineOnly explains what macOS says when a program reads a file of iCloud or Dropbox that is not on this machine.
func onlineOnly(err error) error {
	if errors.Is(err, syscall.EDEADLK) {
		return fmt.Errorf("%w That file is only in the cloud: open it, or make it available offline, then put it again", err)
	}
	return err
}

func (c *putCmd) Run(g *cli) error {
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
	here, err := g.home.WhereAmI()
	if err != nil {
		return err
	}
	if _, err := os.Stat(c.Source); here.Source != "" && (err == nil && (len(c.Paths) == 0 || g.home.Alike(c.Source) == "") || c.Source == "-") && !g.home.Finder().Known(c.Source) { // put FILE, where places.yaml names the source
		c.Source, c.Paths = here.Source, append([]string{c.Source}, c.Paths...)
	}
	how := ""
	if len(c.Paths) > 0 || c.List != "" || c.Under != "" {
		if c.Under, how, err = here.Folder(g.home, c.Source, c.Under); err != nil {
			return err
		}
	}
	r, err := g.home.Put(c.Source, store.PutOptions{Paths: c.Paths, Covers: c.Covers, Taken: c.Taken, Failed: c.Failed, Partial: c.Partial, Nothing: c.Nothing,
		Under: c.Under, Notes: c.Note, List: list, By: c.By, Saw: saw, Of: c.Of, Name: c.Name, In: os.Stdin, Pointer: c.Pointer, Until: c.Until, NotALogin: c.NotALogin, DryRun: c.DryRun})
	if r == nil {
		return onlineOnly(err)
	}
	g.folder(r, c.Under, how)
	it, arrival := fmt.Sprintf("arrival %d", r.Arrival), any(r.Arrival)
	if c.DryRun { // nothing that could be cited: it is not there. The names are for whoever asks for lines
		if c.Refs && !c.JSON {
			names := []string{}
			for _, m := range r.Set {
				names = append(names, m.Path)
			}
			if r.Pointers != nil {
				for _, p := range r.Pointers.Files {
					names = append(names, p.Path)
				}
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
	if n := len(r.NoFrom); n > 0 {
		more := ""
		if n > 1 {
			more = fmt.Sprintf(" and %d more", n-1)
		}
		fmt.Fprintf(g.err, "%s: note: the version before it has a note from, and this one has none: %s%s. If it came from the same address, say so next time: --note from=ADDRESS\n", r.Source, r.NoFrom[0], more)
	}
	for _, d := range r.Doubts {
		if c.DryRun {
			fmt.Fprintf(g.err, "%s: this would be marked: %s: %d\n", r.Source, d.What, d.Count)
		} else {
			fmt.Fprintf(g.err, "%s: %s is stored but marked: %s: %d. keep check stays red until source.yaml explains or voids it\n", r.Source, it, d.What, d.Count)
		}
		g.code = exitMarked
	}
	if r.Unread != "" {
		fmt.Fprintf(g.err, "%s: the first row like that: %s\n", r.Source, r.Unread)
	}
	through := []string{}
	for _, x := range r.NotALogin {
		through = append(through, x.Field)
		fmt.Fprintf(g.err, "%s: %s: let through as no login: %s\n", r.Source, it, x.Field)
	}
	g.mayHold(r, c.DryRun)
	if n := len(r.Unshown); n > 0 && !c.DryRun {
		x, more := r.Unshown[0], ""
		if n > 1 {
			more = fmt.Sprintf(" and %d more", n-1)
		}
		fmt.Fprintf(g.err, "%s: these bytes were kept before, and latest goes on showing the notes of arrival %d, not yours: %s%s. If those are wrong: void that arrival in source.yaml, and put all of its files again\n", r.Source, x.Arrival, x.Path, more)
	}
	if len(r.Unwaived) > 0 {
		fmt.Fprintf(g.err, "%s: %s: --not-a-login was not needed, nothing was let through for: %s\n", r.Source, it, strings.Join(r.Unwaived, ", "))
	}
	lines := r.Refs
	if !c.Refs {
		if r.Refs = nil; len(lines) > few || r.Declared.Kind == store.Rows {
			lines = nil
		}
	} else if r.Renamed > 0 {
		fmt.Fprintf(g.err, "%s: the bytes were kept before under another name, %s; the new name is on record too%s\n", r.Source, r.Before, others(r.Renamed-1))
	}
	if c.JSON {
		out := map[string]any{"source": r.Source, "arrival": arrival, "dry_run": c.DryRun, "handed": r.Handed, "kept": r.Kept, "new_versions": r.Versions, "marked": len(r.Doubts) > 0, "refs": r.Refs, "only_pointers": r.Pointers != nil, "not_a_login": through, "may_hold_login": append([]string{}, r.MayHold...)}
		if r.Covers != "" {
			out["covers"], out["counts_up_to"] = r.Covers, r.Filled // null: check does not count it
		}
		return errors.Join(err, g.json(out))
	}
	status := g.out
	if c.Refs { // L=$(keep put ... --refs) is to hold the lines and nothing else
		status = g.err
	}
	if r.Pointers != nil {
		fmt.Fprintf(status, "%s: %s: only pointers, the bytes are not kept: %d files\n", r.Source, it, len(r.Pointers.Files))
		for _, l := range r.Refs {
			fmt.Fprintln(g.out, l)
		}
		return err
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
	case r.Nothing && r.TooLong:
		fmt.Fprintf(status, "; for longer than quiet %s there was only \"nothing\", so keep check rings: look at the source yourself, a collector that no longer gets in says it too", r.Declared.Quiet)
	case r.Nothing:
		fmt.Fprintf(status, "; on record: nothing new for %s. After more than %s of that in a row it rings (quiet %s)", r.Covers, r.Declared.Quiet, r.Declared.Quiet)
	case r.Filled == nil && c.Nothing && r.Declared.Quiet == "":
		fmt.Fprintf(status, "; \"nothing\" does not show that %s is there, so check will miss it. If days without anything are normal here, say for how long: a line quiet: 3d in source.yaml, and under changed: {what: quiet, from: none, to: 3d, on: FIRST-SUCH-DAY, why: ...}; then say this again. Or the next file holds both: --covers FROM..TO", r.Covers)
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
	return err
}

// folder says which folder was worked out, so that a wrong one is seen at once.
func (g *cli) folder(r *store.Record, under, how string) {
	if how != "" {
		fmt.Fprintf(g.err, "%s: folder %s (%s)\n", r.Source, under, how)
	}
}

const few = 3 // so many files are cited at once, also when nobody asked for the lines

func others(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf("; the same for %d more", n)
}

// mayHold warns of fields that are named like a login and were stored. The value is not said.
func (g *cli) mayHold(r *store.Record, dry bool) {
	if len(r.MayHold) == 0 {
		return
	}
	files, more := r.MayIn, ""
	if n := len(files) - 3; n > 0 {
		files, more = files[:3], fmt.Sprintf(" and %d more", n)
	}
	it := fmt.Sprintf("WARNING: stored as arrival %d, and it may hold a login", r.Arrival)
	if dry {
		it = "WARNING: this would be stored, and it may hold a login"
	}
	fmt.Fprintf(g.err, "%s: %s: the field %s in %s%s is named or formed like one. Look at the value without printing it. If it is one, change that login where it is used, for keep deletes nothing; SECURITY.md says how to take it out by hand. If it is none, there is nothing to do\n", r.Source, it, strings.Join(r.MayHold, ", "), strings.Join(files, ", "), more)
}

func readList(p string) ([]byte, error) {
	if p == "-" {
		return io.ReadAll(os.Stdin)
	}
	return os.ReadFile(p)
}

type latestCmd struct {
	Source string `arg:"" help:"A source; or a reference, such as 'keep:bank/a.pdf sha256:0123456789abcdef', to get exactly those bytes."`
	Object string `arg:"" optional:"" help:"One chat, account or file, written to standard output. OBJECT#ID: one row, in its newest version; several id fields are joined with commas. With a / at its end: everything in that folder. Put -- before a name that begins with a dash."`
	To     string `type:"path" help:"Write everything, or what OBJECT names (a file, a folder), into this empty folder."`
	Since  int    `placeholder:"ARRIVAL" help:"Only what came in, or in a newer version, after this arrival. The answer says which arrival to give next time."`
	Refs   bool   `help:"Not the content, but the line by which to cite it, for each file or row asked for."`
	JSON   bool   `help:"The list, or the one file, row or reference asked for, as one JSON object per line: name, reference, arrival, who, notes, where it came from."`
	Gone   bool   `help:"Not the content, but what put --saw found out, a line each: gone, back, or owed (it is there, and its bytes were never handed over), since when, and the name. OBJECT is a part, as in put --of."`
}

func (c *latestCmd) Run(g *cli) error {
	if strings.HasPrefix(c.Source, "keep:") {
		ref, ok := store.ParseRef(strings.TrimSpace(c.Source + " " + c.Object))
		given := strings.TrimSpace(c.Source + " " + c.Object)
		if source, name := g.home.Finder().Where(strings.TrimPrefix(given, "keep:")); source != "" { // also with the source left out
			given = "keep:" + source + "/" + name
		} else if source, _, _ := strings.Cut(strings.TrimPrefix(given, "keep:"), "/"); store.WithoutHash(given) != "" {
			if _, err := g.home.Open(source); err != nil {
				return err
			}
		}
		if text := store.WithoutHash(given); text != "" {
			return store.ErrUsage{Text: text}
		}
		if !ok || c.To != "" || c.Since > 0 || c.Gone || c.Refs {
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
			if err == nil && f.Pointed(ref) {
				fmt.Fprintln(g.err, "only a pointer: these bytes are not kept, they were read from where they are")
			}
			e, named, _ := f.Look(ref)
			if err == nil && !named {
				fmt.Fprintln(g.err, "note: it is kept under that name only in an arrival that source.yaml calls void")
			}
			if err == nil && e != nil && e.Failure() != "" {
				fmt.Fprintf(g.err, "printed by a command that failed: %s\n", e.Failure())
			}
			return err
		}
		if err := say(f.Open(ref, io.Discard)); err != nil {
			return err
		}
		e, _, _ := f.Look(ref)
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
	l, err := g.home.Latest(c.Source, store.LatestOptions{Object: c.Object, To: c.To, Since: c.Since, Cite: c.JSON || c.Refs}, g.guarded())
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
	if l.Pointed > 0 {
		left := ""
		if c.To != "" {
			left, g.code = ", so they were left out", exitProblem
		}
		fmt.Fprintf(g.err, "%s: files that are not kept, only pointed at%s: %d\n", c.Source, left, l.Pointed)
	}
	for i, p := range l.Aside {
		if i == 20 {
			fmt.Fprintf(g.err, "%s: and %d more; keep latest %s --json has them all, as only_pointer_to\n", c.Source, len(l.Aside)-i, c.Source)
			break
		}
		fmt.Fprintf(g.err, "%s: %s\n", c.Source, p)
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
	JSON     bool     `name:"json" help:"One JSON object per source and line, the same as check --json. docs/format.md lists its fields."`
	Arrivals bool     `help:"Instead: one line for each arrival of the one SOURCE, oldest first: when, by whom, how much came, and what is marked or void."`
}

func (c *lsCmd) Run(g *cli) error {
	if c.Arrivals {
		return c.arrivals(g)
	}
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
	return t.print(g.out)
}

type checkCmd struct {
	Sources []string `arg:"" optional:"" name:"source" help:"Default: every declared source."`
	RefsIn  []string `type:"path" placeholder:"FILE" help:"Instead: open every reference in this text and say which ones do not hold. Also a folder (every text in it that cites something), or - for standard input. More texts can follow: --refs-in reports/*.md"`
	Citing  *string  `placeholder:"REFERENCE" help:"With --refs-in FOLDER: only list where this original is cited, file, line and text, to correct every place. 'keep:SOURCE/NAME sha256:HASH' for those bytes, 'keep:SOURCE/NAME' for every version, and for all rows of an object. Exits 1 when it is not found. What repeats it without citing it is not seen."`
	Full    bool     `help:"Read every byte. Otherwise a file of 64 MB or more that was read within 30 days passes by its size and time. A TB on a USB disk takes about 20 minutes. Do this on a copy."`
	JSON    bool     `name:"json" help:"One JSON object per source and line, also for a source without a problem; with --refs-in, one per text. docs/format.md lists the fields and the code of each kind of problem."`
}

func (c *checkCmd) Run(g *cli) error {
	if c.Citing != nil {
		return c.citing(g)
	}
	if len(c.RefsIn) > 0 {
		return c.refs(g)
	}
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
	for _, r := range rs {
		for _, p := range r.Problems {
			fmt.Fprintln(g.out, problemLine(r, p))
		}
		if len(r.Problems) == 0 {
			fmt.Fprintf(g.out, "%s: ok%s\n", r.Name, reach(r))
		}
		for _, n := range append(noteLines(r, len(r.Problems) > 0), hintLines(r)...) {
			fmt.Fprintln(g.err, n)
		}
	}
	return nil
}

// json writes one object on one line.
func (g *cli) json(v any) error {
	g.answered = true
	e := json.NewEncoder(g.out)
	e.SetEscapeHTML(false)
	return e.Encode(v)
}

// reach says what an ok covers, so that nobody reads more into it.
func reach(r *store.Report) string { return covered(r) + pointed(r) }

func pointed(r *store.Report) string {
	s := ""
	if r.Pointed > 0 {
		s = fmt.Sprintf("; not kept, only pointed at: %d files", r.Pointed)
	}
	if r.Away > 0 {
		s += fmt.Sprintf(", of which %d could not be looked at", r.Away)
	}
	return s
}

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
		kong.Description("One door for data that comes in: stores it as it came, recognises what it has, says what is missing.\n\nIt does not fetch, read, change or delete anything. Exit codes: 0 fine, 1 refused, a problem found or a difference (diff), 2 not understood, 3 stored but marked, 4 could not be done or looked up at all (no such source or object; the list, a declaration, a folder or a disk that cannot be read).\n\nSet both KEEP_ROOT (the folder for what is kept) and KEEP_SOURCES (the file that lists the sources) to try it without touching the real ones."),
		kong.Writers(stdout, stderr), kong.Vars{"version": version}, kong.Exit(func(c int) { exited, code = true, c }))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitProblem
	}
	ctx, err := p.Parse(args)
	if exited {
		return code
	}
	if err != nil {
		fmt.Fprintf(stderr, "keep: %s\n", err)
		g.cannot(args, err.Error(), err)
		if slices.Contains([]string{"search", "find", "grep", "rg", "query"}, args[0]) {
			fmt.Fprintln(stderr, "keep does not look inside what it holds. To search a source: keep latest SOURCE --to EMPTY-FOLDER, then: rg WORD EMPTY-FOLDER. keep latest SOURCE lists the names.")
		}
		if strings.HasPrefix(err.Error(), "unexpected argument") && ctx != nil {
			fmt.Fprintln(stderr, "Commands: declare, put, run, latest, ls, check, diff. keep COMMAND --help says more.")
		}
		return exitUsage
	}
	if g.home, err = store.NewHome(); err == nil {
		g.home.Program = "keep " + version
		if now := os.Getenv("KEEP_NOW"); now != "" {
			fmt.Fprintf(stderr, "keep: KEEP_NOW is set, pretending it is %s\n", now)
		}
		err = ctx.Run(g)
	}
	if err != nil {
		text := err.Error()
		var none store.ErrUndeclared
		if c := ctx.Command(); errors.As(err, &none) && !strings.HasPrefix(c, "put") && !strings.HasPrefix(c, "run") {
			text = strings.Replace(text, none.Error(), none.Short(), 1) // how to declare one is no help to a reader
			path := none.Name
			if g.asked != "" {
				path = g.asked
			}
			if source, name := g.home.Finder().Where(path); source != "" && !strings.HasPrefix(c, "ls") && !strings.HasPrefix(c, "list") {
				if strings.HasPrefix(c, "check") {
					text += ". That is written: keep:" + source + "/" + name
				} else {
					text += ". That is written: keep " + strings.Fields(c)[0] + " " + source + " " + store.ShellWord(name)
				}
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
