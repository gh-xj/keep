// Package store is the on-disk contract of docs/format.md: sources, arrivals, and the rules for reading them.
package store

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	Rows  = "rows"
	Files = "files"
)

// Number is that of an arrival, in a rule or behind a flag. It is decimal as it is written, with or without the zeros that its
// folder has, and quotes: YAML has 000012 for 10, and so has what reads the flags.
type Number int

func (n *Number) UnmarshalText(b []byte) error {
	i, err := strconv.ParseUint(string(b), 10, strconv.IntSize-1)
	if errors.Is(err, strconv.ErrRange) { // digits alone, and too many of them
		return errors.New("no arrival has a number that large")
	}
	if err != nil {
		return errors.New("that is no number of an arrival; write its digits alone, such as 12 or 000012")
	}
	*n = Number(i)
	return nil
}

func (n *Number) UnmarshalYAML(v *yaml.Node) error {
	if err := n.UnmarshalText([]byte(v.Value)); err != nil {
		return fmt.Errorf("line %d: %w", v.Line, err)
	}
	return nil
}

type Explained struct {
	From    string `yaml:"from,omitempty"`
	To      string `yaml:"to,omitempty"`
	Arrival Number `yaml:"arrival,omitempty"`
	Why     string `yaml:"why"`
}

type Void struct {
	Arrival Number `yaml:"arrival"`
	Why     string `yaml:"why"`
}

type Changed struct {
	What string `yaml:"what"`
	From string `yaml:"from"`
	To   string `yaml:"to"`
	On   string `yaml:"on"`
	Why  string `yaml:"why"`
}

// Source is one source.yaml. keep writes it once, at declare; after that it is edited by hand.
type Source struct {
	Name      string      `yaml:"name"`
	What      string      `yaml:"what"`
	Who       string      `yaml:"who"`
	Kind      string      `yaml:"kind"`
	Every     string      `yaml:"every"`
	Due       string      `yaml:"due,omitempty"`
	Quiet     string      `yaml:"quiet,omitempty"`
	Zone      string      `yaml:"zone"`
	ID        []string    `yaml:"id,omitempty,flow"`
	Time      string      `yaml:"time,omitempty"`
	From      string      `yaml:"from,omitempty"`
	Explained []Explained `yaml:"explained,omitempty"`
	Void      []Void      `yaml:"void,omitempty"`
	Changed   []Changed   `yaml:"changed,omitempty"`

	Stays string `yaml:"stays,omitempty"` // here: nothing of it may go into a project; only-here: nor into a second copy

	// Only in the config.yaml of a project.
	Was    []string `yaml:"was,omitempty,flow"` // SOURCE/FOLDER, what it was before
	Large  *Large   `yaml:"large,omitempty"`
	Closed string   `yaml:"closed,omitempty"` // why nothing may be stored

	project bool
	own     int             // the number of this computer
	others  map[int]last    // the same as lastNumber and lastSum, for the other computers
	id      string          // of this computer, which tells two that have one number apart
	apart   bool            // the list says large: none, and the rules say no large at all
	outside map[string]bool // places, such as 000012/files/a.mov, whose bytes are where large says, filled by load
	noGit   string          // git is not to be used here, and why that is no harm; filled by inPlainGit
	cloud   map[int]bool    // those of coming whose record is only in the cloud and cannot be read; also own ones
	clouded []*arrival      // what is known of those
	coming  map[int]bool    // arrivals of other computers that are not here whole yet, filled by load and missing
	at      time.Time       // now
	stage   string          // where an arrival is built
	// another says that the list of this computer has a source of that name, and that it is not this one.
	another func(name string) bool

	lastNumber  int    // the newest arrival .last vouches for, filled by load
	lastSum     string // and the hash of its record
	interrupted bool   // a put was killed after .last and before its arrival was in place

	Folder string         `yaml:"-"`
	Loc    *time.Location `yaml:"-"`
}

