package store

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"gopkg.in/yaml.v3"
)

// A project can carry its own source: a folder .keep in it, with config.yaml in place of source.yaml. It goes where the
// project goes, so two computers may store into it at the same time, and what one of them stored may be here only in part.

const (
	projectFolder = ".keep"
	projectFile   = "config.yaml"
	sourceFile    = "source.yaml"
)

// Large says where the bytes of a file go that is too large to go with the project.
type Large struct {
	Over string `yaml:"over"`
	At   string `yaml:"at"`
}

// InProject says that the source is the .keep of a project.
func (s *Source) InProject() bool { return s.project }

func isProject(folder string) bool { return filepath.Base(folder) == projectFolder }

func declarationOf(folder string) string {
	if isProject(folder) {
		return filepath.Join(folder, projectFile)
	}
	return filepath.Join(folder, sourceFile)
}

// settle fills in what a project need not say, and refuses what belongs to the other kind of declaration.
func (s *Source) settle() error {
	if s.project = isProject(s.Folder); !s.project {
		if len(s.Was) > 0 || s.Large != nil || s.Closed != "" {
			return errors.New("was, large and closed belong into the .keep/config.yaml of a project")
		}
		if s.Stays != "" && s.Stays != "here" && s.Stays != "only-here" {
			return fmt.Errorf("stays can only be here or only-here, and not %q", s.Stays)
		}
		return nil
	}
	s.Kind, s.Every, s.Zone = cmp.Or(s.Kind, Files), cmp.Or(s.Every, "none"), cmp.Or(s.Zone, localZone())
	if s.Kind != Files {
		return errors.New("a project keeps files; rows, such as chats, belong into a source outside of it")
	}
	if s.Stays != "" {
		return errors.New("stays belongs to a source that is in no project")
	}
	for _, w := range s.Was {
		if source, under, ok := strings.Cut(w, "/"); !ok || !nameRule.MatchString(source) || under == "" || cleanName(under) != under {
			return fmt.Errorf("was: %q should be the source and the folder it had there before, such as notes/trips", w)
		}
	}
	if s.Large != nil {
		if _, err := parseSize(s.Large.Over); err != nil {
			return fmt.Errorf("large: over: %w", err)
		}
		s.Large.At = homely(s.Large.At, s.Folder)
	}
	return nil
}

func parseSize(text string) (int64, error) {
	for i, unit := range []string{"MB", "GB"} {
		if n, ok := strings.CutSuffix(strings.TrimSpace(text), unit); ok {
			if v, err := strconv.ParseInt(strings.TrimSpace(n), 10, 32); err == nil && v > 0 {
				return v * []int64{1e6, 1e9}[i], nil
			}
		}
	}
	return 0, fmt.Errorf("%q should look like 50MB or 2GB", text)
}

// homely makes a path whole: ~ is this computer's, and one that is not whole starts from the folder of the file it is written in.
func homely(p, from string) string {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[1:])
	}
	if p != "" && !filepath.IsAbs(p) {
		return filepath.Join(from, p)
	}
	return p
}

// tilde writes a path so that it holds on another computer too.
func tilde(p string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rest, ok := strings.CutPrefix(p, home+"/"); ok {
			return "~/" + rest
		}
	}
	return p
}

const lookIn = "look-in" // in the list of sources: folders below which every .keep is looked for

// Every computer counts its arrivals by itself, behind four digits of its own: 4170000012 is the 12th of computer 4170. So
// two of them never write to one place, and a missing number still shows.
//
// 1000 is no computer: behind it stands what was moved into the project from another source, in the order it had there.
const (
	perComputer = 1_000_000
	movedIn     = 1000
)

func (s *Source) computer(arrival int) int {
	if !s.project {
		return 0
	}
	return arrival / perComputer
}

// The number of this computer stands beside the list of sources, one line for each machine: its number, what tells it from
// another one that happens to have the same number, and its hardware as a hash. That folder may go with somebody to a second
// machine, by a copy, a sync or a repository, and there the line of the first one says nothing.
func (h *Home) computerFile() string { return filepath.Join(filepath.Dir(h.List), "computer") }

// Outside is the folder for the large files of a project on this computer, or "".
func (s *Source) Outside() string {
	if s.Large == nil || s.Large.At == elsewhere {
		return ""
	}
	return s.Large.At
}

// Hardware names this machine, and is another on a copy of it; "" when it cannot be read.
var Hardware = hardware

func machine() string {
	id := Hardware()
	if id == "" {
		return "-"
	}
	return hash([]byte("keep computer " + id))[:16]
}

// computer gives the number and the id of this one, or 0 when it never stored into a project, and the lines of the others.
func (h *Home) computer() (n int, id string, others []string) {
	b, _ := os.ReadFile(h.computerFile())
	me := machine()
	for _, l := range strings.Split(string(b), "\n") {
		f := strings.Fields(l)
		if len(f) != 3 || f[2] != me {
			if len(f) > 0 {
				others = append(others, l)
			}
		} else if v, err := strconv.Atoi(f[0]); err == nil && v > 1000 && v <= 9999 {
			n, id = v, f[1]
		}
	}
	return n, id, others
}

