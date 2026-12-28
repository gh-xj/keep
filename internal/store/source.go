// Package store is the on-disk contract of docs/format.md: sources, arrivals, and the rules for reading them.
package store

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	Rows  = "rows"
	Files = "files"
)

type Explained struct {
	From    string `yaml:"from,omitempty"`
	To      string `yaml:"to,omitempty"`
	Arrival int    `yaml:"arrival,omitempty"`
	Why     string `yaml:"why"`
}

type Void struct {
	Arrival int    `yaml:"arrival"`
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
	Logins    string      `yaml:"logins,omitempty"` // strict: refuse what is only named like a login too
	Zone      string      `yaml:"zone"`
	ID        []string    `yaml:"id,omitempty,flow"`
	Time      string      `yaml:"time,omitempty"`
	From      string      `yaml:"from,omitempty"`
	Explained []Explained `yaml:"explained,omitempty"`
	Void      []Void      `yaml:"void,omitempty"`
	Changed   []Changed   `yaml:"changed,omitempty"`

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
	if s.Logins != "" && s.Logins != "strict" {
		return fmt.Errorf("logins is %q; it can only be strict, which refuses what is only named like a login too; else leave it out", s.Logins)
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
		if v.Arrival == n {
			return true
		}
	}
	return false
}

func readSource(folder string) (*Source, error) {
	b, err := os.ReadFile(filepath.Join(folder, "source.yaml"))
	if err != nil {
		return nil, err
	}
	s := &Source{Folder: folder}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(s); err != nil {
		return nil, fmt.Errorf("source.yaml: %w", err)
	}
	if err := d.Decode(new(any)); !errors.Is(err, io.EOF) {
		return nil, errors.New("source.yaml: there is something after a --- line, and it would be ignored")
	}
	if err := s.validate(); err != nil {
		return nil, fmt.Errorf("source.yaml: %w", err)
	}
	return s, nil
}

// Home knows where the list of sources is and what time it is.
type Home struct {
	List  string // sources.yaml
	Root  string // where a source goes when declare is not told
	State string // when large files were last read; can be thrown away
	Now   func() time.Time

	Program string // name and version, written into each arrival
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
	b, err := os.ReadFile(h.List)
	if errors.Is(err, fs.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, ErrUnreached{err}
	}
	m := map[string]string{}
	if err := yaml.Unmarshal(b, &m); err != nil {
		return nil, ErrUnreached{fmt.Errorf("%s: %w", h.List, err)}
	}
	return m, nil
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

// ErrUndeclared carries the text that says how to declare a source.
type ErrUndeclared struct{ Name, Known string }

func (e ErrUndeclared) Error() string {
	return fmt.Sprintf(`no source is called %q. Nothing was stored. Known: %s
Declare it once, with your own words for the capitals, then put again:
  keep declare %s --kind files --what WHAT-IT-IS --who WHO-FETCHES-IT --every HOW-OFTEN
  keep declare %s --kind rows --what WHAT-IT-IS --who WHO-FETCHES-IT --every HOW-OFTEN --quiet LONGEST-NORMAL-SILENCE --id FIELDS --time FIELD
files is an export, a statement or a folder that comes again from time to time; rows is something that keeps growing, one JSON object per line. Lengths of time look like 30h, 1d or 31d; none if nothing is expected.`, e.Name, e.Known, e.Name, e.Name)
}

// Short is for whoever only wanted to read.
func (e ErrUndeclared) Short() string {
	return fmt.Sprintf("no source is called %q. Known: %s", e.Name, e.Known)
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
		return nil, ErrUndeclared{name, known}
	}
	s, err = readSource(folder)
	if errors.Is(err, fs.ErrNotExist) {
		if err := attached(folder); err != nil {
			return nil, err
		}
		return nil, errGone
	}
	if err != nil {
		return nil, err
	}
	if s.Name != name {
		return nil, fmt.Errorf("source.yaml says its name is %q", s.Name)
	}
	return s, nil
}

// ErrBack says that nothing was declared: the folder already had a declaration, and it is on the list again.
var ErrBack = errors.New("it was declared before and had dropped off the list. It is back as it was; what you gave now was not used")

// Declare creates the folder and source.yaml and adds the source to the list.
func (h *Home) Declare(s *Source) error {
	if s.Zone == "" {
		s.Zone = localZone()
	}
	if err := s.validate(); err != nil {
		return err
	}
	if s.Folder == "" {
		s.Folder = filepath.Join(h.Root, s.Name)
	}
	folder, err := filepath.Abs(s.Folder)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(h.List), 0o700); err != nil {
		return err
	}
	unlock, err := lock(h.List + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	m, err := h.folders()
	if err != nil {
		return err
	}
	if at, ok := m[s.Name]; ok {
		if _, err := os.Stat(filepath.Join(at, "source.yaml")); errors.Is(err, fs.ErrNotExist) { // never made anew here: an empty mount point looks the same
			if err := attached(at); err != nil {
				return fmt.Errorf("%s is declared already, in %s, and %w. Nothing was changed. Attach it", s.Name, at, err)
			}
			if there, _ := os.ReadDir(filepath.Join(at, "arrivals")); len(there) > 0 {
				return fmt.Errorf("%s is declared already, in %s. What it holds is there, but its source.yaml is gone. Nothing was changed. Write that file again: it is the text of \"declaration\" in the newest arrivals/*/record.json that has one", s.Name, at)
			}
			return fmt.Errorf("%s is declared already, in %s, and nothing is there now. Nothing was changed. To go on: %s", s.Name, at, h.lostText(s.Name, at))
		}
		return fmt.Errorf("%s is declared already. Nothing was changed. Its declaration is edited by hand: %s", s.Name, filepath.Join(at, "source.yaml"))
	}
	if old, err := readSource(folder); err == nil && old.Name != s.Name {
		return fmt.Errorf("%s already belongs to %s", folder, old.Name)
	} else if err == nil {
		return errors.Join(h.addToList(m, s.Name, folder), ErrBack)
	}
	if left, err := os.ReadDir(folder); err == nil && len(left) > 0 {
		return fmt.Errorf("%s is not empty; a source needs a folder of its own", folder)
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	b, err := yaml.Marshal(s)
	if err != nil {
		return err
	}
	if err := writeNew(filepath.Join(folder, "source.yaml"), b, 0o600); err != nil {
		return err
	}
	return h.addToList(m, s.Name, folder)
}

func (h *Home) addToList(m map[string]string, name, folder string) error {
	m[name] = folder
	// A source kept elsewhere leaves a link under the root, so that a line lost from the list is noticed.
	if link := filepath.Join(h.Root, name); link != folder {
		if err := os.MkdirAll(h.Root, 0o700); err != nil {
			return err
		}
		if err := os.Symlink(folder, link); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	b, err := yaml.Marshal(m)
	if err != nil {
		return err
	}
	list := h.List
	if real, err := filepath.EvalSymlinks(list); err == nil {
		list = real
	}
	tmp := fmt.Sprintf("%s.%d", list, os.Getpid())
	if err := writeNew(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, list)
}

// unlisted gives folders under the default root that hold a source nobody will check.
func (h *Home) unlisted() (names []string) {
	m, err := h.folders()
	if err != nil {
		return nil
	}
	in := map[string]bool{}
	for _, f := range m {
		in[resolved(f)] = true
	}
	found, _ := filepath.Glob(filepath.Join(h.Root, "*", "source.yaml"))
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

func writeFrom(path string, from io.Reader, mode fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, from)
	return errors.Join(err, f.Sync(), f.Close())
}