var nameRule = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// validate reports the first thing in a declaration that cannot be used.
func (s *Source) validate() (err error) {
	miss := func(field, v string) error {
		if strings.TrimSpace(v) == "" {
			return fmt.Errorf("%s is missing", field)
		}
		return nil
	}
	if !nameRule.MatchString(s.Name) {
		return fmt.Errorf("the name %q can only hold a-z, 0-9 and -", s.Name)
	}
	err = errors.Join(miss("what", s.What), miss("who", s.Who), miss("every", s.Every), miss("zone", s.Zone))
	if s.Kind == Rows {
		err = errors.Join(err, miss("id (the fields that make two rows the same item)", strings.Join(s.ID, "")),
			miss("time (the field that says when an item happened)", s.Time), miss("quiet (the longest silence that is still normal, or none)", s.Quiet))
	}
	if err != nil {
		return err
	}
	if s.Loc, err = time.LoadLocation(s.Zone); err != nil {
		return fmt.Errorf("zone: %w", err)
	}
	if _, _, err = ParseSpan(s.Every); err != nil {
		return fmt.Errorf("every: %w", err)
	}
	if s.From != "" {
		if _, err = ParseMoment(s.From, s.Loc); err != nil {
			return fmt.Errorf("from: %w", err)
		}
	}
	if s.Due != "" {
		if _, _, err = ParseSpan(s.Due); err != nil {
			return fmt.Errorf("due: %w", err)
		}
	}
	switch s.Kind {
	case Rows:
		if s.Due != "" {
			return errors.New("due belongs to files, whose periods arrive after they end; for rows, quiet says how long nothing may come")
		}
		if _, _, err = ParseSpan(s.Quiet); err != nil {
			return fmt.Errorf("quiet: %w", err)
		}
	case Files:
		if len(s.ID) > 0 || s.Time != "" {
			return errors.New("id and time belong to a rows source; for files, holes are found by the periods given with put --covers")
		}
		if s.Quiet != "" {
			if d, rings, err := ParseSpan(s.Quiet); err != nil {
				return fmt.Errorf("quiet: %w", err)
			} else if !rings || d == 0 {
				return errors.New("quiet of files says for how long put --nothing may stand for its period, such as 3d; without an end a collector that no longer gets in would never ring. Leave it out if that never counts")
			}
		}
	default:
		return fmt.Errorf("kind is %q; it can be rows (things that keep growing) or files (a set taken again from time to time)", s.Kind)
	}
	for _, v := range s.Void {
		if v.Arrival < 1 || v.Why == "" {
			return errors.New("each void line needs an arrival number and why")
		}
	}
	for _, e := range s.Explained {
		if e.Why == "" || (e.Arrival > 0) == (e.From != "" || e.To != "") || (e.Arrival == 0 && (e.From == "" || e.To == "")) {
			return errors.New("each explained line needs why, and either from and to, or an arrival number")
		}
		if e.Arrival == 0 {
			if _, _, err := ParsePeriod(e.From+".."+e.To, s.Loc); err != nil {
				return fmt.Errorf("explained: %w", err)
			}
		}
	}
	for _, c := range s.Changed {
		if c.What == "" || c.From == "" || c.To == "" || c.Why == "" {
			return errors.New("each changed line needs what, from, to, on and why")
		}
		if c.What == "quiet" {
			if _, _, err := ParseSpan(c.From); err != nil {
				return fmt.Errorf("changed: from: %w", err)
			}
		}
		if _, err := ParseMoment(c.On, s.Loc); err != nil {
			return fmt.Errorf("changed: on: %w", err)
		}
	}
	return nil
}

func (s *Source) voided(n int) bool {
	for _, v := range s.Void {
		if int(v.Arrival) == n {
			return true
		}
	}
	return false
}

func readSource(folder string) (*Source, error) {
	file := declarationOf(folder)
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	s := &Source{Folder: folder}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(s); errors.Is(err, io.EOF) {
		only := "" // what somebody wrote and then put a # before is not nothing: no rule of it is in force, and it is there to be read
		if !blank(b) {
			only = " but comments"
		}
		return nil, fmt.Errorf("%s %w%s (%d bytes)", filepath.Base(file), errEmpty, only, len(b))
	} else if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: there is something after a --- line, and it would be ignored", filepath.Base(file))
	}
	if err := cmp.Or(s.settle(), s.validate()); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(file), err)
	}
	return s, nil
}

// blank says that a declaration holds nothing that anybody wrote: no byte, or white space alone, as after a disk that was full.
func blank(b []byte) bool {
	return len(bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(b), []byte("\ufeff")))) == 0
}