// becomes gives this computer a number, one that nobody has used in this project. When another computer turns out to have
// the same one, this one takes a new number; what it stored before stays under the old.
func (h *Home) becomes(s *Source, dry bool) error {
	if !s.project {
		return nil
	}
	lasts := s.lasts()
	var others []string
	if s.own, s.id, others = h.computer(); s.own > 0 && (lasts[s.own].number == 0 || lasts[s.own].id == s.id) {
		return nil
	}
	used := map[int]bool{s.own: true}
	for n := range lasts {
		used[n] = true
	}
	for _, l := range others {
		n, _ := strconv.Atoi(strings.Fields(l)[0])
		used[n] = true
	}
	there, _ := os.ReadDir(s.arrivalsDir())
	for _, e := range there {
		n, _ := strconv.Atoi(e.Name())
		used[s.computer(n)] = true
	}
	n := 0
	for used[n] || n == 0 {
		n = 1001 + rand.IntN(8999)
	}
	id := fmt.Sprintf("%016x", rand.Uint64())
	if dry {
		s.own, s.id = n, id
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(h.List), 0o700); err != nil {
		return err
	}
	unlock, err := lock(h.List + ".lock")
	if err != nil {
		return err
	}
	defer unlock()
	now, its, others := h.computer()
	if now != s.own && !used[now] { // another keep was quicker
		s.own, s.id = now, its
		return nil
	}
	lines := append(others, fmt.Sprintf("%d %s %s", n, id, machine()))
	tmp := h.computerFile() + ".new"
	os.Remove(tmp)
	if err := errors.Join(writeNew(tmp, []byte(strings.Join(lines, "\n")+"\n"), 0o600), os.Rename(tmp, h.computerFile())); err != nil {
		return err
	}
	s.own, s.id = n, id
	return nil
}

type last struct {
	number int
	sum    string
	id     string    // of the computer
	at     time.Time // when that file was written
}

func readLastFile(p string) (l last, ok bool) {
	b, err := os.ReadFile(p)
	if err != nil {
		return l, false
	}
	_, _ = fmt.Sscanf(string(b), "%d %s %s", &l.number, &l.sum, &l.id)
	if i, err := os.Stat(p); err == nil {
		l.at = i.ModTime()
	}
	return l, true
}

// lasts gives the newest arrival that each computer vouches for.
func (s *Source) lasts() map[int]last {
	out := map[int]last{}
	if !s.project {
		return out
	}
	found, _ := filepath.Glob(filepath.Join(s.Folder, ".last-*"))
	for _, f := range found {
		n, err := strconv.Atoi(strings.TrimPrefix(filepath.Base(f), ".last-"))
		if l, ok := readLastFile(f); ok && err == nil && l.number/perComputer == n {
			if n == movedIn && len(l.sum) != 64 { // cut off or made by hand: the number still counts
				l.sum = ""
			}
			out[n] = l
		}
	}
	return out
}

// tops gives, for each computer, the highest number there is or should be.
func (s *Source) tops(all []*arrival) map[int]int {
	out := map[int]int{s.own: max(s.lastNumber, s.own*perComputer)}
	for n, l := range s.others {
		out[n] = l.number
	}
	for _, a := range all {
		n := s.computer(a.Arrival)
		out[n] = max(out[n], a.Arrival)
		for _, seen := range a.After { // it was there when this was stored
			if c := s.computer(seen); c > 0 && c <= 9999 {
				out[c] = max(out[c], seen)
			}
		}
	}
	return out
}

// haveSeen gives the newest arrival of every other computer that is here whole. Whoever stored it had stored those before it,
// so they need not be named.
func (s *Source) haveSeen(all []*arrival) (out []int) {
	if !s.project {
		return nil
	}
	done := map[int]bool{s.own: true}
	for _, a := range slices.Backward(all) {
		if c := s.computer(a.Arrival); !done[c] && a.whole() {
			done[c] = true
			out = append(out, a.Arrival)
		}
	}
	slices.Sort(out)
	return out
}

func (a *arrival) whole() bool {
	if a.raw == nil || hash(formatSums(a.sums)) != a.Sums {
		return false
	}
	for rel := range a.sums {
		if _, err := os.Lstat(filepath.Join(a.dir, filepath.FromSlash(rel))); err != nil {
			return false
		}
	}
	return true
}

// byTime puts the arrivals of several computers in one order. Each comes after all that had been seen when it was stored: the
// earlier ones of its own computer, and what `after` names, with everything before that. Only where neither saw the other does
// the clock decide, then the number. A clock that was ahead gives itself away by what was stored later, so an arrival counts as
// no newer than anything that comes after it; the clock of a void one counts for nothing. Records that contradict each other,
// which only a hand can make them do, still give one order: by the clock, and those of one computer as it counted them.
func byTime(all []*arrival) {
	slices.SortFunc(all, func(a, b *arrival) int { return a.Arrival - b.Arrival })
	of, clock := map[int][]*arrival{}, map[*arrival]time.Time{}
	for _, a := range all {
		of[a.Arrival/perComputer] = append(of[a.Arrival/perComputer], a)
		if !a.void {
			clock[a] = a.Put
		}
	}
	computers := slices.Sorted(maps.Keys(of))
	merged := func() (out []*arrival) {
		next := map[int]int{}
		for range all {
			var best *arrival
			free := false
			for _, c := range computers {
				if next[c] == len(of[c]) {
					continue
				}
				a := of[c][next[c]]
				waits := slices.ContainsFunc(a.After, func(n int) bool {
					o := n / perComputer
					return o != c && next[o] < len(of[o]) && of[o][next[o]].Arrival <= n
				})
				if best == nil || !waits && !free || waits != free && clock[a].Before(clock[best]) {
					best, free = a, !waits
				}
			}
			next[best.Arrival/perComputer]++
			out = append(out, best)
		}
		return out
	}
	for _, a := range slices.Backward(merged()) {
		for _, n := range append(slices.Clone(a.After), a.Arrival-1) {
			o := of[n/perComputer]
			i, found := slices.BinarySearchFunc(o, n, func(x *arrival, n int) int { return x.Arrival - n })
			if found {
				i++
			}
			if i == 0 || o[i-1].Arrival >= a.Arrival && n/perComputer == a.Arrival/perComputer {
				continue
			}
			if p := o[i-1]; !clock[a].IsZero() && (clock[p].IsZero() || clock[a].Before(clock[p])) {
				clock[p] = clock[a]
			}
		}
	}
	for _, a := range all {
		if clock[a].IsZero() {
			clock[a] = a.Put
		}
	}
	copy(all, merged())
}

