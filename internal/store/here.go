package store

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/gh-xj/keep/internal/secret"
)

// Before something is stored somebody has to decide on a source, a folder and a name. Where a list says so once, or a name can
// be worked out, nobody has to. What is worked out is said, and what is not sure is asked for: W-0101 of one repository is
// another matter than W-0101 of the next.

// Here is the project around the current folder: the nearest folder above it that has a .keep.
type Here struct {
	Source string // "" when there is none
	s      *Source
	home   *Home
}

// WhereAmI finds the nearest .keep. Without one everything has to be said. In a work tree without a main checkout only what is
// said, as a source or a folder of a project, and stands on the list can be stored: where one stands does not matter for that.
func (h *Home) WhereAmI(source, under string) (*Here, error) {
	s, err := h.nearest()
	if no := (noKeep{}); errors.As(err, &no) {
		here := &Here{home: h}
		if source == "" || !h.listed(source) {
			source, _, _ = here.whose(path.Clean(under))
		}
		if source != "" && source != no.name && h.listed(source) {
			return here, nil
		}
	}
	if u := (unusable{}); errors.As(err, &u) { // a line to copy comes last, not before the full stop of another sentence
		return nil, ErrUnreached{fmt.Errorf("%w. %s %s", u.error, nothingStored, u.what())}
	}
	if err != nil {
		return nil, ErrUnreached{fmt.Errorf("%w. %s", err, nothingStored)}
	}
	if s == nil {
		return &Here{home: h}, nil
	}
	return &Here{Source: s.Name, s: s, home: h}, nil
}

// HereIs gives the name of the project that the current folder is in, or "".
func (h *Home) HereIs() string {
	if s, err := h.nearest(); err == nil && s != nil {
		return s.Name
	}
	return ""
}

func (h *Home) listed(name string) bool {
	m, _, _ := h.list()
	return m[name] != ""
}

// unusable is the declaration of the project one stands in when it holds nothing, with what to do about it. name is what the list
// calls the project, or "".
type unusable struct {
	error
	name string
	do   []string
}

func (e unusable) Unwrap() error { return e.error }

func (e unusable) what() string {
	if len(e.do) == 1 {
		return "What to do: " + e.do[0]
	}
	return "What to do, one of:\n  " + strings.Join(e.do, "\n  ")
}

func (e unusable) Error() string { return e.error.Error() + ". " + e.what() }

var errHalf = errors.New("has no " + projectFile + ": it has not come here whole yet, or was deleted. What belongs to that project would go to another one")

// nearest gives the .keep of the project that the current folder is in, or nil.
func (h *Home) nearest() (*Source, error) {
	at, err := os.Getwd()
	if err == nil {
		at, err = filepath.EvalSymlinks(at)
	}
	if err != nil {
		return nil, nil // that folder is gone
	}
	var unsure error // there may be a nearer one, in a main checkout that nobody can find
	for d := at; ; d = filepath.Dir(d) {
		folder := filepath.Join(d, projectFolder)
		keep, err := h.lasting(folder)
		var no noKeep
		if _, none := os.Stat(declarationOf(folder)); errors.As(err, &no) && notThere(none) {
			if !no.sure && unsure == nil {
				unsure = fmt.Errorf("%s: %w", folder, err)
			}
			err = none
		}
		var s *Source
		if err == nil {
			s, err = readSource(keep)
		}
		if err == nil && unsure != nil {
			return nil, unsure
		}
		if err == nil {
			return s, nil
		}
		if no.error != nil && !notThere(err) {
			if s, err := readSource(folder); err == nil {
				no.name = s.Name
			}
			no.error = fmt.Errorf("%s: %w", folder, err)
			return nil, no
		}
		if errors.Is(err, errEmpty) { // what declare --here would answer, at once: sent there, the reader was refused and told then
			name := h.calls(folder)
			return nil, unusable{fmt.Errorf("%s: %w", folder, err), name, h.toDo(cmp.Or(name, filepath.Base(d)), folder)}
		}
		if !notThere(err) {
			return nil, fmt.Errorf("%s: %w", folder, err)
		}
		if i, none := os.Stat(folder); none == nil && i.IsDir() {
			return nil, fmt.Errorf("%s %w", folder, errHalf)
		}
		if filepath.Dir(d) == d {
			return nil, nil
		}
	}
}

