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

// projects gives every project on the list and the one here. One that cannot be read may be the one that is meant.
func (h *Here) projects() (all []*Source, err error) {
	folders, err := h.home.folders()
	if err != nil {
		return nil, err
	}
	for _, n := range slices.Sorted(maps.Keys(folders)) {
		if !isProject(folders[n]) {
			continue
		}
		s, err := h.home.Open(n)
		if err != nil {
			return nil, ErrUnreached{fmt.Errorf("the project %s cannot be read, and what is asked for may be there: %w. %s", n, err, nothingStored)}
		}
		all = append(all, s)
	}
	return all, nil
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
			all, err := h.projects() // it may have moved into one, and old commands go on working
			if err != nil {
				return Goes{}, err
			}
			for _, x := range all {
				if slices.Contains(x.Was, source+"/"+whose) {
					return x.takes(rest, fmt.Sprintf("%s in %s has moved to the source %s", whose, source, x.Name))
				}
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
			return stop("%s or %s? The source is given as %s, and the folder is of %s.", source, whose, source, whose)
		}
		if s.project && under == "" && files {
			return stop("which folder of %s? Say --under %s:TASK; --under . is no folder.%s", source, source, s.lastUsed())
		}
		if s.project || h.home.Adds && under != "" { // add says a new folder for every source
			return s.takes(under, how)
		}
		if s.Kind == Files && under != "" {
			all, _, _ := s.load() // put says what is wrong with it
			if err := s.noFolder(all, under); err != nil {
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
			return s.takes(rest, "")
		}
		if err != nil && !errors.As(err, new(ErrUndeclared)) {
			return Goes{}, err
		}
		if err == nil && s.Kind == Files {
			rest := cmp.Or(rest, "FOLDER")
			say := "keep put " + whose + " --under " + ShellWord(rest) + " FILE"
			if h.home.Adds {
				say = "keep add " + ShellWord(rest) + " --source " + whose + " FILE"
			}
			return stop("%s is a source, but no project: %s.", whose, say)
		}
		return stop("whose is %s? No project here is called %s. Known: %s.", under, whose, cmp.Or(strings.Join(h.names(), ", "), "none"))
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
	return h.s.takes(under, "")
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
	if err := h.movedAway(s, paths); err != nil {
		return fmt.Errorf("%w. %s", err, nothingStored)
	}
	return nil
}

// takes says that something goes into this project, and when its folder is new there: a wrong number shows by that.
func (s *Source) takes(under, how string) (Goes, error) {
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
		if err := s.noFolder(all, under); err != nil {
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
func (s *Source) noFolder(all []*arrival, under string) error {
	if text, _ := newFolder(all, under); text == "" {
		return nil
	}
	now := s.current(all)
	for p := under; p != "." && p != "/"; p = path.Dir(p) { // a whole path is refused later
		if _, ok := now[p]; ok {
			return s.isFile(p)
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
			return s.isFile(name)
		}
	}
	return nil
}

// movedFile refuses SOURCE/NAME as a folder when that is the old name of a file that a project has now.
func (h *Home) movedFile(old string) error {
	project, name := h.Finder().MovedTo(old)
	if s, err := h.Open(project); err == nil && name != "" && !strings.HasSuffix(name, "/") {
		return s.isFile(name)
	}
	return nil
}

func (s *Source) isFile(name string) error {
	folder := path.Dir(name)
	if s.project {
		folder = s.Name + ":" + folder
	}
	return ErrUsage{fmt.Sprintf("%s is a file in %s, not a folder. A new version of it goes into the folder %s, with --name %s. If it has become a folder, hand over that folder whole, called %s, and into the same place. %s", name, s.Name, ShellWord(folder), ShellWord(path.Base(name)), ShellWord(path.Base(name)), nothingStored)}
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

// Enlist puts the .keep of a project that came from another computer on the list of this one.
func (h *Home) Enlist(s *Source) error {
	if s == nil {
		return nil
	}
	m, _, err := h.list()
	if err != nil || m[s.Name] != "" {
		return err
	}
	if err := h.Declare(&Source{Name: s.Name, Folder: s.Folder}); err != nil && !errors.Is(err, ErrBack) {
		return err
	}
	return nil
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
		return ErrUnreached{fmt.Errorf("%w. %s", err, nothingStored)}
	}
	if !errors.As(err, &none) {
		return err
	}
	mine := ""
	if h.Source != "" {
		mine = fmt.Sprintf(" The source of this folder is %s (%s), and can be left out.", h.Source, h.s.Folder)
	}
	var went []string
	for _, w := range h.home.Finder().wases() {
		if w.folder == none.Name || strings.HasPrefix(w.folder, none.Name+"/") {
			went = append(went, fmt.Sprintf("%s has moved to the project %s: keep add %s FILE...", w.folder, w.project, ShellWord(w.project+":TASK")))
		}
	}
	_, missing := os.Stat(none.Name)
	switch {
	case len(went) > 0 && (add || missing != nil):
		none.Instead = strings.Join(went, ". ") + "."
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
		if !strings.Contains(p, "@") && !(len(p) >= 20 && looksMade(p) && !inPieces(p)) {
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

// movedAway refuses what would go where a folder of this source was before it moved into a project, however it is written.
func (h *Home) movedAway(s *Source, paths []string) error {
	if s.project || s.Kind != Files || len(paths) == 0 {
		return nil
	}
	folders, err := h.folders()
	if err != nil {
		return err
	}
	fold := func(p string) string { return strings.ToLower(cleanName(p)) }
	for _, n := range slices.Sorted(maps.Keys(folders)) {
		if !isProject(folders[n]) {
			continue
		}
		x, err := h.Open(n)
		for _, p := range paths {
			p = strings.TrimPrefix(p, failedFolder+"/")
			if first, _, _ := strings.Cut(p, "/"); err != nil && fold(first) == n {
				return ErrUnreached{fmt.Errorf("the project %s cannot be read, and what is asked for may be there: %w", n, err)}
			}
			if err != nil {
				continue
			}
			for _, w := range x.Was {
				if strings.HasPrefix(fold(s.Name+"/"+p), fold(w)+"/") {
					rest := strings.Join(strings.Split(s.Name+"/"+p, "/")[strings.Count(w, "/")+1:], "/")
					if rest = path.Dir(rest); rest == "." {
						rest = "TASK"
					}
					say := "--under "
					if h.Adds {
						say = "keep add "
					}
					return fmt.Errorf("%s has moved to the source %s: say %s%s:%s", w, n, say, n, rest)
				}
			}
		}
	}
	return nil
}

// wentInto is a folder of a source that moved into a project, as the was of its config.yaml says.
type wentInto struct {
	project, folder string
	unread          bool // its config.yaml cannot be read now, so nobody knows what moved there
}

// wases gives them all. A project that cannot be read now stops nothing: the old name goes on answering without it.
func (f *Finder) wases() []wentInto {
	if f.was != nil {
		return f.was
	}
	f.was = []wentInto{}
	folders, _ := f.home.folders()
	for _, n := range slices.Sorted(maps.Keys(folders)) {
		if !isProject(folders[n]) {
			continue
		}
		s, err := f.home.Open(n)
		if err != nil {
			f.was = append(f.was, wentInto{project: n, unread: true})
			continue
		}
		for _, w := range s.Was {
			f.was = append(f.was, wentInto{project: n, folder: w})
		}
	}
	return f.was
}

// after gives what is current of a file in the project that its folder moved into, when that is not what the old source has.
// later says that it is the newer one of the two: the project had both, or it was read later.
func (f *Finder) after(source, name string, old kept) (from wentInto, now Entry, later bool) {
	for _, w := range f.wases() {
		rest, ok := strings.CutPrefix(source+"/"+name, w.folder+"/")
		if !ok || w.project == source {
			continue
		}
		s, err := f.shelf(w.project)
		if err != nil {
			continue
		}
		if x, ok := s.current()[rest]; ok && x.SHA256 != old.SHA256 {
			e := Entry{Ref: reference(w.project, rest, x.SHA256), Taken: x.by.read(x.Member).In(s.source.Loc)}
			return w, e, s.has(Ref{Name: rest, Sum: old.SHA256}) || e.Taken.After(old.by.read(old.Member))
		}
	}
	return wentInto{}, Entry{}, false
}

// movedNote says so to whoever asks by the old name, or gives "".
func (f *Finder) movedNote(source, name string, old kept) string {
	from, now, _ := f.after(source, name, old)
	if from.project == "" {
		return ""
	}
	return fmt.Sprintf("%s has moved to the project %s, which has another version, read %s: %s", from.folder, from.project, now.Taken.Format(Printed), now.Ref)
}

// MovedOn gives the project that has a newer version of a cited file than the source it is cited from, or "".
func (f *Finder) MovedOn(r Ref) string {
	s, err := f.shelf(r.Source)
	if err != nil || s.source.Kind != Files {
		return ""
	}
	old, ok := s.current()[r.Name]
	if !ok {
		return ""
	}
	from, now, later := f.after(r.Source, r.Name, old)
	if _, sum, _ := strings.Cut(now.Ref, " sha256:"); !later || strings.HasPrefix(r.Sum, sum) {
		return ""
	}
	return from.project
}

// Unsure says that a newer version of what is cited by an old name may be in a project that cannot be read, or not whole, or gives "".
func (f *Finder) Unsure(r Ref) (project, note string) {
	for _, w := range f.wases() {
		if w.project == r.Source {
			continue
		}
		if w.unread { // most likely a folder with the name of the project
			if strings.HasPrefix(r.Name, w.project+"/") {
				return w.project, fmt.Sprintf("the project %s cannot be read now, and %s/%s may have moved there", w.project, r.Source, w.project)
			}
			continue
		}
		if !strings.HasPrefix(r.Source+"/"+r.Name, w.folder+"/") {
			continue
		}
		if s, err := f.shelf(w.project); err != nil || !s.whole {
			return w.project, notWhole(w)
		}
	}
	return "", ""
}

func notWhole(w wentInto) string {
	return fmt.Sprintf("the project %s, where %s has moved, could not be read whole, so something newer may be there", w.project, w.folder)
}

// MovedTo finds what somebody asks for as SOURCE/NAME in the project it moved into, for when that source is not there any more.
func (f *Finder) MovedTo(old string) (project, name string) {
	for _, w := range f.wases() {
		rest, ok := strings.CutPrefix(old, w.folder+"/")
		if !ok {
			continue
		}
		s, err := f.shelf(w.project)
		if err != nil {
			continue
		}
		for p := range s.current() {
			if covered(rest, p) {
				return w.project, rest
			}
		}
	}
	return "", ""
}

// Went says where the folders of a source moved to, for whoever asks for the source, or for such a folder, as a whole.
func (f *Finder) Went(name, verb string) (out []string) {
	for _, w := range f.wases() {
		if w.folder == "" || w.project == name || !strings.HasPrefix(w.folder+"/", name+"/") {
			continue
		}
		out = append(out, fmt.Sprintf("%s has moved to the project %s: keep %s %s", w.folder, w.project, verb, w.project))
	}
	return out
}

func (s *shelf) current() map[string]kept {
	if s.now == nil {
		s.now = s.source.current(s.all)
	}
	return s.now
}

// covered says that a file is what was asked for: by its name, by a folder with a / at its end, or as one of all.
func covered(asked, name string) bool {
	return name == asked || (asked == "" || strings.HasSuffix(asked, "/")) && strings.HasPrefix(name, asked)
}

// beside says what an answer by the old name leaves out: files that only the project has, and that a project could not be read.
// now is what the old source has.
func (f *Finder) beside(source, asked string, now map[string]kept) (note string) {
	for _, w := range f.wases() {
		folder, ok := strings.CutPrefix(w.folder, source+"/")
		if w.unread { // most likely a folder with the name of the project
			folder, ok = w.project, true
		}
		rest, in := strings.CutPrefix(asked, folder+"/")
		if !in && covered(asked, folder+"/") {
			rest, in = "", true
		}
		if !ok || !in || w.project == source {
			continue
		}
		s, err := f.shelf(w.project)
		if w.unread {
			for p := range now {
				if covered(asked, p) && strings.HasPrefix(p, folder+"/") {
					note = joined(note, fmt.Sprintf("the project %s cannot be read now, and %s/%s may have moved there", w.project, source, folder))
					break
				}
			}
			continue
		}
		if err != nil || !s.whole {
			note = joined(note, notWhole(w))
		}
		if err != nil {
			continue
		}
		only := 0
		for p := range s.current() {
			if _, has := now[folder+"/"+p]; !has && covered(rest, p) && !strings.HasPrefix(p, failedFolder+"/") {
				only++
			}
		}
		if only > 0 && covered(rest, rest+"x") { // of a single file the answer is an error, which says it
			note = joined(note, fmt.Sprintf("only in the project %s, where %s has moved: %d files: %s", w.project, w.folder, only, askFor(w.project, rest)))
		}
	}
	return note
}

// there says where a file is that the old source never had, or gives "".
func (f *Finder) there(source, asked string) string {
	project, name := f.MovedTo(source + "/" + asked)
	if project == "" {
		return ""
	}
	return "It is in the project " + project + ": " + askFor(project, name)
}

func askFor(project, name string) string {
	if name == "" {
		return "keep latest " + project
	}
	return "keep latest " + project + " " + ShellWord(name)
}