const underway = 24 * time.Hour // so long what another computer stored may take to be here whole

func (s *Source) young(t time.Time) bool { return s.at.Sub(t) < underway }

// halfHere says of an arrival of another computer that not all of it has come yet, and that it is too early to call it lost.
func (s *Source) halfHere(a *arrival, bad bool) bool {
	if c := s.computer(a.Arrival); !s.project || c == s.own || c == movedIn { // those were put here on one computer, at once
		return false
	}
	out := map[string]bool{}
	for _, m := range a.Set {
		out[m.At] = m.Outside
	}
	for rel := range a.sums {
		if out[number(a.Arrival)+"/"+rel] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(a.dir, filepath.FromSlash(rel))); err != nil {
			bad = true
			break
		}
	}
	i, err := os.Stat(a.dir)
	return bad && err == nil && s.young(i.ModTime())
}

// incoming is where an arrival is built. For a project that is outside of it, or half an arrival would be copied to the
// other computers; but it has to be on the same disk, to be moved into place at once.
func (h *Home) incoming(s *Source) string {
	in := filepath.Join(s.Folder, ".incoming")
	if !s.project || os.MkdirAll(h.State, 0o700) != nil {
		return in
	}
	disk := func(p string) any {
		if i, err := os.Stat(p); err == nil {
			if t, ok := i.Sys().(*syscall.Stat_t); ok {
				return t.Dev
			}
		}
		return p
	}
	if disk(h.State) != disk(s.Folder) {
		return in
	}
	return filepath.Join(h.State, "incoming-"+hash([]byte(resolved(s.Folder)))[:12])
}

// enter fills in what depends on this computer and on now.
func (h *Home) enter(s *Source) {
	s.at, s.stage = h.Now(), h.incoming(s)
	if s.project {
		s.own, s.id, _ = h.computer()
		if _, _, large, err := h.whole(); err == nil && s.Large != nil {
			s.Large.At = cmp.Or(large[s.Name], s.Large.At, elsewhere)
		} else if err == nil {
			s.apart = large[s.Name] == elsewhere
		}
	}
}

// belongs says that keep itself has a file or folder of that name in the folder of a source.
func (s *Source) belongs(name string) bool {
	switch name {
	case "arrivals", ".lock", ".incoming", filepath.Base(s.yaml()):
		return true
	case ".last":
		return !s.project
	case ".gitignore", "README.md":
		return s.project
	}
	n, ok := strings.CutPrefix(name, ".last-")
	_, err := strconv.ParseUint(n, 10, 16)
	return ok && s.project && err == nil
}

const gitRules = `# written by keep: the originals stay out of git, the rules and the hashes go in
*
!/.gitignore
!/config.yaml
!/README.md
!/arrivals/
!/arrivals/*/
!/arrivals/*/SHA256SUMS
`

const projectReadme = `# What is in here

Originals that this project rests on, each kept byte for byte, with where it came from.
A line such as ` + "`keep:%s/FOLDER/page.html sha256:0123456789abcdef`" + ` in a text cites one of them.

- ` + "`config.yaml`" + `: the rules, edited by hand
- ` + "`arrivals/NUMBER/files/`" + `: the originals. Each arrival is one hand-over; the first four digits of NUMBER are the computer
- ` + "`arrivals/NUMBER/record.json`" + `: when, by whom, from where, and which command printed it
- ` + "`arrivals/NUMBER/SHA256SUMS`" + `: ` + "`cd arrivals/NUMBER && shasum -a 256 -c SHA256SUMS`" + ` proves that they are whole

A NUMBER that begins with 1000 is of no computer: that arrival was moved in from another source.
To find what one task rests on: ` + "`keep latest %s TASK/`" + `. Without the program: ` + "`ls -d arrivals/*/files/TASK`" + `;
a file whose bytes were here already is not there twice, but ` + "`grep -l TASK/ arrivals/*/record.json`" + ` finds it.
` + "`.lock`" + ` lets one hand-over wait for another, and ` + "`.last-*`" + ` note the newest arrival of each computer by its four digits, so
that a deleted one is missed; git ignores both, leave them.

Git holds the rules and the hashes, not the originals, nor ` + "`record.json`" + ` (command lines, addresses). Change and delete nothing below ` + "`arrivals/`" + `.
` + "`git clean -x`" + ` would delete the originals, because git ignores them. Before ` + "`.gitignore`" + ` here is in git, so does ` + "`git clean -fd`" + `, run twice.
With the program (https://github.com/gh-xj/keep): ` + "`keep latest %s`" + ` lists what there is, ` + "`keep check %s`" + ` says what is missing.
`

// furnish writes what a project folder needs besides its rules: what git may hold, and what this is.
func (h *Home) furnish(s *Source) error {
	h.enter(s)
	for name, text := range map[string]string{".gitignore": gitRules, "README.md": fmt.Sprintf(projectReadme, s.Name, s.Name, s.Name, s.Name)} {
		p := filepath.Join(s.Folder, name)
		if b, err := os.ReadFile(p); err == nil && (name != ".gitignore" || string(b) == text) {
			continue
		}
		tmp := p + ".new"
		os.Remove(tmp)
		if err := errors.Join(writeNew(tmp, []byte(text), 0o644), os.Rename(tmp, p)); err != nil {
			return err
		}
	}
	return s.relink()
}

