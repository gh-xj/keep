// Package cli is the command line of keep: five verbs over internal/store.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/alecthomas/kong"

	"github.com/gh-xj/keep/internal/store"
)

var version = "0.2.2"

const (
	exitOK = iota
	exitProblem
	exitUsage
	exitMarked // stored whole, but something about it looks wrong
)

type cli struct {
	Declare declareCmd `cmd:"" help:"Say once what a source is: who fetches it, how often, how long it may be silent."`
	Put     putCmd     `cmd:"" help:"Store what came in, whole or not at all. Also to say that you looked and there was nothing."`
	Latest  latestCmd  `cmd:"" help:"Give back what is kept: every row or file once, in its newest version, rows in order of time. With only a SOURCE, list what there is."`
	Ls      lsCmd      `cmd:"" aliases:"list" help:"List the sources: last look, newest item, size, number of problems."`
	Check   checkCmd   `cmd:"" help:"Look for holes, silence, and lost or changed files. Exits 1 when there is one; one line each."`

	Version kong.VersionFlag `help:"Print the version."`

	out, err io.Writer
	home     *store.Home
	code     int
}

type declareCmd struct {
	Name  string   `arg:"" help:"Short name, a-z 0-9 and -."`
	What  string   `required:"" help:"What it is, in a few words."`
	Who   string   `required:"" help:"Who fetches it and gets asked when it breaks."`
	Kind  string   `required:"" enum:"files,rows" help:"files: an export, a statement or a folder that comes again from time to time. rows: something that keeps growing (chats), one JSON object per line."`
	Every string   `required:"" help:"Somebody looks at least this often: 1d, 31d; or none."`
	Quiet string   `help:"rows, required: the longest silence of the whole source that is still normal, such as 30h; or none. One chat or account that falls silent among others does not ring; what must ring alone is declared as a source of its own."`
	ID    []string `help:"rows, required: the fields that make two rows the same item, such as local_id,timestamp."`
	Time  string   `help:"rows, required: the field that says when the item happened."`
	From  string   `help:"Data is expected from this date on (default: from the first item)."`
	Zone  string   `help:"The zone its days and months are counted in, such as Asia/Shanghai (default: this machine's)."`
	At    string   `type:"path" help:"Folder to keep it in (default ~/.local/share/keep/NAME)."`
}

func (c *declareCmd) Run(g *cli) error {
	s := &store.Source{Name: c.Name, What: c.What, Who: c.Who, Kind: c.Kind, Every: c.Every, Quiet: c.Quiet, ID: c.ID, Time: c.Time, From: c.From, Zone: c.Zone, Folder: c.At}
	if err := g.home.Declare(s); err != nil {
		return err // also store.ErrBack: nothing given now was used
	}
	fmt.Fprintf(g.out, "%s: declared in %s/source.yaml; days and months are counted in %s\n", c.Name, s.Folder, s.Zone)
	return nil
}

type putCmd struct {
	Source  string   `arg:""`
	Paths   []string `arg:"" optional:"" name:"path" help:"Files or folders. For rows: one OBJECT.jsonl per chat or account, or a folder of them."`
	Covers  string   `help:"files: the period this covers, such as 2026-03 or 2026-03-05..2026-03-31, or none. Missing months are found by it. Not needed for a source declared with --every none."`
	Taken   *string  `help:"When this was read at the source, if not now. For old exports."`
	Failed  []string `sep:"none" placeholder:"PART" help:"A part (a chat, a file) that could not be read this time; repeat for each. Needs no PATH if nothing else was read. It rings until the next put without it, which says that everything was read, also what this one missed."`
	Partial bool     `help:"You did not look at everything, so this does not count as a look at the whole source."`
	Nothing bool     `help:"You looked and there was nothing to hand over."`
}

func (c *putCmd) Run(g *cli) error {
	r, err := g.home.Put(c.Source, store.PutOptions{Paths: c.Paths, Covers: c.Covers, Taken: c.Taken, Failed: c.Failed, Partial: c.Partial, Nothing: c.Nothing})
	if r == nil {
		return err
	}
	unit := "files"
	if r.Declared.Kind == store.Rows {
		unit = "rows"
	}
	fmt.Fprintf(g.out, "%s: arrival %d: %d new %s", r.Source, r.Arrival, r.Kept, unit)
	if r.Versions > 0 {
		fmt.Fprintf(g.out, " (%d are new versions)", r.Versions)
	}
	fmt.Fprintf(g.out, ", %d already kept", r.Handed-r.Kept)
	if len(r.Failed) > 0 {
		fmt.Fprintf(g.out, ", %d parts not read", len(r.Failed))
	}
	if r.Covers != "" && r.Kept == 0 {
		fmt.Fprintf(g.out, "; nothing in it is new, so it does not show that %s is there", r.Covers)
	}
	if r.Partial {
		fmt.Fprint(g.out, "; partial, so it does not count as a look and fills no period")
	}
	fmt.Fprintln(g.out)
	for _, d := range r.Doubts {
		fmt.Fprintf(g.err, "%s: arrival %d is stored but marked: %s: %d. keep check stays red until source.yaml explains or voids it\n", r.Source, r.Arrival, d.What, d.Count)
		g.code = exitMarked
	}
	return err
}