// Home knows where the list of sources is and what time it is.
type Home struct {
	List  string // sources.yaml
	Root  string // where a source goes when declare is not told
	State string // when large files were last read; can be thrown away
	Now   func() time.Time

	Program string // name and version, written into each arrival
	Adds    bool   // add asks: what is said back is in its words, and a new folder is said for every source
	Named   string // the --name that was given, for the command in an answer
	Unsure  string // after storing: what may belong into a project instead that cannot be read now, or ""
	// Moved is called when a put has moved aside what a killed one left in the folder for large files, at once: it copies large
	// files next, and when it is killed too, no put after it names the folder that this is in now; only a note of check does.
	Moved func(r *Record)
	// Anew is called when the rules for git in the .keep of a project were written over others, at once: the note says which lines are
	// gone, and they may stand nowhere else.
	Anew    func(name, note string)
	moving  string // the old name of the folder that something goes into, SOURCE/FOLDER, when that has moved into a project
	byPlace *Here  // the project was found only by where one stands
}

func NewHome() (*Home, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	home := &Home{List: os.Getenv("KEEP_SOURCES"), Root: os.Getenv("KEEP_ROOT"), Now: time.Now}
	if (home.List == "") != (home.Root == "") { // half a trial leaves its other half among the real sources
		return nil, ErrUsage{"set both KEEP_SOURCES and KEEP_ROOT, or neither"}
	}
	home.State = filepath.Join(filepath.Dir(home.List), "state")
	if home.List == "" {
		home.State = filepath.Join(h, ".local", "state", "keep")
		home.List = filepath.Join(h, ".config", "keep", "sources.yaml")
	}
	if home.Root == "" {
		home.Root = filepath.Join(h, ".local", "share", "keep")
	}
	if v := os.Getenv("KEEP_NOW"); v != "" { // tests only; the CLI says so on every run
		t, err := ParseMoment(v, time.Local)
		if err != nil {
			return nil, fmt.Errorf("KEEP_NOW: %w", err)
		}
		home.Now = func() time.Time { return t }
	}
	return home, nil
}

func (h *Home) folders() (map[string]string, error) {
	m, _, err := h.list()
	if err != nil {
		return nil, err
	}
	// The project one stands in counts without the list: it may have come from another computer.
	if s, err := h.nearest(); err == nil && s != nil && m[s.Name] == "" {
		m[s.Name] = s.Folder
	}
	return m, nil
}

// raw is the list of sources as it is written.
func (h *Home) raw() (map[string]any, error) {
	b, err := os.ReadFile(h.List)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, ErrUnreached{err}
	}
	m := map[string]any{}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, ErrUnreached{fmt.Errorf("%s: %w", h.List, err)}
	}
	return m, nil
}

// list gives the folder of each source, and the folders below which every .keep is looked for.
func (h *Home) list() (folders map[string]string, below []string, err error) {
	folders, below, _, err = h.whole()
	return folders, below, err
}

// whole gives also where this computer has the large files of a project, when that is not where the project says:
// house: {folder: ~/house/.keep, large: /Volumes/other/house}, or large: none when it has none of them.
func (h *Home) whole() (folders map[string]string, below []string, large map[string]string, err error) {
	m, err := h.raw()
	if err != nil {
		return nil, nil, nil, err
	}
	large = map[string]string{}
	folders, from := map[string]string{}, filepath.Dir(h.List)
	for name, v := range m {
		if many, ok := v.([]any); ok && name == lookIn {
			for _, x := range many {
				below = append(below, homely(fmt.Sprint(x), from))
			}
		} else if one, ok := v.(string); ok && name != lookIn {
			folders[name] = homely(one, from)
		} else if x, ok := v.(map[string]any); ok && name != lookIn && x["folder"] != nil && (len(x) == 1 || len(x) == 2 && x["large"] != nil) {
			folders[name] = homely(fmt.Sprint(x["folder"]), from)
			if at := x["large"]; at != nil {
				large[name] = homely(fmt.Sprint(at), from)
				if at == elsewhere {
					large[name] = elsewhere
				}
			}
		} else {
			return nil, nil, nil, ErrUnreached{fmt.Errorf("%s: %s should be a folder, or {folder: ..., large: ...}, and look-in a list of folders", h.List, name)}
		}
	}
	return folders, below, large, nil
}

