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
			if owned.MatchString(under) {
				under = whose + "/" + rest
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
			return s.takes(under, "")
		}
		return Goes{Source: source, Under: under}, nil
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
		if len(lastFolders(all, func(f string) bool { return f == strings.TrimPrefix(under, failedFolder+"/") })) == 0 {
			how = strings.TrimPrefix(how+"; new folder", "; ")
		}
	}
	return Goes{s.Name, under, how}, nil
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
	if !errors.As(err, &none) {
		return err
	}
	mine := ""
	if h.Source != "" {
		mine = fmt.Sprintf(" The source of this folder is %s (%s), and can be left out.", h.Source, h.s.Folder)
	}
	_, missing := os.Stat(none.Name)
	switch {
	case add && mine != "":
		none.Instead = mine[1:] + " So leave out --source: keep add PROJECT:TASK FILE..."
	case add:
	case missing == nil:
		none.Instead = "That is a file or a folder, and the source comes before it: keep put SOURCE " + ShellWord(none.Name) + "."
	case !nameRule.MatchString(none.Name):
		none.Instead = "And there is no file " + none.Name + " here." + mine
	case mine != "":
		none.Instead = mine[1:]
	}
	return ErrUnreached{none}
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

var plainWord = regexp.MustCompile(`^[\pL\pN_./-]{1,40}$`)

// nameOfRun names what a command prints by the command. The same command in the same folder gives a new version, and another
// one another name. What stands behind a switch can be a password, so only a file is named there.
func nameOfRun(command []string) string {
	words := []string{}
	for i, w := range command {
		if len(words) == 4 || !plainWord.MatchString(w) || strings.HasPrefix(w, "-") {
			continue
		}
		if i > 0 && strings.HasPrefix(command[i-1], "-") {
			if x, err := os.Stat(w); err != nil || x.IsDir() {
				continue
			}
		}
		if w = slug(path.Base(slash(w))); w != "" {
			words = append(words, w)
		}
	}
	if len(words) == 0 {
		words = []string{"run"}
	}
	at, _ := os.Getwd()
	name := []rune(strings.Join(words, "-"))
	return string(name[:min(len(name), 60)]) + "-" + hash([]byte(strings.Join(append([]string{at}, command...), "\x00")))[:6] + ".txt"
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