// ignore writes the rules for git where a project that is not on the list has none, as after a clone. Without them git would
// hold its originals, and nothing could be stored.
func (h *Home) ignore(s *Source) error {
	p := filepath.Join(s.Folder, ".gitignore")
	if _, err := os.Lstat(p); !s.project || h.listed(s.Name) || !notThere(err) {
		return nil
	}
	tmp := fmt.Sprintf("%s.%d", p, os.Getpid())
	return errors.Join(writeNew(tmp, []byte(gitRules), 0o644), os.Rename(tmp, p))
}

func (s *Source) projectText() ([]byte, error) {
	b, err := yaml.Marshal(struct {
		Name, What, Who, Zone string
	}{s.Name, s.What, s.Who, s.Zone})
	return append([]byte("# The rules of this folder, edited by hand. https://github.com/gh-xj/keep\n"), append(b, `# was: [notes/trips]     the source and the folder this had before; old citations and commands go on working
# large: {over: 50MB, at: /Volumes/disk/keep/`+s.Name+`}     larger files go there, and a link stays here
# closed: WHY            nothing may be stored here
`...)...), err
}

// Loose is a .keep that is not in the list of sources, or a place where nobody could look for one.
type Loose struct {
	Folder string
	Name   string
	Err    error
	Stray  int // arrivals in the .keep of a linked work tree, where git worktree remove deletes them
}

var literal = strings.NewReplacer("\\", "\\\\", "*", "\\*", "?", "\\?", "[", "\\[") // a path inside a pattern

// loose looks for every .keep below the folders of look-in that the list does not have.
func (h *Home) loose() (out []Loose) {
	m, below, err := h.list()
	if err != nil {
		return nil
	}
	in := map[string]bool{}
	for _, f := range m {
		in[h.standsAt(f)] = true
	}
	for _, top := range below {
		_ = filepath.WalkDir(resolved(top), func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				out = append(out, Loose{Folder: p, Err: err})
				return nil
			}
			if !d.IsDir() {
				return nil
			}
			switch d.Name() {
			case ".git", "node_modules":
				return fs.SkipDir
			case projectFolder:
				_, err := os.Stat(filepath.Join(p, projectFile))
				x := Loose{Folder: p, Name: filepath.Base(filepath.Dir(p))}
				if top, _, bad := h.linked(p); bad != nil || top != "" { // only the one of the main checkout counts, but an earlier build stored here
					records, _ := filepath.Glob(filepath.Join(literal.Replace(p), "arrivals", "*", "record.json"))
					if x.Stray = len(records); x.Stray > 0 {
						out = append(out, x)
					}
					return fs.SkipDir
				}
				if notThere(err) && !in[resolved(p)] {
					out = append(out, Loose{Folder: p, Err: fmt.Errorf("%s %w", p, errHalf)})
				}
				if err == nil && !in[resolved(p)] {
					if s, err := readSource(p); err == nil {
						x.Name = s.Name
					}
					out = append(out, x)
				}
				return fs.SkipDir
			}
			return nil
		})
	}
	return out
}

// OffList says where below look-in a project of this name is that the list does not have, and how to put it there.
func (h *Home) OffList(name string) (out []string) {
	for _, l := range h.loose() {
		if l.Err == nil && l.Stray == 0 && l.Name == name {
			out = append(out, fmt.Sprintf("there is a project of that name in %s, which is not on the list. To put it there: cd %s && keep declare --here", l.Folder, ShellWord(filepath.Dir(l.Folder))))
		}
	}
	if len(out) == 0 && slices.Contains(h.unlisted(), name) {
		out = append(out, "it was on the list, and is not any more; "+h.putBack(name))
	}
	return out
}

// putBack gives what puts a source on the list again that is still there below the root, itself or as a link.
func (h *Home) putBack(name string) string {
	folder := resolved(filepath.Join(h.Root, name))
	if isProject(folder) {
		return "to put it there: cd " + ShellWord(filepath.Dir(folder)) + " && keep declare --here"
	}
	line, _ := yaml.Marshal(map[string]string{name: folder})
	return fmt.Sprintf("to put it back, add this line to %s: %s", h.List, strings.TrimSpace(string(line)))
}

const tooCommon = 64 // bytes; as few as that are alike by chance

// staysOut refuses what belongs to a source that must not go into any project: its files, and anything with the same bytes.
// A source whose declaration cannot be read may be one of those, so it is compared as if it were; a project never is one. Where
// there is nothing to compare with, that is no reason to lose what came in: it is stored, and Unasked says so, in its record too.
func (h *Home) staysOut(r *Record, in []input) error {
	var script *Script
	if r.Run != nil {
		script = r.Run.Script
	}
	if len(in) == 0 && script == nil {
		return nil
	}
	folders, err := h.folders()
	if err != nil {
		return fmt.Errorf("%w. %s", err, nothingStored)
	}
	for _, n := range slices.Sorted(maps.Keys(folders)) {
		s, broken := h.mayStay(n, folders[n])
		if s == nil {
			continue
		}
		no := func(what string) error {
			if broken != nil {
				return ErrUnreached{fmt.Errorf("%s is of %s, which cannot be read, so nobody can say whether it may leave this computer: %s. Mend that first: keep check %s. %s", what, n, reason(broken), n, nothingStored)}
			}
			return fmt.Errorf("%s is of %s, which stays on this computer (stays in %s) and goes into no project. Cite it from there. %s", what, n, s.yaml(), nothingStored)
		}
		for _, i := range in {
			if within(i.from, s.Folder) {
				return no(i.String())
			}
		}
		if script != nil && within(script.Origin, s.Folder) {
			return no(script.Origin)
		}
		all, unread := s.hashes(broken)
		has := sumsIn(all)
		for _, m := range r.Set {
			if m.Bytes >= tooCommon && has[m.SHA256] {
				return no(m.Path)
			}
		}
		if script != nil && script.Bytes >= tooCommon && has[script.SHA256] {
			return no(script.Origin)
		}
		if s.Kind == Rows {
			from, err := s.saidIn(all, in)
			if from != "" {
				return no("a line of " + from)
			}
			unread = cmp.Or(unread, err)
		}
		if unread != nil {
			r.Unasked = append(r.Unasked, Unasked{n, reason(unread), mayBeRows(in)})
		}
	}
	return nil
}