// Names lists the declared sources in order.
func (h *Home) Names() ([]string, error) {
	m, err := h.folders()
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	sort.Strings(out)
	return out, err
}

// Never says what check will not do, or cannot, as the source is declared: once, when that can still be changed.
func (s *Source) Never() string {
	every, looks, _ := ParseSpan(s.Every)
	if !looks {
		text := "every is none: nobody has to look"
		if s.Due == "" {
			text += ", and what is missing at the end is not reported"
		}
		return text
	}
	if quiet, _, _ := ParseSpan(s.Quiet); s.Kind == Files && s.Quiet != "" && quiet < every {
		return fmt.Sprintf("quiet %s is shorter than every %s, so the first --nothing rings already. Make quiet as long as every, or longer, in %s", s.Quiet, s.Every, s.yaml())
	}
	return ""
}

// ErrUndeclared carries the text that says how to declare a source.
type ErrUndeclared struct{ Name, Known, Meant, Instead string } // Instead is what to do, where declaring a source is not it

func (e ErrUndeclared) meant() string {
	if e.Meant == "" {
		return ""
	}
	return " Did you mean " + e.Meant + "?"
}

// Alike gives the declared name that this one was probably meant to be, or "".
func (h *Home) Alike(name string) string {
	names, _ := h.Names()
	return alike(name, names)
}

// alike finds the name that was probably meant: the one with the fewest letters that differ, or one that has it as a part.
func alike(name string, names []string) (best string) {
	least := 1 + len(name)/4
	for _, n := range names {
		if d := distance(name, n); d <= least {
			best, least = n, d-1
		}
	}
	for _, n := range names {
		if best == "" && len(name) >= 3 && slices.Contains(strings.Split(n, "-"), name) {
			best = n
		}
	}
	return best
}

// distance counts the letters to add, take away, change or swap with the next one.
func distance(a, b string) int {
	d := make([][]int, len(a)+1)
	for i := range d {
		d[i] = make([]int, len(b)+1)
		for j := range d[i] {
			switch {
			case i == 0 || j == 0:
				d[i][j] = i + j
				continue
			case a[i-1] == b[j-1]:
				d[i][j] = d[i-1][j-1]
			default:
				d[i][j] = 1 + min(d[i-1][j-1], d[i-1][j], d[i][j-1])
			}
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				d[i][j] = min(d[i][j], 1+d[i-2][j-2])
			}
		}
	}
	return d[len(a)][len(b)]
}

func (e ErrUndeclared) Error() string {
	if e.Instead != "" {
		return fmt.Sprintf("no source is called %q.%s %s Nothing was stored. Known: %s", e.Name, e.meant(), e.Instead, e.Known)
	}
	none := fmt.Sprintf("no source is called %q.%s Nothing was stored. Known: %s", e.Name, e.meant(), e.Known)
	// No line that declare would refuse: a name it does not take is said as that, and nothing in the lines needs quotes then.
	switch {
	case !nameRule.MatchString(e.Name):
		return none + "\nNone can be declared under that name either: the name of a source can only hold a-z, 0-9 and -, and begins with a letter or a digit."
	case e.Name == lookIn || e.Name == failedFolder:
		return none + "\nNone can be declared under that name either: " + e.Name + " has a meaning of its own. Take another name."
	}
	return fmt.Sprintf(`%s
Declare it once, with your own words for the capitals, then store again:
  keep declare %s --kind files --what WHAT-IT-IS --who WHO-FETCHES-IT --every HOW-OFTEN
  keep declare %s --kind rows --what WHAT-IT-IS --who WHO-FETCHES-IT --every HOW-OFTEN --quiet LONGEST-NORMAL-SILENCE --id FIELDS --time FIELD
files is an export, a statement or a folder that comes again from time to time; rows is something that keeps growing, one JSON object per line. Lengths of time look like 30h, 1d or 31d; none if nothing is expected.`, none, e.Name, e.Name)
}

// Short is for whoever only wanted to read.
func (e ErrUndeclared) Short() string {
	return fmt.Sprintf("no source is called %q.%s Known: %s", e.Name, e.meant(), e.Known)
}