// Goes is where something goes: the source, the folder in it, and what has to be said about it.
type Goes struct {
	Source, Under, How string
}

// owned is a folder that begins with the name of whose task it is: ledger/W-0137, ledger:W-0137/page.
var owned = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)[:/]([A-Z][A-Z0-9]{0,9}-[0-9]+(?:[-_/].*)?)$`)

// whose gives the project that a folder names, and the folder in it; task says that a task stands there. Whatever stands before
// a colon is a name, before a slash it is one when a task follows or when there is such a project. People write Health:W-0009
// and health: lab too, so capitals and spaces around the name do not matter.
func (h *Here) whose(under string) (project, rest string, task bool) {
	if in, ok := strings.CutPrefix(under, failedFolder+"/"); ok && strings.Contains(in, ":") {
		if project, rest, task = h.whose(in); project != "" && rest != "" {
			rest = failedFolder + "/" + rest
		}
		return project, rest, task
	}
	name, rest, colon := strings.Cut(under, ":")
	if colon = colon && !strings.Contains(name, "/"); !colon {
		if name, rest, _ = strings.Cut(under, "/"); numbered.MatchString(name) {
			return "", "", false
		}
	}
	name, rest = strings.ToLower(strings.TrimSpace(name)), strings.Trim(tidy(rest), "/")
	task = owned.MatchString(name + ":" + rest)
	if name == "" || name == failedFolder || !colon && !task && (rest == "" || !slices.Contains(h.names(), name)) {
		return "", "", false
	}
	return name, rest, task
}

// tidy takes the blanks around each name out of a path, and what does nothing in it. They cannot be seen, and would hide a task.
func tidy(p string) string {
	if p == "" {
		return ""
	}
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	if p = path.Clean(strings.Join(parts, "/")); p == "." {
		return ""
	}
	return p
}

// climbs says that a path goes back up: from folder to folder, or out of the project that was named.
func climbs(p string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == ':' }), func(x string) bool { return strings.TrimSpace(x) == ".." })
}

// numbered is a task without saying whose. Every project counts its own from 1, and people work on one while they stand in
// another, so nothing about the current folder shows whose it is.
// Small letters count when it is one, as in w-0137: notes-2026 is a name.
var numbered = regexp.MustCompile(`^(?:[A-Z][A-Z0-9]{0,9}|[a-z])-[0-9]+(?:[-_/]|$)`)

// Whose says that --under names a project by itself, or a task of which that has to be asked, so that no source is missing.
func (h *Here) Whose(under string) bool {
	under = tidy(under)
	if whose, _, _ := h.whose(under); whose != "" {
		return true
	}
	return numbered.MatchString(strings.TrimPrefix(under, failedFolder+"/")) && len(h.names()) > 0
}

// Place settles source and folder from what was said, either of which may be "". It writes nothing. What is not sure is
// asked for: a file in the folder of another matter is worse than a question.
func (h *Here) Place(source, under string, files bool) (p Goes, err error) {
	stop := func(format string, a ...any) (Goes, error) {
		return Goes{}, ErrUsage{fmt.Sprintf(format, a...) + " " + nothingStored}
	}
	if climbs(under) {
		return stop("%q goes up with ..: say the folder itself.", under)
	}
	if top := under != "" && tidy(under) == ""; top {
		under = "."
	} else {
		under = tidy(under)
	}
	inside := under
	for strings.HasPrefix(inside, failedFolder+"/") {
		inside = strings.TrimPrefix(inside, failedFolder+"/")
	}
	if name, _, ok := strings.Cut(inside, ":"); ok && strings.EqualFold(strings.TrimSpace(name), failedFolder) {
		return stop("failed is no project: it is the folder for the output of failed commands. Say PROJECT:failed/TASK.")
	}
	whose, rest, task := h.whose(under)
	if source != "" {
		s, err := h.home.Open(source)
		if err != nil {
			return Goes{}, err
		}
		if !task && whose != source && (!strings.Contains(under, ":") || !slices.Contains(h.names(), whose)) {
			whose = "" // a folder like any other
		}
		if err := h.home.movedFile(source + "/" + under); !s.project && err != nil {
			return Goes{}, err
		}
		how := ""
		switch {
		case !s.project && whose != "":
			in, failed := strings.CutPrefix(rest, failedFolder+"/")
			old := path.Join(source, whose, in)
			if at := h.home.Finder().now(old+"/", true); at.certain() { // it moved into a project, and old commands go on working
				x, err := h.home.Open(at.in[0].project)
				if err != nil {
					return Goes{}, err
				}
				h.home.moving = old
				to := strings.TrimSuffix(at.in[0].name, "/")
				if failed {
					to = path.Join(failedFolder, to)
				}
				return x.takes(to, fmt.Sprintf("%s in %s has moved to the source %s", whose, source, x.Name), h.home.Adds)
			} else if len(at.in) > 0 {
				return Goes{}, at.which(old, h.home.Adds, h.home.Named)
			}
			known := s.Kind == Files && slices.Contains(h.names(), whose)
			if in := strings.TrimPrefix(rest, failedFolder+"/"); known && strings.Contains(under, ":") {
				return stop("%s or %s? The source is given as %s, and what stands before a colon is a project. Name no source to store into %s; a folder of %s is written %s.",
					source, whose, source, whose, source, ShellWord(strings.TrimSuffix(rest, in)+path.Join(whose, in)))
			}
			if owned.MatchString(under) {
				under = whose + "/" + rest
			}
			if known {
				say := "--under "
				if h.home.Adds {
					say = "keep add "
				}
				how = fmt.Sprintf("%s is a project too; to store there, name no source: %s", whose, say+ShellWord(whose+":"+rest))
			}
		case s.project && whose == s.Name:
			under = rest
		case s.project && whose != "":
			// Only a project that is known can be meant by the first of two folders; a colon always names one, or a folder that is there.
			first, _, colon := strings.Cut(under, ":")
			if !slices.Contains(h.names(), whose) {
				if out := h.home.OffList(whose); len(out) > 0 {
					return stop("%s or %s? The source is given as %s, and the folder is of %s. %s. A folder of %s is written %s.", source, whose, source, whose, sentence(strings.Join(out, ". ")), source, ShellWord(source+":"+path.Join(whose, rest)))
				}
				if first = strings.TrimSpace(first); !colon {
					break
				}
				all, _, _ := s.load() // takes says what is wrong with it
				if text, _ := newFolder(all, first); text == "" {
					under = first + "/" + rest
					break
				}
			}
			return stop("%s or %s? The source is given as %s, and the folder is of %s. A folder of %s is written %s.", source, whose, source, whose, source, ShellWord(source+":"+path.Join(whose, rest)))
		}
		if s.project && under == "" && files {
			return stop("which folder of %s? Say --under %s:TASK; --under . is no folder.%s", source, source, s.lastUsed())
		}
		if s.project || h.home.Adds && under != "" { // add says a new folder for every source
			return s.takes(under, how, h.home.Adds)
		}
		if s.Kind == Files && under != "" {
			all, _, _ := s.load() // put says what is wrong with it
			if err := s.noFolder(all, under, h.home.Adds); err != nil {
				return Goes{}, err
			}
			if text, twin := newFolder(all, under); twin {
				how = strings.TrimPrefix(how+"; "+text, "; ")
			}
		}
		return Goes{source, under, how}, nil
	}
	if err := h.elsewhere(under); err != nil {
		return Goes{}, err
	}
	if whose != "" {
		s, err := h.home.Open(whose)
		if err == nil && s.project && rest == "" {
			return stop("which folder of %s? Say --under %s:TASK.%s", whose, whose, s.lastUsed())
		}
		if err == nil && s.project {
			return s.takes(rest, "", h.home.Adds)
		}
		if err != nil && !errors.As(err, new(ErrUndeclared)) {
			return Goes{}, err
		}
		if err == nil && s.Kind == Files {
			if rest != "" { // where that folder has moved into a project, the line below would be refused, with this answer
				moved := h.home.movedAway(s, []string{rest + "/" + path.Base(h.home.Named)})
				if moved != nil && !strings.HasSuffix(moved.Error(), nothingStored) {
					moved = fmt.Errorf("%w. %s", moved, nothingStored)
				}
				if moved != nil {
					return Goes{}, moved
				}
			}
			rest, as := cmp.Or(rest, "FOLDER"), ""
			if h.home.Named != "" { // or the file would get another name by this line
				as = " " + named(h.home.Named)
			}
			say := "keep put " + whose + " --under " + ShellWord(rest) + as + " FILE"
			if h.home.Adds {
				say = "keep add " + ShellWord(rest) + " --source " + whose + as + " FILE"
			}
			return stop("%s is a source, but no project: %s.", whose, say)
		}
		off := ""
		if out := h.home.OffList(whose); len(out) > 0 {
			off = " " + sentence(strings.Join(out, ". ")) + "."
		}
		return stop("whose is %s? No project here is called %s. Known: %s.%s", under, whose, cmp.Or(strings.Join(h.names(), ", "), "none"), off)
	}
	if m := strings.TrimPrefix(under, failedFolder+"/"); numbered.MatchString(m) {
		return Goes{}, h.whoseIs(m)
	}
	if h.s == nil {
		return Goes{Under: under}, nil
	}
	if under == "" && files {
		return stop("which folder? Say --under %s:TASK; --under . is no folder.%s", h.Source, h.s.lastUsed())
	}
	h.home.byPlace = h
	return h.s.takes(under, "", h.home.Adds)
}

func (h *Here) whoseIs(task string) error {
	return ErrUsage{fmt.Sprintf("whose is %s? Every project has its own numbers, so say it whole: %s. %s", task, h.examples(task), nothingStored)}
}

// mayGo refuses paths that would be in the wrong place: a task in a project that nobody named, by a name or a folder handed
// over, and what has moved away.
func (h *Home) mayGo(s *Source, paths []string) error {
	for _, p := range paths {
		if folder := tidy(strings.TrimPrefix(tidy(path.Dir(p))+"/", failedFolder+"/")); h.byPlace != nil && numbered.MatchString(folder) {
			return h.byPlace.whoseIs(folder)
		}
	}
	err := cmp.Or(h.Finder().renamed(s, h.moving, paths), h.movedAway(s, paths))
	if err == nil || strings.HasSuffix(err.Error(), nothingStored) {
		return err
	}
	return fmt.Errorf("%w. %s", err, nothingStored)
}

// takes says that something goes into this project, and when its folder is new there: a wrong number shows by that.
func (s *Source) takes(under, how string, add bool) (Goes, error) {
	if s.Closed != "" {
		return Goes{}, fmt.Errorf("nothing may be stored in %s (closed in %s): %s. %s", s.Name, s.yaml(), s.Closed, nothingStored)
	}
	if under == "." {
		under = ""
	}
	if under != "" {
		all, _, err := s.load()
		if err != nil {
			return Goes{}, ErrUnreached{err}
		}
		if err := s.noFolder(all, under, add); err != nil {
			return Goes{}, err
		}
		if text, _ := newFolder(all, under); text != "" {
			how = strings.TrimPrefix(how+"; "+text, "; ")
		}
	}
	return Goes{s.Name, under, how}, nil
}

// noFolder refuses the name of a kept file as a new folder: somebody gave the whole citation where its folder was wanted, and
// what holds both a file and a folder of one name cannot be written out.
func (s *Source) noFolder(all []*arrival, under string, add bool) error {
	if text, _ := newFolder(all, under); text == "" {
		return nil
	}
	now := s.current(all)
	for p := under; p != "." && p != "/"; p = path.Dir(p) { // a whole path is refused later
		if _, ok := now[p]; ok {
			return s.isFile(p, add)
		}
	}
	return nil
}

// elsewhere refuses, as a new folder here, what is a file of another source, or was one before it moved into a project. A source
// that cannot be read refuses nothing.
func (h *Here) elsewhere(under string) error {
	if h.s != nil {
		all, _, _ := h.s.load()
		if text, _ := newFolder(all, under); text == "" {
			return nil
		}
	}
	if err := h.home.movedFile(under); err != nil {
		return err
	}
	first, _, more := strings.Cut(under, "/")
	if !more || !h.home.listed(first) {
		return nil
	}
	if from, name, there := h.home.Finder().Pasted(under); there && from == first && !strings.HasSuffix(name, "/") {
		if s, err := h.home.Open(from); err == nil && s.Kind == Files && !s.project {
			return s.isFile(name, h.home.Adds)
		}
	}
	return nil
}

// movedFile refuses SOURCE/NAME as a folder when that is the old name of a file that a project has now.
func (h *Home) movedFile(old string) error {
	project, name := h.Finder().MovedTo(old)
	if s, err := h.Open(project); err == nil && name != "" && !strings.HasSuffix(name, "/") {
		return s.isFile(name, h.Adds)
	}
	return nil
}

// isFile refuses the name of a kept file as a folder, with the line that stores a new version of it. In that line a blank follows
// the name: written before a full stop, it was copied with it, and what was stored was a second file, a.txt. beside a.txt.
func (s *Source) isFile(name string, add bool) error {
	folder, base := path.Dir(name), path.Base(name)
	say := "keep put " + s.Name + " --under " + ShellWord(folder) + " " + named(base)
	if !s.project && folder == "." { // the top of a source that is no project is said by no --under
		say = "keep put " + s.Name + " " + named(base)
	}
	if add {
		say = "keep add " + ShellWord(folder) + " --source " + s.Name + " " + named(base)
	}
	if s.project && folder != "." {
		say = spot{project: s.Name, name: folder}.call(add, base)
	}
	return ErrUsage{fmt.Sprintf("%s is a file in %s, not a folder. A new version of it: %s FILE. If it has become a folder, hand over that folder whole, as %s and into the same place. %s", name, s.Name, say, ShellWord(base), nothingStored)}
}

// newFolder says that nothing is in that folder yet, and names one that is there and differs from it, or from one above it,
// only in spelling. What a name means nobody knows here, so it is said and nothing else.
func newFolder(all []*arrival, under string) (text string, twin bool) {
	under = strings.TrimPrefix(under, failedFolder+"/")
	like := func(same func(f string) bool) []string { return lastFolders(all, same) }
	if len(like(func(f string) bool { return f == under })) > 0 {
		return "", false
	}
	for i := range under + "/" {
		if i < len(under) && under[i] != '/' {
			continue
		}
		p := under[:i]
		if len(like(func(f string) bool { return f == p })) > 0 {
			continue
		}
		if x := like(func(f string) bool { return fold(f) == fold(p) }); len(x) > 0 {
			return "new folder; there is " + x[0] + " already, which differs only in spelling", true
		}
	}
	return "new folder", false
}

// fold takes out of a name what people write one way or the other: W-0204, w0204, w_0204.
func fold(name string) string {
	return strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(name))
}

// Enlist puts the .keep of a project that came from another computer on the list of this one. That the list takes no line is no
// reason to refuse what is handed over, as what a command printed once: off says then what to write there by hand.
func (h *Home) Enlist(s *Source) (off string, err error) {
	if s == nil {
		return "", nil
	}
	m, _, err := h.list()
	if err != nil || m[s.Name] != "" {
		return "", err
	}
	err = h.Declare(&Source{Name: s.Name, Folder: s.Folder})
	if e, ok := err.(offList); ok {
		return "it " + e.why, nil
	}
	if errors.Is(err, ErrBack) {
		err = nil
	}
	if e := (unwritten{}); errors.As(err, &e) { // what declare says around it is for whoever asked for a declare
		err = e
	}
	return "", err
}

// names gives the projects, the one here first.
func (h *Here) names() (out []string) {
	folders, _ := h.home.folders()
	for _, n := range slices.Sorted(maps.Keys(folders)) {
		if isProject(folders[n]) && n != h.Source {
			out = append(out, n)
		}
	}
	if h.Source != "" {
		out = append([]string{h.Source}, out...)
	}
	return out
}

// examples writes a task whole for each project it could be of, those first in which there is something for it.
func (h *Here) examples(under string) string {
	has, more := []string{}, []string{}
	for _, n := range h.names() {
		text := n + ":" + under
		if !h.home.Adds {
			text = "--under " + text
		}
		if n == h.Source {
			text += " (here)"
		}
		s, err := h.home.Open(n)
		if err != nil || s.Closed != "" {
			continue
		}
		all, _, _ := s.load() // only for the order
		number, _, _ := strings.Cut(under, "/")
		if len(lastFolders(all, func(f string) bool { return f == number })) > 0 {
			has = append(has, text)
		} else {
			more = append(more, text)
		}
	}
	out := append(has, more...)
	if len(out) == 0 {
		out = []string{"--under PROJECT:" + under + " (no project is known here)"}
		if h.home.Adds {
			out[0] = strings.TrimPrefix(out[0], "--under ")
		}
	}
	if h.home.Adds {
		return "keep add " + strings.Join(out, ", ")
	}
	return strings.Join(out, ", ")
}

// lastUsed names the folders in which files are, not those above them.
func (s *Source) lastUsed() string {
	all, _, _ := s.load()
	direct := map[string]bool{}
	for _, a := range all {
		for _, m := range a.Set {
			direct[path.Dir(strings.TrimPrefix(m.Path, failedFolder+"/"))] = true
		}
	}
	if last := lastFolders(all, func(f string) bool { return direct[f] }); len(last) > 0 {
		return " Used last: " + strings.Join(last, ", ") + "."
	}
	return ""
}

// NoSource says what put or add should have been, where a name that is no source is most likely something else.
func (h *Here) NoSource(err error, add bool) error {
	var none ErrUndeclared
	if errors.Is(err, errGone) && !strings.Contains(err.Error(), nothingStored) {
		return ErrUnreached{refusal(err, nothingStored)}
	}
	if !errors.As(err, &none) {
		return err
	}
	mine := ""
	if h.Source != "" {
		mine = fmt.Sprintf(" The source of this folder is %s (%s), and can be left out.", h.Source, h.s.Folder)
	}
	var went []string
	for _, c := range h.home.Finder().claims() {
		for _, w := range c.was {
			if strings.HasPrefix(w+"/", none.Name+"/") {
				went = append(went, fmt.Sprintf("%s has moved to the project %s: keep add %s FILE...", w, c.project, ShellWord(c.project+":TASK")))
			}
		}
	}
	_, missing := os.Stat(none.Name)
	off := h.home.OffList(none.Name)
	switch {
	case len(went) > 0 && (add || missing != nil):
		none.Instead = strings.Join(went, ". ") + "."
	case len(off) > 0:
		none.Instead = sentence(strings.Join(off, ". ")) + "."
	case add && mine != "":
		none.Instead = mine[1:] + " So leave out --source: keep add PROJECT:TASK FILE..."
	case add:
	case missing == nil:
		none.Instead = "That is a file or a folder, and the source comes before it: keep put SOURCE " + ShellWord(none.Name) + "."
	case !nameRule.MatchString(none.Name):
		none.Instead = cmp.Or(h.putInto(none.Name), "And there is no file "+none.Name+" here."+mine)
	case mine != "":
		none.Instead = mine[1:]
	}
	return ErrUnreached{none}
}

// putInto writes the call of put for whoever gave a citation, or SOURCE/FOLDER, as the source, or gives "".
func (h *Here) putInto(text string) string {
	source, name, there := h.home.Finder().Pasted(text)
	s, err := h.home.Open(source)
	if err != nil {
		return ""
	}
	folder := strings.TrimSuffix(name, "/")
	if there && folder == name {
		folder = strings.TrimPrefix(path.Dir(name), ".")
	}
	line := "keep put " + source
	switch {
	case s.Kind == Rows:
		line += " OBJECT.jsonl"
	case s.project:
		line = "keep put --under " + ShellWord(source+":"+cmp.Or(folder, "TASK")) + " FILE"
	case folder != "":
		line += " --under " + ShellWord(folder) + " FILE"
	default:
		line += " FILE"
	}
	return "The source is only " + source + ": " + line + "."
}

// lastFolders gives up to five folders in which something is, the one used last first.
func lastFolders(all []*arrival, wanted func(folder string) bool) (out []string) {
	for i := len(all) - 1; i >= 0; i-- {
		paths := []string{}
		for _, m := range all[i].Set {
			paths = append(paths, m.Path)
		}
		for _, p := range paths {
			for f := path.Dir(p); f != "."; f = path.Dir(f) {
				if f := strings.TrimPrefix(f, failedFolder+"/"); wanted(f) && !slices.Contains(out, f) { // a failed run used its folder too
					if out = append(out, f); len(out) == 5 {
						return out
					}
					break
				}
			}
		}
	}
	return out
}

const longestName = 100

// slug makes a file name out of a text, and says whether something of it was lost.
func slug(text string) string {
	out := strings.Map(func(c rune) rune {
		if unicode.IsLetter(c) || unicode.IsDigit(c) || strings.ContainsRune("._", c) {
			return c
		}
		return '-'
	}, text)
	out = strings.Trim(dashes.ReplaceAllString(out, "-"), "-.")
	for len(out) > longestName {
		_, n := utf8.DecodeLastRuneInString(out)
		out = out[:len(out)-n]
	}
	return strings.TrimRight(out, "-.")
}

var dashes = regexp.MustCompile(`-{2,}`)

// asWritten gives a folder that Folder takes as it stands.
func asWritten(under string) string {
	if strings.Contains(under, "/") {
		return under
	}
	return "./" + under
}

// nameFor names what came from standard input: by its address, or by the time. The hash is of all that the name leaves out,
// so that two pages never have one name. What may be of a person or a login is left out.
func nameFor(from, file string, now time.Time) string {
	kind := kindOf(file)
	u, err := url.Parse(from)
	if err != nil || u.Host == "" || !strings.HasPrefix(u.Scheme, "http") {
		return "input-" + now.Format("20060102-150405") + "-" + contentHash(file) + kind
	}
	parts := []string{u.Hostname()}
	for _, p := range strings.Split(u.Path, "/") {
		if !strings.Contains(p, "@") && !secret.InPath(p) {
			parts = append(parts, strings.TrimSuffix(p, kind))
		}
	}
	return slug(strings.Join(parts, "/")) + "-" + hash([]byte(from))[:6] + kind
}

func contentHash(file string) string {
	f, err := os.Open(file)
	if err != nil {
		return "0"
	}
	defer f.Close()
	h := sha256.New()
	_, _ = io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))[:6]
}

var beginPage = regexp.MustCompile(`(?i)^\x{feff}?\s*(?:(?:<!--(?:[^-]|-[^-])*-->|<\?xml[^>]*>)\s*)*<(?:!doctype\s+html|html)[\s>]`)

// kindOf looks at how a file begins.
func kindOf(file string) string {
	const most = 8 << 20 // of a larger one only the beginning is looked at
	f, err := os.Open(file)
	if err != nil {
		return ".bin"
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, most))
	if err != nil {
		return ".bin"
	}
	if len(b) == most {
		for n := 0; n < 3 && !utf8.Valid(b); n++ { // a letter may be cut in two
			b = b[:len(b)-1]
		}
	}
	for _, k := range []struct{ begins, kind string }{{"%PDF-", ".pdf"}, {"\x89PNG", ".png"}, {"\xff\xd8\xff", ".jpg"}, {"PK\x03\x04", ".zip"}} {
		if bytes.HasPrefix(b, []byte(k.begins)) {
			return k.kind
		}
	}
	switch {
	case beginPage.Match(b[:min(len(b), 8192)]):
		return ".html"
	case json.Valid(b) && strings.ContainsAny(string(bytes.TrimSpace(b)[:1]), "{["):
		return ".json"
	case utf8.Valid(b) && bytes.IndexByte(b, 0) < 0:
		return ".txt"
	}
	return ".bin"
}