// mayStay opens a source whose files may have to stay in it, and gives nil for any other. With a declaration that cannot be
// read, which is broken, nobody knows, so it is one.
func (h *Home) mayStay(name, folder string) (s *Source, broken error) {
	if isProject(folder) {
		return nil, nil
	}
	if s, broken = h.Open(name); broken != nil {
		s = &Source{Name: name, Folder: folder, Loc: time.Local}
		h.enter(s)
	} else if s.Stays == "" {
		return nil, nil
	}
	return s, broken
}

func sumsIn(all []*arrival) map[string]bool {
	has := map[string]bool{}
	for _, a := range all {
		for _, sum := range a.sums {
			has[sum] = true
		}
		for _, m := range a.Set {
			has[m.SHA256] = true
		}
	}
	return has
}

// mayBeRows says that a line of these files is a JSON object, or that nobody can tell.
func mayBeRows(in []input) (yes bool) {
	for _, i := range in {
		if err := eachLine(i.from, func(l []byte) { yes = yes || l[0] == '{' && json.Valid(l) }); err != nil || yes {
			return true
		}
	}
	return false
}

// Unasked is a source that may have the same bytes and must keep them to itself, and why nobody could look.
type Unasked struct {
	Source string `json:"source"`
	Why    string `json:"why"`
	Rows   bool   `json:"rows,omitempty"` // something handed over may be rows; whether that source has them, hashes cannot say later
}

// checkUnasked compares what was stored when a source could not be read, as soon as it can be: by the hashes that are there. What
// is still not compared is one note for each source. What turns out to be of such a source is a problem, until void or
// explained speaks of that arrival; then it is a note, for whoever shares the project.
func (h *Home) checkUnasked(s *Source, r *Report, all []*arrival) {
	type one struct {
		*arrival
		rows bool
	}
	by := map[string][]one{}
	for _, a := range all {
		for _, x := range a.Unasked {
			by[x.Source] = append(by[x.Source], one{a, x.Rows})
		}
	}
	if len(by) == 0 {
		return
	}
	r.Early = true // the answer changes with another source, and nothing in this folder shows that
	folders, unlisted := h.folders()
	for _, n := range slices.Sorted(maps.Keys(by)) {
		why, has, rows := "", map[string]bool{}, false
		var its *Source
		var broken error
		var since time.Time
		if folder := folders[n]; unlisted != nil {
			why = reason(unlisted)
		} else if folder == "" || isProject(folder) {
			why = "it is not in the list of sources any more"
		} else {
			if its, broken = h.mayStay(n, folder); its != nil {
				kept, unread := its.hashes(broken)
				since = firstPut(kept)
				if has, rows = sumsIn(kept), its.Kind == Rows; unread != nil {
					why = reason(unread)
				}
			} else if open, err := h.Open(n); err != nil {
				why = reason(err)
			} else { // nothing of it has to stay, if it is the one that was meant
				kept, _ := open.hashes(nil)
				since = firstPut(kept)
			}
		}
		open := map[string][]int{}
		for _, a := range by[n] {
			settled, still := a.void || s.explains(a.Arrival), why
			if s.computer(a.Arrival) != s.own { // a source of that name may be another one here
				still = "stored on another computer, which alone can compare them"
			} else if found := a.among(has); len(found) > 0 && broken == nil {
				s.belongsElsewhere(r, a.arrival, its, found)
				continue
			} else if len(found) > 0 {
				still = "it has the same bytes, and nobody can say whether they may be here, because its declaration cannot be read: " + reason(broken)
			} else if still == "" && (since.IsZero() || since.After(a.Put)) { // declared again, or another one: nothing was compared
				still = "what is called " + n + " now has nothing from before these were stored, so it may be another source"
			} else if still == "" && rows && a.rows {
				still = "it can be read, but check does not compare rows: hand a copy of the files over again with --dry-run, which does"
			}
			if still != "" && !settled {
				open[still] = append(open[still], a.Arrival)
			}
		}
		var parts []string
		first := 0
		for _, still := range slices.Sorted(maps.Keys(open)) {
			parts = append(parts, fmt.Sprintf("%s: arrivals %s", still, inRuns(open[still])))
			first = cmp.Or(first, open[still][0])
		}
		if len(parts) > 0 {
			r.note("stored without being compared with %s, which may hold what must stay out of a project (%s). check compares them as soon as it can. When you have made sure yourself, add a line for each under explained: in %s:  - {arrival: %d, why: ...}", n, strings.Join(parts, "; "), s.yaml(), first)
		}
	}
}

// firstPut gives the time when the first of these was stored, zero when nobody knows.
func firstPut(all []*arrival) (first time.Time) {
	for _, a := range all {
		if !a.Put.IsZero() && (first.IsZero() || a.Put.Before(first)) {
			first = a.Put
		}
	}
	return first
}