// Open reads the declaration of one source.
func (h *Home) Open(name string) (s *Source, err error) {
	defer func() {
		if err != nil {
			err = ErrUnreached{err}
		}
	}()
	m, err := h.folders()
	if err != nil {
		return nil, err
	}
	folder, ok := m[name]
	if !ok {
		names, _ := h.Names()
		known := strings.Join(names, ", ")
		if known == "" {
			known = "none yet"
		}
		return nil, ErrUndeclared{Name: name, Known: known, Meant: alike(name, names)}
	}
	if isProject(folder) {
		if folder, err = h.lasting(folder); err != nil {
			return nil, err
		}
	}
	s, err = readSource(folder)
	if errors.Is(err, fs.ErrNotExist) {
		if err := attached(folder); err != nil {
			return nil, err
		}
		return nil, lastly{fmt.Errorf("%s: %w", name, errGone), "What to do: keep check " + name}
	}
	if errors.Is(err, errEmpty) {
		return nil, fmt.Errorf("%s: %w. What to do: keep check %s", folder, err, name)
	}
	if err != nil {
		return nil, err
	}
	if near, _ := h.nearest(); near != nil && near.Name == name && resolved(near.Folder) != h.standsAt(folder) {
		return nil, fmt.Errorf("two sources are called %s: %s, and %s in %s. Give one of them another name", name, near.Folder, folder, h.List)
	}
	if s.Name != name {
		return nil, fmt.Errorf("%s says its name is %q. What to do: keep check %s", filepath.Base(s.yaml()), s.Name, name)
	}
	h.enter(s)
	return s, nil
}

// ErrBack says that nothing was declared: the folder already had a declaration, and it is on the list again, with all that keep
// writes beside it. Where some of that could not be written, the answer is that failure and not this.
var ErrBack = errors.New("it was declared before and had dropped off the list. It is back as it was; what you gave now was not used")