type latestCmd struct {
	Source string `arg:""`
	Object string `arg:"" optional:"" help:"One chat, account or file, written to standard output. Put -- before a name that begins with a dash."`
	To     string `type:"path" help:"Write everything into this empty folder."`
}

func (c *latestCmd) Run(g *cli) error {
	if c.Object != "" && c.To != "" {
		return store.ErrUsage{Text: "--to is for everything; leave out " + c.Object + ", or leave out --to and redirect the output"}
	}
	l, err := g.home.Latest(c.Source, c.Object, c.To, g.out)
	if err != nil {
		return err
	}
	if l.Passed > 0 {
		fmt.Fprintf(g.err, "%s: files whose newest version is marked as doubtful, so you get the one before it: %d\n", c.Source, l.Passed)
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
	return nil
}

type lsCmd struct{}

func (c *lsCmd) Run(g *cli) error {
	rs, err := g.home.CheckAll(nil, false)
	if err != nil {
		return err
	}
	if len(rs) == 0 {
		fmt.Fprintln(g.out, "no sources yet; see keep declare --help")
		return nil
	}
	w := tabwriter.NewWriter(g.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "SOURCE\tKIND\tWHO\tLAST LOOK\tNEWEST\tITEMS\tARRIVALS\tMB\tPROBLEMS")
	for _, r := range rs {
		kind, who, look, newest := "?", "?", "-", "-"
		if s := r.Source; s != nil {
			kind, who = s.Kind, s.Who
			if !r.LastLook.IsZero() {
				look = r.LastLook.In(s.Loc).Format("2006-01-02 15:04")
			} else if !r.InPart.IsZero() {
				look = "part " + r.InPart.In(s.Loc).Format("2006-01-02 15:04")
			}
			if !r.Newest.IsZero() {
				newest = lastMoment(r).Format("2006-01-02 15:04")
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%d\t%d\t%.1f\t%d\n", r.Name, kind, who, look, newest, r.Items, r.Arrivals, float64(r.Bytes)/1e6, len(r.Problems))
	}
	return w.Flush()
}

type checkCmd struct {
	Sources []string `arg:"" optional:"" name:"source" help:"Default: every declared source."`
	Full    bool     `help:"Read every byte. Otherwise a file of 64 MB or more that was read within 30 days passes by its size and time. A TB on a USB disk takes about 20 minutes. Do this on a copy."`
}

func (c *checkCmd) Run(g *cli) error {
	rs, err := g.home.CheckAll(c.Sources, c.Full)
	if err != nil {
		return err
	}
	if len(rs) == 0 {
		return errors.New("no source is declared, so there is nothing to vouch for")
	}
	for _, r := range rs {
		for _, p := range r.Problems {
			fmt.Fprintf(g.out, "%s: %s\n", r.Name, p)
			g.code = exitProblem
		}
		if len(r.Problems) == 0 {
			fmt.Fprintf(g.out, "%s: ok%s\n", r.Name, reach(r))
		}
		if len(r.Problems) > 0 && r.Unread > 0 {
			r.Notes = append(r.Notes, strings.TrimPrefix(unread(r), "; "))
		}
		for _, n := range r.Notes {
			fmt.Fprintf(g.err, "%s: note: %s\n", r.Name, n)
		}
		for _, n := range r.Hints {
			fmt.Fprintf(g.err, "%s: %s\n", r.Name, n)
		}
	}
	return nil
}

// reach says what an ok covers, so that nobody reads more into it.
func reach(r *store.Report) string {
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
	g := &cli{out: stdout, err: stderr}
	exited, code := false, 0
	p, err := kong.New(g, kong.Name("keep"),
		kong.Description("One door for data that comes in: stores it as it came, recognises what it has, says what is missing.\n\nIt does not fetch, read, change or delete anything. Exit codes: 0 fine, 1 refused or a problem found, 2 not understood, 3 stored but marked."),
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
		if strings.HasPrefix(err.Error(), "unexpected argument") && ctx != nil {
			fmt.Fprintln(stderr, "Commands: declare, put, latest, ls, check. keep COMMAND --help says more.")
		}
		return exitUsage
	}
	if g.home, err = store.NewHome(); err == nil {
		if now := os.Getenv("KEEP_NOW"); now != "" {
			fmt.Fprintf(stderr, "keep: KEEP_NOW is set, pretending it is %s\n", now)
		}
		err = ctx.Run(g)
	}
	if err != nil {
		fmt.Fprintf(stderr, "keep: %s\n", err)
		var usage store.ErrUsage
		if errors.As(err, &usage) {
			return exitUsage
		}
		return exitProblem
	}
	return g.code
}
