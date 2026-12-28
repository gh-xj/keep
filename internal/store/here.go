package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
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

	"gopkg.in/yaml.v3"
)

// Before something is stored somebody has to decide on a source, a folder and a name. Where a list says so once, or a name can
// be worked out, nobody has to. What is worked out is said, and what is not sure is asked for: W-0101 of one repository is
// another matter than W-0101 of the next.

// Here is what places.yaml, beside the list of sources, says about the current folder.
type Here struct {
	Source string `yaml:"source"`
	Under  string `yaml:"under,omitempty"` // above the folders for single tasks
	above  string // the folder it speaks of
	at     string // the current folder
}

// WhereAmI finds the line of places.yaml for the nearest folder above this one. Without one everything has to be said.
func (h *Home) WhereAmI() (*Here, error) {
	none := &Here{}
	file := filepath.Join(filepath.Dir(h.List), "places.yaml")
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return none, nil
	}
	if err != nil {
		return nil, ErrUnreached{err}
	}
	bad := func(format string, a ...any) error {
		return ErrUsage{file + ": " + fmt.Sprintf(format, a...) + `. A line of it is /some/folder: {source: notes, under: trips}. ` + nothingStored}
	}
	all := map[string]Here{}
	d := yaml.NewDecoder(bytes.NewReader(b))
	d.KnownFields(true)
	if err := d.Decode(&all); err != nil && !errors.Is(err, io.EOF) {
		return nil, bad("%v", err)
	}
	at, err := os.Getwd()
	if err == nil {
		at, err = filepath.EvalSymlinks(at)
	}
	if err != nil {
		return none, nil // that folder is gone
	}
	lines := map[string]fs.FileInfo{}
	for folder, x := range all {
		real := folder
		if rest, ok := strings.CutPrefix(folder, "~/"); ok {
			home, _ := os.UserHomeDir()
			real = filepath.Join(home, rest)
		}
		if !filepath.IsAbs(real) {
			return nil, bad("%q is no whole path", folder)
		}
		if _, ok := inside(x.Under); x.Source == "" || x.Under != "" && !ok {
			return nil, bad("%q needs a source, and under is a folder inside it", folder)
		}
		if i, err := os.Stat(real); err == nil {
			lines[folder] = i
		}
	}
	for d := at; ; d = filepath.Dir(d) {
		here, err := os.Stat(d) // not by its name, which can be written in capitals or not
		var found []string
		for folder, i := range lines {
			if err == nil && os.SameFile(i, here) {
				found = append(found, folder)
			}
		}
		if len(found) > 1 {
			slices.Sort(found)
			return nil, bad("two lines are for one folder: %s", strings.Join(found, ", "))
		}
		if len(found) == 1 {
			x := all[found[0]]
			x.above, x.at = d, at
			return &x, nil
		}
		if filepath.Dir(d) == d {
			return none, nil
		}
	}
}

var task = regexp.MustCompile(`(?:^|[^A-Za-z0-9])([A-Z][A-Z0-9]{0,9}-[0-9]+)(?:$|[^A-Za-z0-9])`)

// tasks gives the numbers of tasks in the name of the branch, and in the path to here from the folder that has a line.
func (h *Here) tasks() (out []string) {
	branch := ""
	if top := workTree(h.at); top != "" {
		dir := filepath.Join(top, ".git")
		if b, err := os.ReadFile(dir); err == nil { // a second work tree has a file there
			if to, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: "); ok {
				if dir = to; !filepath.IsAbs(dir) {
					dir = filepath.Join(top, dir)
				}
			}
		}
		head, _ := os.ReadFile(filepath.Join(dir, "HEAD"))
		branch, _ = strings.CutPrefix(strings.TrimSpace(string(head)), "ref: refs/heads/")
	}
	in, _ := filepath.Rel(h.above, h.at)
	for _, part := range append(strings.Split(branch, "/"), strings.Split(slash(in), "/")...) {
		for {
			m := task.FindStringSubmatchIndex(part)
			if m == nil {
				break
			}
			if n := part[m[2]:m[3]]; !slices.Contains(out, n) {
				out = append(out, n)
			}
			part = part[m[3]:]
		}
	}
	return out
}

// Folder completes --under for what goes into this source, and says how. A folder with a / in it is taken as it stands.
func (h *Here) Folder(home *Home, source, under string) (folder, how string, err error) {
	if h.Source != source || strings.Contains(under, "/") || under != "" && (h.Under == "" || under == path.Clean(h.Under)) {
		return under, "", nil
	}
	s, err := home.Open(source)
	if err != nil || s.Kind == Rows {
		return under, "", err
	}
	all, _, err := s.load()
	if err != nil {
		return "", "", ErrUnreached{err}
	}
	name := under
	if name == "" {
		found := h.tasks()
		known := func(n string) bool { // or UTF-8 were a task: something is there already for one that is numbered like it
			kind := n[:strings.IndexByte(n, '-')+1]
			return len(lastFolders(all, func(f string) bool {
				return strings.HasPrefix(path.Base(f), kind) && task.FindString(path.Base(f)) == path.Base(f)
			})) > 0
		}
		if len(found) != 1 || !known(found[0]) {
			last := ""
			if used := lastFolders(all, func(string) bool { return true }); len(used) > 0 {
				last = " Used last: " + strings.Join(used, ", ") + "."
			}
			return "", "", ErrUsage{fmt.Sprintf("which folder? Neither the branch nor the current folder names one task. Say --under TASK, which gives %s, or --under with a / in it, which is taken as it stands.%s %s", path.Join(h.Under, "TASK"), last, nothingStored)}
		}
		name, how = found[0], "from the branch or the current folder"
	}
	folder = path.Join(h.Under, name)
	if h.Under != "" {
		if how = fmt.Sprintf("%s is added because of where you are", h.Under) + strings.Replace(", "+how, ", from", ", and "+name+" is from", 1); under != "" {
			how = strings.TrimSuffix(how, ", ")
		}
	}
	if len(lastFolders(all, func(f string) bool { return f == folder })) == 0 {
		if other := lastFolders(all, func(f string) bool { return path.Base(f) == name && !strings.HasPrefix(f, failedFolder+"/") }); len(other) > 0 {
			return "", "", ErrUsage{fmt.Sprintf("which folder? There is no %s yet, but there is %s. Say --under with the whole of it. %s", folder, strings.Join(other, ", "), nothingStored)}
		}
	}
	return folder, how, nil
}

// lastFolders gives up to five folders in which something is, the one used last first.
func lastFolders(all []*arrival, wanted func(folder string) bool) (out []string) {
	for i := len(all) - 1; i >= 0; i-- {
		paths := []string{}
		for _, m := range all[i].Set {
			paths = append(paths, m.Path)
		}
		if p := all[i].Pointers; p != nil {
			for _, f := range p.Files {
				paths = append(paths, f.Path)
			}
		}
		for _, p := range paths {
			for f := path.Dir(p); f != "."; f = path.Dir(f) {
				if wanted(f) && !slices.Contains(out, f) {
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