// Declare creates the folder and source.yaml and adds the source to the list.
func (h *Home) Declare(s *Source) error {
	if s.Folder == "" {
		s.Folder = filepath.Join(h.Root, s.Name)
	}
	folder, err := filepath.Abs(s.Folder)
	if err != nil {
		return err
	}
	if isProject(folder) {
		if folder, err = h.lasting(folder); err != nil {
			return fmt.Errorf("%w. Nothing was declared", err)
		}
	}
	s.Folder = folder
	old, err := readSource(folder)
	if errors.Is(err, errEmpty) || isProject(folder) && err != nil && !notThere(err) { // that it is on the list does not make it fine
		return h.unruled(s.Name, folder)
	}
	if listed := h.calls(folder); err == nil && isProject(folder) && listed != "" && listed != old.Name { // that it is on the list does not make it fine
		return fmt.Errorf("%s says its name is %q, and the list of this computer has that folder as %s. Nothing was changed. What to do: %s", old.yaml(), old.Name, listed, h.renamed(listed, old))
	}
	if err == nil && isProject(folder) && (s.Name == "" || s.Name == old.Name) { // it came with the project, or its .gitignore was lost
		*s = *old
	} else if _, none := os.Stat(declarationOf(folder)); isProject(folder) && notThere(none) {
		if outer := submoduleOf(folder); outer != "" {
			return noSubmodule(outer, s.Name)
		}
	}
	if _, none := os.Stat(declarationOf(folder)); notThere(none) {
		if there, _ := os.ReadDir(filepath.Join(folder, "arrivals")); len(there) > 0 {
			return h.unruled(s.Name, folder)
		}
	}
	if s.Zone == "" {
		s.Zone = localZone()
	}
	if err := cmp.Or(s.settle(), s.validate()); err != nil {
		return err
	}
	if _, err := readSource(folder); err != nil && s.Name == failedFolder { // before 0.7.0 a project could be called so, and it can still be listed
		return ErrUsage{"failed is the folder for the output of failed commands; take another name. Nothing was declared"}
	}
	if s.Name == lookIn {
		return ErrUsage{"look-in has a meaning of its own in the list of sources; take another name"}
	}
	if err := os.MkdirAll(filepath.Dir(h.List), 0o700); err != nil {
		return err
	}
	unlock, err := lock(h.List + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	m, _, err := h.list()
	if err != nil {
		return err
	}
	if at, ok := m[s.Name]; ok {
		if s.project && h.standsAt(at) == resolved(folder) {
			if _, err := os.Stat(s.yaml()); err == nil {
				if err := h.furnish(s); err != nil { // not ErrBack beside it: who asks is told that all is as it should be
					return unfurnished(folder+" is on the list of this computer, but ", err)
				}
				return ErrBack
			}
		}
		if _, err := os.Stat(declarationOf(at)); errors.Is(err, fs.ErrNotExist) { // never made anew here: an empty mount point looks the same
			if err := attached(at); err != nil {
				return fmt.Errorf("%s is declared already, in %s, and %w. Nothing was changed. Attach it", s.Name, at, err)
			}
			if there, _ := os.ReadDir(filepath.Join(at, "arrivals")); len(there) > 0 {
				return h.unruled(s.Name, at)
			}
			return fmt.Errorf("%s is declared already, in %s, and nothing is there now. Nothing was changed. To go on: %s", s.Name, at, h.lostText(s.Name, at))
		}
		return fmt.Errorf("%s is declared already. Nothing was changed. Its declaration is edited by hand: %s", s.Name, declarationOf(at))
	}
	if old, err := readSource(folder); err == nil && old.Name != s.Name {
		return fmt.Errorf("%s already belongs to %s", folder, old.Name)
	} else if err == nil {
		if s.project {
			err = h.furnish(s)
		} else {
			*s = *old // what holds, so that whoever asked can be told which of the words given now were not used
		}
		listed := h.addToList(s.Name, folder)
		if err == nil {
			return cmp.Or(listed, ErrBack)
		}
		if listed == nil {
			return unfurnished(folder+" is on the list of this computer now, but ", err)
		}
		if _, says := listed.(offList); !says {
			listed = fmt.Errorf("%s is not on the list of this computer: %w", folder, listed)
		}
		return errors.Join(listed, unfurnished("", err))
	}
	if left, err := os.ReadDir(folder); err == nil && len(left) > 0 {
		return fmt.Errorf("%s is not empty; a source needs a folder of its own", folder)
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	b, err := yaml.Marshal(s)
	if s.project {
		if b, err = s.projectText(); err == nil {
			if err = h.furnish(s); err != nil {
				err = unfurnished("nothing is declared in "+folder+" yet: ", err)
			}
		}
	}
	if err != nil {
		return err
	}
	if err := writeNew(s.yaml(), b, 0o600); err != nil {
		return err
	}
	return h.addToList(s.Name, folder)
}

// offList says of a source that is declared, with all that belongs to it, that the list of sources takes no line for it, and what to
// write there by hand.
type offList struct{ name, folder, why string }

func (e offList) Error() string { return e.name + " is declared, in " + e.folder + ", and " + e.why }

// byHand gives the line of a source for whoever adds it to the list by hand, and where in the list it goes when that is not under
// the others: where all of it stands between { and }, nothing behind them is read, and a comma in a name ends the name.
func (h *Home) byHand(name, folder string) (where, line string) {
	var list yaml.Node
	b, _ := os.ReadFile(h.List)
	_ = yaml.Unmarshal(b, &list)
	word := func(v string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v} }
	it := &yaml.Node{Kind: yaml.MappingNode, Content: []*yaml.Node{word(name), word(folder)}}
	braces := len(list.Content) == 1 && list.Content[0].Style&yaml.FlowStyle != 0
	if braces {
		it.Style, where = yaml.FlowStyle, ", inside its braces"
		if len(list.Content[0].Content) > 0 {
			where += " and behind a comma"
		}
	}
	b, _ = yaml.Marshal(it)
	if line = strings.TrimSpace(string(b)); braces {
		line = strings.TrimSuffix(strings.TrimPrefix(line, "{"), "}")
	}
	return where, line
}

func (h *Home) addToList(name, folder string) error {
	m, err := h.raw()
	if err != nil {
		return err
	}
	entry := folder
	if isProject(folder) {
		entry = tilde(folder)
	}
	m[name] = entry
	// A source kept elsewhere leaves a link under the root, so that a line lost from the list is noticed.
	if link := filepath.Join(h.Root, name); link != folder {
		if err := os.MkdirAll(h.Root, 0o700); err != nil {
			return err
		}
		if err := os.Symlink(folder, link); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	list := h.List
	if real, err := filepath.EvalSymlinks(list); err == nil {
		list = real
	}
	// The list is edited by hand too (look-in, large: none, a line that is taken out), and a comment in it stands nowhere else. So
	// the line is added behind what is written there, and that stays as it is, byte for byte. Before 0.13.0 the whole list was
	// written anew from what had been read of it: without its comments, and in another order and layout.
	old, err := os.ReadFile(list)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return ErrUnreached{err}
	}
	line, err := yaml.Marshal(map[string]any{name: entry})
	if err != nil {
		return err
	}
	text := old
	if len(m) == 1 { // "{}" is how a list with nothing in it is written, and takes no line behind it
		text = nil
		for l := range bytes.Lines(old) {
			if strings.TrimSpace(string(l)) != "{}" {
				text = append(text, l...)
			}
		}
	}
	if len(text) > 0 && !bytes.HasSuffix(text, []byte("\n")) {
		text = append(text[:len(text):len(text)], '\n')
	}
	text = append(text[:len(text):len(text)], line...)
	var now map[string]any
	if err := yaml.Unmarshal(text, &now); err != nil || !reflect.DeepEqual(now, m) { // as when all of it stands between { and }
		if bytes.ContainsRune(old, '#') {
			where, line := h.byHand(name, entry)
			return offList{name, folder, fmt.Sprintf("is not on the list of this computer yet: %s is written so that no line can be added behind what it has, and writing it anew would leave out its comments. Add this line to it by hand%s: %s", h.List, where, line)}
		}
		if text, err = yaml.Marshal(m); err != nil {
			return err
		}
	}
	return writeWhole(list, text, 0o600)
}

// unlisted gives folders under the default root that hold a source nobody will check.
func (h *Home) unlisted() (names []string) {
	m, err := h.folders()
	if err != nil {
		return nil
	}
	in := map[string]bool{}
	for _, f := range m {
		in[h.standsAt(f)] = true
	}
	found, _ := filepath.Glob(filepath.Join(h.Root, "*", sourceFile))
	more, _ := filepath.Glob(filepath.Join(h.Root, "*", projectFile))
	found = append(found, more...)
	for _, f := range found {
		if d := filepath.Dir(f); !in[resolved(d)] {
			names = append(names, filepath.Base(d))
		}
	}
	return names
}

func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

func lock(path string) (func(), error) { return lockUnless(nil, path) }

// lockUnless waits until nobody else has the lock, or a signal comes.
func lockUnless(stop <-chan os.Signal, path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for how := syscall.LOCK_EX; ; {
		if stop != nil {
			how |= syscall.LOCK_NB
		}
		err := syscall.Flock(int(f.Fd()), how)
		if err == nil {
			break
		}
		if stop == nil || !errors.Is(err, syscall.EWOULDBLOCK) {
			f.Close()
			return nil, err
		}
		select {
		case sig := <-stop:
			f.Close()
			return nil, fmt.Errorf("keep was told to stop (%s) while it waited for another keep.", sig)
		case <-time.After(50 * time.Millisecond):
		}
	}
	return func() { f.Close() }, nil
}

// writeNew creates a file that must not exist yet and makes sure it reached the disk.
func writeNew(path string, b []byte, mode fs.FileMode) error {
	return writeFrom(path, bytes.NewReader(b), mode)
}

// Made is for tests, which kill keep when a file is there and has nothing in it yet.
var Made = func(path string) {}

func writeFrom(path string, from io.Reader, mode fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	Made(path)
	_, err = io.Copy(f, from)
	return errors.Join(err, f.Sync(), f.Close())
}

// writeWhole puts a file of keep's own in place whole, where the one before it may stand: the list of sources, the number of this
// computer, what it remembers. It is built beside it under a name that is drawn for it and taken with O_EXCL, so that nobody else
// has it, and then moved over the old one. Nothing is removed to make room: a name such as FILE.new can be somebody's file.
func writeWhole(path string, b []byte, mode fs.FileMode) error {
	tmp := fmt.Sprintf("%s.%016x", path, rand.Uint64())
	if err := writeNew(tmp, b, mode); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			_ = os.Remove(tmp) // made here, half
		}
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp) // made here a moment ago, under a name of its own
		return err
	}
	return nil
}