// among gives the files of an arrival, the script of its command too, of which these are the hashes.
func (a *arrival) among(has map[string]bool) (found []Member) {
	set := a.Set
	if a.Run != nil && a.Run.Script != nil && a.Run.Script.At != "" {
		x := a.Run.Script
		set = append(set[:len(set):len(set)], Member{Path: x.Path, At: x.At, SHA256: x.SHA256, Bytes: x.Bytes})
	}
	for _, m := range set {
		if m.Bytes >= tooCommon && has[m.SHA256] {
			found = append(found, m)
		}
	}
	return found
}

// belongsElsewhere says that files of an arrival are of a source that keeps them to itself.
func (s *Source) belongsElsewhere(r *Report, a *arrival, its *Source, found []Member) {
	what := found[0].Path
	if n := len(found) - 1; n > 0 {
		what += fmt.Sprintf(" and %d more", n)
	}
	text := fmt.Sprintf("arrival %d has files of %s, which stays on this computer (stays in %s) and could not be read then: %s", a.Arrival, its.Name, its.yaml(), what)
	at := s.kept(found[0].At)
	if a.void {
		if slices.ContainsFunc(found, func(m Member) bool { _, err := os.Lstat(s.kept(m.At)); return err == nil }) {
			r.note("%s. It is void, and its files are still there: leave them out when you share the project, such as %s", text, at)
		}
		return
	}
	if i := slices.IndexFunc(s.Explained, func(e Explained) bool { return e.Arrival == a.Arrival }); i >= 0 {
		r.note("%s. Explained: %s", text, s.Explained[i].Why)
		return
	}
	p := r.add(Marked, "%s", text)
	p.Arrival, p.Count = a.Arrival, len(found)
	line := fmt.Sprintf("- {arrival: %d, why: ...}", a.Arrival)
	r.Hints = append(r.Hints, fmt.Sprintf("if arrival %d may be in this project after all, add under explained: in %s:  %s   If not, add that line under void:, put any other files of it again, and cite this from %s. Void deletes nothing: leave %s out when you share the project", a.Arrival, s.yaml(), line, its.Name, at))
}

// inRuns writes arrival numbers in order, three or more that follow each other as the first and the last.
func inRuns(all []int) string {
	all = slices.Compact(slices.Sorted(slices.Values(all)))
	var out []string
	for i := 0; i < len(all); {
		j := i
		for j+1 < len(all) && all[j+1] == all[j]+1 {
			j++
		}
		if j < i+2 {
			j = i
			out = append(out, number(all[i]))
		} else {
			out = append(out, number(all[i])+" to "+number(all[j]))
		}
		i = j + 1
	}
	return strings.Join(out, ", ")
}

// hashes gives every arrival of a source of which the hashes can still be read, and why that may not be all. Without a
// declaration the records say how its rows are read.
func (s *Source) hashes(broken error) (all []*arrival, unread error) {
	all, bad, err := s.load()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(s.arrivalsDir()); err != nil && broken != nil {
		return nil, broken
	}
	lost, _ := s.missing(all)
	if len(lost) > 0 || slices.ContainsFunc(bad, func(p problem) bool { return p.arrival > 0 }) {
		unread = errors.New("some of its arrivals are lost or damaged")
	}
	for _, a := range s.clouded {
		if a.part {
			unread = errors.New("some of its records are " + cloudOnly)
		}
	}
	all = append(all, s.clouded...)
	for _, a := range all {
		if a.raw == nil && len(a.sums) == 0 { // the list is there all the same
			b, _ := os.ReadFile(filepath.Join(a.dir, "SHA256SUMS"))
			a.sums = parseSums(b)
		}
		if d := a.Declared; broken != nil && d.Kind != "" {
			s.Kind, s.ID, s.Time, s.Loc = d.Kind, d.ID, d.Time, a.zone(s)
		}
	}
	if broken != nil && s.Kind == "" { // whether there are rows, or anything at all, nobody can say
		unread = cmp.Or(unread, broken)
	}
	return all, unread
}

// within says that a file is in a folder, on a disk that takes either case too.
func within(file, folder string) bool {
	top, err := os.Stat(folder)
	if err != nil || file == "" {
		return false
	}
	for d := resolved(file); ; d = filepath.Dir(d) {
		if i, err := os.Stat(d); err == nil && os.SameFile(i, top) {
			return true
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
}

// saidIn gives the first file that holds a row of this source, whole. What was changed on the way cannot be known again. The
// rows are only read when there is something that looks like one.
func (s *Source) saidIn(all []*arrival, in []input) (from string, unread error) {
	rows := map[string]string{}
	for _, i := range in {
		if err := eachLine(i.from, func(l []byte) {
			if l[0] == '{' && parseRow(l, s.Loc, s.declared()).whole {
				rows[hash(l)] = i.String()
			}
		}); err != nil {
			return "", err
		}
	}
	if len(rows) == 0 {
		return "", nil
	}
	for _, a := range all {
		for rel := range a.sums {
			if !strings.HasSuffix(rel, rowsExt) {
				continue
			}
			b, err := a.readKept(rel)
			if err != nil { // the others are looked at all the same
				unread = err
				continue
			}
			for _, l := range bytes.Split(b, []byte{'\n'}) {
				if from := rows[hash(bytes.TrimSpace(l))]; from != "" {
					return from, nil
				}
			}
		}
	}
	return "", unread
}

// eachLine gives the lines of a file that are not blank, without those of more than 16 MB: no row is as long as that.
func eachLine(file string, do func([]byte)) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	r, long := bufio.NewReaderSize(f, 16<<20), false
	for {
		l, err := r.ReadSlice('\n')
		if full := errors.Is(err, bufio.ErrBufferFull); full || long {
			long = full
		} else if l = bytes.TrimSpace(l); len(l) > 0 {
			do(l)
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
	}
}

// elsewhere is said of large files that are on a disk of another computer.
const elsewhere = "none"

const passes = 31 // days for which not being able to read a file is nobody's fault

const cloudOnly = "only in the cloud"

// OnlyInCloud says that the bytes of a file are not on this computer; to read them is to fetch them.
var OnlyInCloud = inCloud

func (s *Source) onlyCloud(p string) bool {
	i, err := os.Stat(p)
	return err == nil && OnlyInCloud(i)
}

// kept gives the file that holds what is kept at a place, such as 000012/files/a.txt. The rules say where a large file of a
// project is, not the link that stands in its place.
func (s *Source) kept(at string) string {
	if s.outside[at] && s.Large != nil && s.Large.At != elsewhere {
		return filepath.Join(s.Large.At, "arrivals", filepath.FromSlash(at))
	}
	return filepath.Join(s.arrivalsDir(), filepath.FromSlash(at))
}

// away gives the reason why a kept file cannot be read now although it is not lost, or "".
func (s *Source) away(at string) string {
	if s.outside[at] {
		if s.Large == nil && !s.apart {
			return "no large: line says where"
		}
		if s.Large == nil || s.Large.At == elsewhere {
			return "on a disk of another computer"
		}
		if _, err := os.Stat(s.Large.At); err != nil && (attached(s.Large.At) != nil || !notThere(err)) {
			return "the disk is not attached"
		}
	}
	if i, err := os.Stat(s.kept(at)); err == nil && OnlyInCloud(i) {
		return cloudOnly
	}
	return ""
}

// asFound gives the hash of a kept file as it is on the disk, or the one it should have when it cannot be read now.
func (s *Source) asFound(at, want string) string {
	if s.away(at) != "" {
		return want
	}
	sum, _ := hashFile(s.kept(at))
	return sum
}

// relink makes the links to large files again, where the rules say they are.
func (s *Source) relink() error {
	if s.Large == nil || s.Large.At == elsewhere {
		return nil
	}
	if _, _, err := s.load(); err != nil {
		return err
	}
	for at := range s.outside {
		p, to := filepath.Join(s.arrivalsDir(), filepath.FromSlash(at)), s.kept(at)
		if now, err := os.Readlink(p); now == to || err == nil && now == "" {
			continue
		} else if _, there := os.Lstat(p); err != nil && there == nil {
			continue // no link: not ours to replace
		}
		tmp := p + ".new"
		os.Remove(tmp)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o700), os.Symlink(to, tmp), os.Rename(tmp, p)); err != nil {
			return err
		}
	}
	return nil
}

func (r *Report) passes(why string) {
	if r.NotRead++; !slices.Contains(r.Why, why) {
		r.Why = append(r.Why, why)
	}
}

// unreadFor remembers since when each file could not be read, and counts those for which that is too long.
func (h *Home) unreadFor(s *Source, now map[string]bool) (late int, err error) {
	file := filepath.Join(h.State, "unread-"+s.Name)
	b, _ := os.ReadFile(file)
	if len(now) == 0 && len(b) == 0 {
		return 0, nil
	}
	since := map[string]string{}
	for _, l := range strings.Split(string(b), "\n") {
		if day, at, ok := strings.Cut(l, " "); ok {
			since[unescape.Replace(at)] = day
		}
	}
	var out strings.Builder
	for _, at := range slices.Sorted(maps.Keys(now)) {
		if s.outside[at] && (s.Large == nil || s.Large.At == elsewhere) {
			continue // nobody expects it here
		}
		day := cmp.Or(since[at], h.today())
		if day < h.daysAgo(passes) {
			late++
		}
		out.WriteString(day + " " + escape.Replace(at) + "\n")
	}
	if err := os.MkdirAll(h.State, 0o700); err != nil {
		return late, err
	}
	return late, os.WriteFile(file, []byte(out.String()), 0o600)
}

// tooLarge gives the folder outside of the project in which a file is built that is too large for it, or "". A dry run gives
// the same refusals, and builds it where it builds everything.
func (s *Source) tooLarge(from string, r *Record, all []*arrival) (string, error) {
	if !s.project || s.Large == nil {
		return "", nil
	}
	over, _ := parseSize(s.Large.Over)
	i, err := os.Stat(from)
	if err != nil || i.Size() <= over {
		return "", err
	}
	if s.Large.At == elsewhere {
		return "", fmt.Errorf("%s is larger than %s, and nothing says where such files go on this computer: at in %s, or large in %s", filepath.Base(from), s.Large.Over, s.yaml(), "the list of sources")
	}
	if r.outside != "" {
		return r.outside, nil
	}
	if _, err := os.Stat(s.Large.At); err != nil { // never made here: an empty mount point looks the same
		return "", fmt.Errorf("%s is larger than %s and goes to %s, which is not there: attach the disk, or make that folder once", filepath.Base(from), s.Large.Over, s.Large.At)
	}
	if err := s.alone(r, all); err != nil || r.dry {
		return "", err
	}
	stage := s.outStage(r)
	if err := os.RemoveAll(stage); err != nil { // left by a put that was killed
		return "", err
	}
	r.outside = stage
	return stage, nil
}

// alone refuses a folder for large files that something else uses too. Numbers are counted in each project by itself, so
// two in one folder would come to the same one. The name in the file source does not tell all: two projects can have one
// name, on two computers or one after the other.
func (s *Source) alone(r *Record, all []*arrival) error {
	at := s.Large.At
	own := "give " + s.Name + " a folder of its own: at, under large:, in " + s.yaml()
	for _, f := range []string{projectFile, sourceFile} {
		if _, err := os.Stat(filepath.Join(at, f)); !notThere(err) {
			return fmt.Errorf("%s is where a source keeps its own arrivals, not a place for large files; %s", at, own)
		}
	}
	owner := filepath.Join(at, "source")
	b, err := os.ReadFile(owner)
	free := notThere(err)
	if err != nil && !free {
		return err
	}
	if its := strings.TrimSpace(string(b)); err == nil && its == "" {
		return fmt.Errorf("%s is empty, so nobody can say whose large files these are: another put is just writing it, or was killed. Run this again; if it stays empty and the files are those of %s, write that name into it", owner, s.Name)
	} else if err == nil && its != s.Name {
		return fmt.Errorf("%s belongs to the source %s; %s", at, its, own)
	}
	there, err := os.ReadDir(filepath.Join(at, "arrivals"))
	if err != nil && !notThere(err) {
		return err
	}
	known := map[int]bool{}
	for _, a := range slices.Concat(all, s.clouded) {
		known[a.Arrival] = true
	}
	for place := range s.outside {
		n, _ := strconv.Atoi(strings.SplitN(place, "/", 2)[0])
		known[n] = true
	}
	r.killed = s.leftBy(r)
	mine, taken, strange := false, false, 0
	for _, e := range there {
		n, err := strconv.Atoi(e.Name())
		switch {
		case err != nil || r.killed && n == r.Arrival:
		case n == r.Arrival:
			taken = true
		case known[n] || s.coming[n] || s.voided(n):
			mine = true
		default:
			strange = n
		}
	}
	if taken {
		do := "leave them there, and " + own
		if mine { // its other large files are there, and are looked for there
			do = "find out whose they are, and move " + filepath.Join(at, "arrivals", number(r.Arrival)) + " to where it is kept"
		}
		return fmt.Errorf("%s has large files of an arrival %d already, and %s has no record of it. They are of another project of that name, or of a put that was killed, or the record was lost: %s", at, r.Arrival, s.Name, do)
	}
	if strange > 0 && !mine {
		return fmt.Errorf("%s has large files of an arrival %d, and %s knows none of those that are there: they are of another project of that name, or not all of this one is synced yet. Then wait; if not, %s", at, strange, s.Name, own)
	}
	if !free || r.dry {
		return nil
	}
	if err := writeNew(owner, []byte(s.Name+"\n"), 0o600); errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s was taken by another put just now. If that was one of this project, run this again; if not, %s", at, own)
	} else if err != nil {
		return err
	}
	return nil
}

// proof is a file beside the large files of an arrival that is not in place yet: which project puts them there, and after which
// arrival. It is on the same disk as they are, and is there until the arrival is, whatever else happens to this computer.
func (s *Source) proof(r *Record) string {
	return filepath.Join(s.Large.At, ".incoming", number(r.Arrival)+".of")
}

// leftBy says that a put of this project left the large files of this number, and no arrival speaks of them. The folder
// may have moved since; but where the one that is named has such an arrival, they are of that one.
func (s *Source) leftBy(r *Record) bool {
	b, err := os.ReadFile(s.proof(r))
	previous, folder, ok := strings.Cut(strings.TrimSuffix(string(b), "\n"), "\n")
	if err != nil || !ok || previous != r.Previous {
		return false
	}
	_, err = os.Lstat(filepath.Join(folder, "arrivals", number(r.Arrival)))
	return notThere(err)
}

func (s *Source) prove(r *Record) error {
	tmp := s.proof(r) + "-new"
	_ = os.Remove(tmp)
	if err := writeNew(tmp, []byte(r.Previous+"\n"+resolved(s.Folder)+"\n"), 0o600); err != nil {
		return err
	}
	return errors.Join(os.Rename(tmp, s.proof(r)), syncDir(filepath.Dir(tmp)))
}

// outStage has the project in its name, so that no other one clears it away.
func (s *Source) outStage(r *Record) string {
	return filepath.Join(s.Large.At, ".incoming", number(r.Arrival)+"-"+hash([]byte(s.id + resolved(s.Folder)))[:12])
}

// moveOut puts the large files in place, before the arrival that speaks of them.
func (s *Source) moveOut(r *Record) error {
	if !r.large { // or all of them were kept before
		return nil
	}
	to := filepath.Join(s.Large.At, "arrivals", number(r.Arrival))
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	if _, err := os.Lstat(to); err == nil && r.killed { // that put got as far as this; nothing speaks of it
		if err := os.Rename(to, filepath.Join(s.Large.At, fmt.Sprintf("left-%s-%d", number(r.Arrival), time.Now().UnixNano()))); err != nil {
			return err
		}
	}
	if err := filepath.WalkDir(r.outside, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			err = syncDir(p)
		}
		return err
	}); err != nil {
		return err
	}
	if err := s.prove(r); err != nil {
		return err
	}
	if err := os.Rename(r.outside, to); err != nil { // also when another project was quicker: nothing is replaced
		return err
	}
	r.moved = to
	return syncDir(filepath.Dir(to))
}

func (s *Source) clearOut(r *Record) {
	if r.moved != "" { // and the arrival that speaks of them did not get into place
		if os.Rename(r.moved, r.outside) == nil {
			_ = os.Remove(s.proof(r))
		}
	}
	if r.outside != "" {
		_ = os.RemoveAll(r.outside)
	}
}

// notThere says why a kept file is not among those of its arrival: that arrival is on its way, or the file is lost.
func (s *Source) notThere(at string) error {
	from, _, _ := strings.Cut(at, "/")
	if n, _ := strconv.Atoi(from); s.coming[n] {
		return ErrNotHere{fmt.Errorf("its bytes are in arrival %d of another computer, which is not here whole yet", n)}
	}
	return errors.New("a kept file is missing or was changed; run keep check")
}
