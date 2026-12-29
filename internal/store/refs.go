package store

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A reference is the line by which something kept is cited: see docs/format.md. The hash decides,
// the source and the name say where to look first.
var refRule = regexp.MustCompile(`keep:([a-z0-9][a-z0-9-]*)/([^\n]*?) sha256:([0-9a-f]{16,64})\b`)

type Ref struct {
	Source, Name, Sum string
	Line              int
	Cut               bool   // in a text: the hash is cut short or mistyped
	Odd               bool   // in a text: meant as a reference, but written in another way: sha-256:..., (sha256:...)
	Bare              bool   // in a text: a name without a hash, which is no reference
	Example           bool   // in a text: the name has a blank, as in keep:notes/<name>, unless something is called that
	Longer            []Ref  // in a text: other names it can be, longest first, when it seems to hold a mention of another
	Word              string // in a text: the name up to the first blank, for one that has no hash of its own

	Loose bool // in a text: keep NAME/..., which is a reference only if a source is called that
	Shown bool // in a text: only shows how to write one: keep:notes/a.md sha256:<hash>

	Quotes bool // in a text: words of the original stand behind it, after says

	at, end int // where in the line
}

// pasted is a citation as people hand it on without its first word, or with the task behind a colon.
var pasted = regexp.MustCompile(`^([a-z0-9][a-z0-9-]*)[/:][ \t]*([^\n]+ sha256:[0-9a-zA-Z]+)$`)

// Cited gives a citation its keep: back. With a hash behind it a path is nothing else. Other text comes back as it was.
func Cited(text string) string {
	if m := pasted.FindStringSubmatch(strings.TrimSpace(text)); m != nil && !strings.HasPrefix(text, "keep:") {
		return "keep:" + m[1] + "/" + m[2]
	}
	return text
}

func ParseRef(text string) (Ref, bool) {
	m := refRule.FindStringSubmatch(text)
	if m == nil {
		return Ref{}, false
	}
	return Ref{Source: m[1], Name: m[2], Sum: m[3]}, true
}

// A reference in a text is found more broadly than it is read, so that a damaged one does not pass unseen.
var (
	mention     = regexp.MustCompile(`keep:([a-z0-9][a-z0-9-]*)/`)
	cited       = regexp.MustCompile(`^(.*?)[ \t\x{a0}]+sha256:([0-9A-Za-z]*)`)
	odd         = regexp.MustCompile(`(?i)\bsha[-_ ]?256\b[^0-9A-Za-z]{0,4}([0-9a-f]{8,})`)
	wrapped     = regexp.MustCompile(`^[\s>*#/|-]*((?i:sha[-_]?256)\b.*)`) // the hash stands on the next line
	wholeHash   = regexp.MustCompile(`^[0-9a-f]{16,64}$`)
	aHash       = regexp.MustCompile(`^(?:[0-9a-fA-F]{4}|[0-9a-fA-F]{1,3}$|[0-9A-Za-z]*[0-9][0-9A-Za-z]{11})`) // somebody meant a hash, not the word for one
	blankName   = regexp.MustCompile(`(^|/)(\.\.\.|…)($|/)|(^|[/#])<[A-Za-z _-]+>($|[/#])`)                    // keep:notes/... and <name>
	loosely     = regexp.MustCompile(`(?i)\bkeep(?:[ \t]*[:：∶﹕][ \t/]*|[ \t]+)([\pL\pN][\pL\pN-]*)([/／\\]?)`)  // Keep:, keep：, keep: work/..., keep work/...
	hashLeft    = regexp.MustCompile(`(?i)sha[-_ ]?256[^0-9A-Za-z]{0,3}([0-9a-f]{12,24})\b`)                   // of about the length of a reference, and not of a whole hash
	quoted      = regexp.MustCompile(`(?i)^[\x60*_)\]>.,;，。\s\x{a0}]*says\s*[:："'“‘「『]`)                       // the form in which the words relied on are written
	noPlace     = regexp.MustCompile(`^(?:NAME|FILE|PATH|OBJECT(?:#ID)?)$`)                                    // what a manual writes
	placeholder = regexp.MustCompile(`^\s*(?:[<\[{(*$]|(?:HASH|HEX|SHA(?:256)?|DIGEST|SUM|[xX]{3,}|N+)\b)`)
	word        = regexp.MustCompile("^(?:[（]?[^\\s`\"'|<>*…，。、；：（）]+[）]?)+")
)

// RefsIn reads the references in a text, and what looks like one without being one.
func RefsIn(f io.Reader) (out []Ref, err error) {
	r := bufio.NewReader(f)
	text, starts := "", []int{0} // one line, or more where a hash was moved to the next; where each starts
	last := false
	for n := 1; ; n++ {
		l, err := r.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return out, err
		}
		l = strings.TrimRight(l, "\r\n")
		if m := wrapped.FindStringSubmatch(l); m != nil && len(starts) < 4 && endsOpen(text) {
			text += " "
			starts = append(starts, len(text))
			text += m[1]
		} else {
			for _, r := range refsIn(text) {
				first := n - len(starts)
				for _, at := range starts[1:] {
					if r.at >= at {
						first++
					}
				}
				r.Line, r.Quotes = first, quoted.MatchString(text[r.end:])
				for i := range r.Longer {
					r.Longer[i].Line = first
				}
				out = append(out, r)
			}
			text, starts = l, []int{0}
		}
		if errors.Is(err, io.EOF) {
			if last {
				return out, nil
			}
			last = true // once more, with an empty line, for what is still in text
		}
	}
}

// endsOpen says that the last thing on a line is a name that has no hash yet.
func endsOpen(line string) bool {
	if !strings.Contains(strings.ToLower(line), "keep") {
		return false
	}
	refs := refsIn(line)
	if len(refs) == 0 || !refs[len(refs)-1].Bare || refs[len(refs)-1].Source == "" {
		return false
	}
	r := refs[len(refs)-1]
	name := strings.TrimRight(line[r.at:], " \t\u00a0`*_(")
	last := name[strings.LastIndexAny(name, " \t")+1:] // a name with blanks ends in something like 1.txt, a sentence does not
	return last == name || strings.ContainsAny(strings.TrimRight(last, ".,;:!?"), ".#")
}

// refsIn reads one line: first what is written as a reference, then, in what is left of the line,
// whatever somebody may have meant as one. Nothing with such a hash or such a name is passed over.
func refsIn(line string) (out []Ref) {
	if low := strings.ToLower(line); !strings.Contains(low, "keep") && !strings.Contains(low, "256") {
		return nil
	}
	if !strings.Contains(strings.ToLower(line), "keep") { // a list of hashes can be long
		for _, m := range hashLeft.FindAllStringSubmatchIndex(line, -1) {
			out = append(out, Ref{Bare: true, Sum: line[m[2]:m[3]], at: m[0], end: m[1]})
		}
		return out
	}
	out = written(line)
	left := []byte(line)
	for _, r := range out {
		for i := r.at; i < r.end; i++ {
			left[i] = 0
		}
	}
	rest := string(left)
	all := loosely.FindAllStringSubmatchIndex(rest, -1)
	for i, m := range all {
		end := len(rest)
		if i+1 < len(all) {
			end = all[i+1][0]
		}
		if z := strings.IndexByte(rest[m[1]:end], 0); z >= 0 {
			end = m[1] + z
		}
		after, source, slash := rest[m[1]:end], rest[m[2]:m[3]], m[4] < m[5]
		r := Ref{Source: strings.ToLower(source), Word: strings.TrimRight(word.FindString(after), ".,;:!?)]}_"), at: m[0], end: m[1]}
		if strings.HasPrefix(rest[m[0]:], "keep") && (noPlace.MatchString(r.Word) || source == "SOURCE" && !odd.MatchString(after)) { // in a manual
			for k := m[0]; k < end; k++ {
				left[k] = 0
			}
			continue
		}
		colon := strings.ContainsAny(rest[m[0]:m[2]], ":：∶﹕")
		r.Loose = !colon || strings.ContainsAny(rest[m[0]:m[2]], " \t")
		o := odd.FindStringSubmatchIndex(after)
		switch {
		case o != nil && (slash || colon) && strings.Trim(after[len(r.Word):max(o[0], len(r.Word))], " \t\u3000\u00a0`*_(（[") == "" && !strings.HasSuffix(r.Word, "@"):
			r.Sum, r.Cut, r.Odd, r.end = after[o[2]:o[3]], true, true, m[1]+o[1]
			out = append(out, r)
		case slash && colon && !strings.ContainsAny(rest[m[0]:m[2]], " \t"):
			r.Bare = true
			out = append(out, r)
		default:
			continue
		}
		for k := r.at; k < r.end; k++ {
			left[k] = 0
		}
	}
	for _, m := range hashLeft.FindAllStringSubmatchIndex(string(left), -1) {
		out = append(out, Ref{Bare: true, Sum: string(left[m[2]:m[3]]), at: m[0], end: m[1]})
	}
	slices.SortStableFunc(out, func(a, b Ref) int { return a.at - b.at })
	return out
}

// written reads what begins as a reference does. A mention without a hash before one that has it can be
// part of its name.
func written(line string) (out []Ref) {
	var open []Ref
	bare := func() {
		for _, r := range open {
			r.Bare = true
			out = append(out, r)
		}
		open = nil
	}
	all := mention.FindAllStringSubmatchIndex(line, -1)
	for i, m := range all {
		end := len(line)
		if i+1 < len(all) {
			end = all[i+1][0]
		}
		rest := line[m[1]:end]
		r := Ref{Source: line[m[2]:m[3]], Word: strings.TrimRight(word.FindString(rest), ".,;:!?)]}_"), at: m[0], end: m[1]}
		r.end += len(r.Word)
		c := cited.FindStringSubmatchIndex(rest)
		o := odd.FindStringSubmatchIndex(rest)
		if o != nil && !strings.ContainsAny(rest[o[0]:o[2]], ":=") && strings.ContainsAny(strings.TrimRight(strings.TrimPrefix(rest[:o[0]], r.Word), " \t`*_(["), " \t") {
			o = nil // In keep:notes/a.md the checksum (sha256 ...) is of something else
		}
		switch {
		case c != nil && aHash.MatchString(rest[c[4]:c[5]]):
			for k := range open {
				x := &open[k]
				x.Name, x.Sum, x.Cut = line[x.at+len("keep:"+x.Source+"/"):m[1]]+rest[:c[3]], rest[c[4]:c[5]], !wholeHash.MatchString(rest[c[4]:c[5]])
			}
			r.Name, r.Sum, r.Cut, r.Example, r.Longer = rest[:c[3]], rest[c[4]:c[5]], !wholeHash.MatchString(rest[c[4]:c[5]]), blankName.MatchString(rest[:c[3]]), open
			r.end = m[1] + c[1]
			open = nil
			out = append(out, r)
		case o != nil:
			bare()
			r.Name, r.Sum, r.Cut, r.Odd, r.Example = r.Word, rest[o[2]:o[3]], true, true, blankName.MatchString(r.Word)
			r.end = m[1] + o[1]
			out = append(out, r)
		case c != nil && !placeholder.MatchString(rest[c[4]:]): // sha256: and nothing after it, or something else, such as TODO
			bare()
			r.Bare, r.end = true, m[1]+c[1]
			out = append(out, r)
		case c != nil: // keep:notes/a.md sha256:<hash> shows how to write one
			bare()
			r.Shown, r.end = true, m[1]+c[1]
			out = append(out, r)
		default:
			open = append(open, r)
		}
	}
	bare()
	return out
}

// ErrNoBytes says that no kept bytes have that hash.
var ErrNoBytes error = ErrUnreached{errors.New("nothing that is kept has that hash")}

// Finder opens references. It remembers what it hashed, so a report with many of them is read once.
type Finder struct {
	home   *Home
	loaded map[string]*shelf
	moved  map[string]Moved // references that hold, but elsewhere than they say
	known  map[string]bool
	moves  []*claim // see claims
}

type shelf struct {
	source *Source
	all    []*arrival
	sets   map[string][]heldAs            // the same -> what the bytes are called, in each arrival that was handed them
	files  map[string][]string            // first 16 characters of the hash -> arrival/path
	rows   map[string]map[string][][]byte // object -> the same for rows, for the objects read so far
	latest map[string]map[string]string   // object -> id -> hash of its newest version
	now    map[string]kept
	good   map[string]map[string]bool // object -> rows of arrivals that are not void
	whole  bool                       // nothing is missing or unreadable
	failed map[string]string          // see onlyFailed
	newer  int                        // an arrival that a later keep stored, or 0
}

type heldAs struct {
	Member
	void bool
}

func (h *Home) Finder() *Finder {
	return &Finder{h, map[string]*shelf{}, map[string]Moved{}, map[string]bool{}, nil}
}

// Where finds what somebody wrote as one path, with the source as its first part or left out. It gives "" when
// no source has it, or more than one.
func (f *Finder) Where(path string) (source, name string) {
	names, err := f.home.Names()
	if err != nil {
		return "", ""
	}
	path = cleanName(path)
	for _, n := range names {
		rest, whole := strings.CutPrefix(path, n+"/")
		if !whole { // as add and --under write it
			rest, whole = strings.CutPrefix(path, n+":")
			rest = strings.TrimSpace(rest)
		}
		if !whole {
			rest = path
		}
		s, err := f.shelf(n)
		if err != nil || rest == "" {
			continue
		}
		has := func(p string) bool {
			return slices.ContainsFunc(s.all, func(a *arrival) bool {
				return slices.ContainsFunc(a.Set, func(m Member) bool {
					return cleanName(m.Path) == p || strings.HasSuffix(p, "/") && strings.HasPrefix(m.Path, p)
				})
			})
		}
		switch object, _, _ := strings.Cut(rest, "#"); {
		case s.source.Kind == Rows:
			if !slices.Contains(objects(s.all), object) {
				continue
			}
		case has(rest):
		case has(rest + "/"):
			rest += "/"
		default:
			continue
		}
		if whole {
			return n, rest
		}
		if source != "" {
			return "", ""
		}
		source, name = n, rest
	}
	return source, name
}

// Pasted reads what stands where the name of a source is wanted: a citation, whole or without its hash, or SOURCE/NAME. name is ""
// for the source as a whole; there says that it has something of that name.
func (f *Finder) Pasted(text string) (source, name string, there bool) {
	text = strings.TrimPrefix(strings.TrimSpace(text), "keep:")
	text, _, _ = strings.Cut(text, " sha256:")
	for _, x := range []string{text, text + "/"} { // where it is now comes first: by the old name nothing is stored
		if source, name = f.MovedTo(x); source != "" {
			return source, name, true
		}
	}
	if source, name = f.Where(text); source != "" {
		return source, name, true
	}
	i := strings.IndexAny(text, "/:")
	if i < 0 {
		i = len(text)
	}
	if !f.home.listed(text[:i]) {
		return "", "", false
	}
	return text[:i], strings.TrimSpace(strings.TrimLeft(text[i:], "/:")), false
}

// NotASource says what to ask instead, when a citation or a path stands where only the name of a source can, or gives "".
func (f *Finder) NotASource(text string) string {
	source, name, there := f.Pasted(text)
	switch ref := Cited(text); {
	case source == "":
		return ""
	case name == "":
		return "the name of the source is only " + source
	case strings.Contains(ref, " sha256:"):
		return fmt.Sprintf("that is a citation, and the source is only %s. What it stands for: keep latest %s. Whether it holds: echo %s | keep check --refs-in -", source, ShellWord(ref), ShellWord(ref))
	case !there:
		return fmt.Sprintf("the source is only %s, and it holds nothing called %q; what there is: keep latest %s", source, name, source)
	default:
		return fmt.Sprintf("the source is only %s; what was asked for is in it: %s", source, askFor(source, name))
	}
}

func (f *Finder) shelf(name string) (*shelf, error) {
	if s, ok := f.loaded[name]; ok {
		return s, nil
	}
	src, err := f.home.Open(name)
	if err != nil {
		return nil, err
	}
	all, bad, err := src.load()
	if err != nil {
		return nil, ErrUnreached{err}
	}
	s := &shelf{src, all, map[string][]heldAs{}, map[string][]string{}, map[string]map[string][][]byte{}, map[string]map[string]string{}, nil, map[string]map[string]bool{}, src.sure(all, bad), nil, 0}
	for _, a := range all {
		if a.newer {
			s.newer, s.whole = a.Arrival, false
		}
		for _, m := range a.Set {
			if len(m.SHA256) == 64 {
				s.sets[m.SHA256[:16]] = append(s.sets[m.SHA256[:16]], heldAs{m, a.void})
			}
		}
		if a.Run != nil && a.Run.Script != nil && len(a.Run.Script.SHA256) == 64 && a.Run.Script.Path != "" {
			x := a.Run.Script
			s.sets[x.SHA256[:16]] = append(s.sets[x.SHA256[:16]], heldAs{Member{Path: x.Path, SHA256: x.SHA256, At: x.At}, a.void})
		}
		for p, sum := range a.sums {
			if src.Kind == Files && len(sum) == 64 {
				s.files[sum[:16]] = append(s.files[sum[:16]], number(a.Arrival)+"/"+p)
			}
		}
	}
	f.loaded[name] = s
	return s, nil
}

// Look says more about a reference to a file whose bytes are there: false when the source it names
// has them under that name only in a void arrival.
func (f *Finder) Look(r Ref) (e *Entry, named bool, age Age) {
	x, went := f.went(r)
	if went && f.moved[r.key()].Went {
		return f.Look(x) // what is known of it is known there
	}
	e, named, age = f.look(r)
	if went { // it moved on while the old source still has it
		if _, _, there := f.look(x); there == Older || age == Doubtful {
			age = there
		}
	}
	return e, named, age
}

// Age says how what is cited stands to what latest gives under that name.
type Age int

const (
	Newest   Age = iota
	Older        // it has other bytes by now
	Doubtful     // it was read last, but is marked or was printed by a command that failed, so latest gives what was read before
)

// look is Look in the source that the reference names.
func (f *Finder) look(r Ref) (e *Entry, named bool, age Age) {
	s, err := f.shelf(r.Source)
	if err != nil || f.moved[r.key()] != (Moved{}) {
		return nil, true, Newest
	}
	if s.source.Kind == Rows {
		if s.outdated(r) {
			age = Older
		}
		return nil, s.counts(r), age
	}
	for _, m := range s.sets[r.Sum[:16]] { // the line has no line break in it, and no blank at the end
		if !m.void && cleanName(m.Path) == cleanName(r.Name) && strings.HasPrefix(m.SHA256, r.Sum) {
			r.Name = m.Path
			break
		}
	}
	a := firstWith(s.all, r.Name, r.Sum)
	if a == nil {
		var mine *kept
		for _, x := range scripts(s.all) {
			if x.Path == r.Name && strings.HasPrefix(x.SHA256, r.Sum) {
				k := kept(x)
				mine = &k
			}
		}
		if mine != nil {
			e := s.source.scriptEntry(*mine)
			if !strings.HasPrefix(newestScripts(s.all)[r.Name].SHA256, r.Sum) {
				age = Older
			}
			return &e, true, age
		}
		return nil, false, Newest
	}
	x := s.source.entry(a, r.Name, r.Sum)
	if s.failed == nil {
		s.failed = s.source.onlyFailed(s.all)
	}
	if _, sum, _ := strings.Cut(x.Ref, " sha256:"); failure(x.Run, x.Notes) == "" {
		for k, how := range s.failed {
			if strings.HasPrefix(k, sum) {
				x.Same = how
			}
		}
	}
	if !strings.HasPrefix(s.current()[r.Name].SHA256, r.Sum) {
		if age = Doubtful; s.since(r.Name, r.Sum) {
			age = Older
		}
	}
	return &x, true, age
}

// Meant settles what a reference in a text stands for: the longest name that something has. It gives
// false for a line that only shows how to write one, which takes a source that can tell: in a damaged
// one a name that is not found may be what was lost.
func (f *Finder) Meant(r Ref) (Ref, bool) {
	for _, x := range r.Longer {
		if there, _ := f.called(x); there {
			return x, true
		}
	}
	if !r.Example {
		return r, true
	}
	there, sure := f.called(r)
	return r, there || !sure
}

// called says whether the source has, or points at, something of that name, whatever its bytes, and
// whether that is sure.
func (f *Finder) called(r Ref) (there, sure bool) {
	s, err := f.shelf(r.Source)
	if err != nil {
		return false, errors.As(err, new(ErrUndeclared))
	}
	if s.source.Kind == Rows {
		_, err := s.source.rowCalled(s.all, r.Name)
		return err == nil, s.whole && (err == nil || errors.As(err, new(ErrUnreached)))
	}
	for _, a := range s.all {
		if slices.ContainsFunc(a.Set, func(m Member) bool { return cleanName(m.Path) == cleanName(r.Name) }) {
			return true, true
		}
		if a.Run != nil && a.Run.Script != nil && cleanName(a.Run.Script.Path) == cleanName(r.Name) {
			return true, true
		}
	}
	return false, s.whole
}

func (s *shelf) readRows(h *Home, object string) map[string][][]byte {
	if s.rows[object] != nil {
		return s.rows[object]
	}
	out := map[string][][]byte{}
	s.rows[object] = out
	for _, a := range s.all {
		if _, ok := a.sums[rowsPath(object)]; !ok || a.newer {
			continue
		}
		b, err := a.readKept(rowsPath(object))
		if err != nil {
			_ = h.found(s.source, "", 0)
			continue // check says so; here it is bytes that are not there
		}
		for _, l := range bytes.Split(b, []byte{'\n'}) {
			if len(bytes.TrimSpace(l)) > 0 {
				k := hash(l)[:16]
				out[k] = append(out[k], l)
			}
		}
	}
	return out
}

// ErrMisnamed says that bytes with that hash are kept, but as something else.
type ErrMisnamed struct{ Ref string } // the line that is right, or ""

func (e ErrMisnamed) Error() string {
	return "these bytes were never kept under that name; name or hash is wrong"
}

func (r Ref) key() string { return r.Source + "/" + r.Name + " " + r.Sum }

// Moved says where a reference that holds was found, when that is not where it says.
type Moved struct {
	Source  string // another one, or its own when a row is in another object by now; "" when it is where it says
	Renamed bool   // the file has another name there
	Went    bool   // its folder moved into that project
	Void    string // why the arrival it was cited from is void, or ""
}

// How says it without the name.
func (m Moved) How(r Ref) string {
	switch {
	case m.Went:
		if m.Void != "" {
			return "it holds because " + m.Source + " has it now; where it was cited from it is void: " + m.Void
		}
		return "it has moved to " + m.Source
	case m.Source == r.Source:
		return "its object has another name by now"
	case m.Renamed:
		return fmt.Sprintf("the source it names cannot be read here; found by its hash in %q, under another name", m.Source)
	}
	return fmt.Sprintf("the source it names cannot be read here; found in %q", m.Source)
}

func (f *Finder) Moved(r Ref) Moved { return f.moved[r.key()] }

// Open writes the bytes a reference stands for. Nothing is written unless they are the right ones and
// have that name in the source it names. When that source is not known here, or is damaged, others are
// looked through: a source may have been renamed, and then the hash decides for a file.
// The answer depends on nothing else that this Finder was asked.
func (f *Finder) Open(r Ref, w io.Writer) error {
	names, err := f.home.Names()
	if err != nil {
		return err
	}
	own, last := f.shelf(r.Source)
	named := false
	if last == nil {
		object := ""
		if object, last = own.open(f.home, r, w, true); last == nil {
			if object != "" {
				f.moved[r.key()] = Moved{Source: r.Source}
			} else if x, went := f.went(r); went { // void where it was, and good where it is
				_, here, _ := f.look(r)
				if _, there, _ := f.look(x); there && !here {
					if f.opensElsewhere(r, io.Discard) {
						m := f.moved[r.key()]
						_, m.Void = own.voidFor(r)
						f.moved[r.key()] = m
					}
				}
			}
			return nil
		}
		if errors.As(last, new(ErrMisnamed)) {
			if f.opensElsewhere(r, w) {
				return nil
			}
			return last
		}
		named = own.source.Kind == Files && own.has(r)
	}

	if f.opensElsewhere(r, w) {
		return nil
	}
	var elsewhere error
	never := own != nil && own.whole && !named // it can tell, and it never had them
	for _, n := range names {
		s, err := f.shelf(n)
		if n == r.Source || err != nil {
			continue
		}
		x := r
		if name := s.called(r.Sum); s.source.Kind == Files && name != "" && !s.has(r) {
			x.Name = name
		}
		to := w
		if never {
			to = io.Discard
		}
		_, err = s.open(f.home, x, to, false)
		switch {
		case err == nil && never:
			return ErrMisnamed{reference(n, x.Name, r.Sum)}
		case err == nil:
			if !named {
				f.moved[r.key()] = Moved{Source: n, Renamed: x.Name != r.Name}
			}
			return nil
		case errors.As(err, new(ErrMisnamed)):
			elsewhere = err
		case !errors.Is(err, ErrNoBytes):
			last = err
		}
	}
	if last != nil && !errors.Is(last, ErrNoBytes) && !errors.As(last, new(ErrUndeclared)) {
		return last
	}
	if elsewhere != nil {
		return elsewhere
	}
	if own != nil && len(own.source.cloud) > 0 {
		return ErrNotHere{fmt.Errorf("it cannot be checked now: something in %s is only in the cloud, and this program cannot read it", r.Source)}
	}
	if own != nil && len(own.source.coming) > 0 {
		return ErrNotHere{fmt.Errorf("it cannot be checked now: something that another computer stored in %s is not here whole yet", r.Source)}
	}
	if errors.As(last, new(ErrUndeclared)) {
		return ErrNotHere{fmt.Errorf("this computer knows no source %q, and nothing that is kept here has that hash", r.Source)}
	}
	return ErrNoBytes
}

// ErrNotHere says that nobody can tell now, on this computer, whether a reference holds.
type ErrNotHere struct{ Err error }

func (e ErrNotHere) Error() string { return e.Err.Error() }
func (e ErrNotHere) Unwrap() error { return ErrUnreached{e.Err} }

// opensElsewhere tries the project that a file moved into. The source it was cited from may still be there, and may never have
// had the bytes.
func (f *Finder) opensElsewhere(r Ref, w io.Writer) bool {
	x, ok := f.went(r)
	if !ok {
		return false
	}
	s, err := f.shelf(x.Source)
	if err == nil {
		_, err = s.open(f.home, x, w, false)
	}
	if err == nil {
		f.moved[r.key()] = Moved{Source: x.Source, Went: true}
	}
	return err == nil
}

// went gives the reference by which a file is cited since it moved into a project.
func (f *Finder) went(r Ref) (Ref, bool) {
	names, _ := f.home.Names()
	for _, n := range names {
		s, err := f.shelf(n)
		if err != nil || !s.source.project {
			continue
		}
		for _, m := range s.sets[r.Sum[:16]] {
			if m.Was != "" && cleanName(m.Was) == cleanName(r.Source+"/"+r.Name) && strings.HasPrefix(m.SHA256, r.Sum) {
				return Ref{Source: n, Name: m.Path, Sum: r.Sum}, true
			}
		}
		for _, w := range f.anywhere(r.Source + "/" + r.Name) {
			if x := (Ref{Source: n, Name: w.name, Sum: r.Sum}); w.project == n && s.has(x) { // these very bytes are there
				return x, true
			}
		}
	}
	return r, false
}

// Void says of a reference that Look finds only in void arrivals which one that is, and why it is void.
func (f *Finder) Void(r Ref) (text, why string) {
	if x, went := f.went(r); went && f.moved[r.key()].Went {
		r = x
	}
	s, err := f.shelf(r.Source)
	if err != nil {
		return "it is kept under that name only in an arrival that is void", ""
	}
	found, why := s.voidFor(r)
	if len(found) == 0 {
		return "it is kept under that name only in an arrival that is void", ""
	}
	more := ""
	if n := len(found) - 1; n > 0 {
		more = fmt.Sprintf("; void too, and with the same: %d more", n)
	}
	return fmt.Sprintf("it is kept under that name only in arrival %d of %s, which %s calls void: %s%s", found[0], r.Source, filepath.Base(s.source.yaml()), why, more), why
}

// voidFor gives the void arrivals that have these bytes under this name, and what the declaration says of the first.
func (s *shelf) voidFor(r Ref) (found []int, why string) {
	for _, a := range s.all {
		if !a.void || !s.brought(a, r) {
			continue
		}
		if found = append(found, a.Arrival); len(found) > 1 {
			continue
		}
		for _, v := range s.source.Void {
			if v.Arrival == a.Arrival {
				why = cmp.Or(strings.Join(strings.Fields(v.Why), " "), "no reason is given")
				break
			}
		}
	}
	return found, why
}

// brought says that this arrival has the bytes under this name.
func (s *shelf) brought(a *arrival, r Ref) bool {
	if s.source.Kind == Rows {
		for i := strings.LastIndexByte(r.Name, '#'); i > 0; i = strings.LastIndexByte(r.Name[:i], '#') {
			if marks, _ := a.marks(r.Name[:i]); marks[r.Sum[:16]] {
				return true
			}
		}
		return false
	}
	is := func(name, sum string) bool {
		return cleanName(name) == cleanName(r.Name) && strings.HasPrefix(sum, r.Sum)
	}
	return a.Run != nil && a.Run.Script != nil && is(a.Run.Script.Path, a.Run.Script.SHA256) ||
		slices.ContainsFunc(a.Set, func(m Member) bool { return is(m.Path, m.SHA256) })
}

// has says that a source of files kept these bytes under this name, void or not.
func (s *shelf) has(r Ref) bool {
	return slices.ContainsFunc(s.sets[r.Sum[:16]], func(m heldAs) bool {
		return cleanName(m.Path) == cleanName(r.Name) && strings.HasPrefix(m.SHA256, r.Sum)
	})
}

// called gives a name under which a source of files has these bytes, or "".
func (s *shelf) called(sum string) string {
	for _, m := range s.sets[sum[:16]] {
		if strings.HasPrefix(m.SHA256, sum) {
			return m.Path
		}
	}
	return ""
}

// open gives the bytes when they have that name here. For a row it says which object has it, if
// that is another one than the reference says; these are only looked through when all is true.
func (s *shelf) open(h *Home, r Ref, w io.Writer, all bool) (object string, err error) {
	if s.source.Kind == Rows {
		return s.openRow(h, r, w, all)
	}
	// A later keep may have given these bytes that name; one that another source cannot have is not asked about.
	if s.newer > 0 && !s.has(r) && (all || len(s.files[r.Sum[:16]]) > 0) {
		return "", s.source.newerError(s.newer)
	}
	if name := s.called(r.Sum); name != "" && !s.has(r) {
		return "", ErrMisnamed{reference(s.source.Name, name, r.Sum)}
	}
	bad := false
	var forgot error
	for _, at := range s.files[r.Sum[:16]] {
		p := s.source.kept(at)
		if sum, err := hashFile(p); err != nil || !strings.HasPrefix(sum, r.Sum) {
			if why := s.source.away(at); err != nil && why != "" {
				return "", ErrNotHere{fmt.Errorf("%s keeps it, but it cannot be checked now: %s", s.source.Name, why)}
			}
			bad = true
			if i, e := os.Stat(p); e == nil {
				forgot = errors.Join(forgot, h.found(s.source, at, i.Size()))
			}
			continue
		}
		if w == io.Discard {
			return "", nil
		}
		k, err := os.Open(p)
		if err != nil {
			return "", err
		}
		defer k.Close()
		_, err = io.Copy(w, k)
		return "", err
	}
	if bad {
		return "", errors.Join(fmt.Errorf("%s keeps it, but its bytes are missing or were changed; run keep check %s", s.source.Name, s.source.Name), forgot)
	}
	return "", ErrNoBytes
}

func (s *shelf) openRow(h *Home, r Ref, w io.Writer, all bool) (object string, err error) {
	wrong := ""
	try := func(o string) []byte {
		for _, l := range s.readRows(h, o)[r.Sum[:16]] {
			if !strings.HasPrefix(hash(l), r.Sum) {
				continue
			}
			for i := strings.LastIndexByte(r.Name, '#'); i >= 0; i = strings.LastIndexByte(r.Name[:i], '#') { // both may hold a #
				if (r.Name[:i] == o || all && !s.whole) && s.isCalled(l, r.Name[i+1:]) {
					return l
				}
			}
			if wrong == "" {
				wrong = reference(s.source.Name, o+"#"+s.nameOf(l), hash(l))
			}
		}
		return nil
	}
	known := objects(s.all)
	for i := strings.LastIndexByte(r.Name, '#'); i > 0; i = strings.LastIndexByte(r.Name[:i], '#') {
		if o := r.Name[:i]; slices.Contains(known, o) {
			if l := try(o); l != nil {
				_, err := w.Write(append(l[:len(l):len(l)], '\n'))
				return "", err
			}
		}
	}
	if all {
		for _, o := range known { // the right line for a wrong one; and in a damaged source nobody can tell what the object was called
			if l := try(o); l != nil {
				_, err := w.Write(append(l[:len(l):len(l)], '\n'))
				return o, err
			}
		}
	}
	if all && s.newer > 0 {
		return "", s.source.newerError(s.newer)
	}
	if wrong != "" {
		return "", ErrMisnamed{wrong}
	}
	return "", ErrNoBytes
}

// ids gives the fields that make the id of a row, by the declaration of today and by any before it.
func (s *shelf) ids() (out [][]string) {
	out = append(out, s.source.ID)
	for _, a := range s.all {
		if !slices.ContainsFunc(out, func(x []string) bool { return slices.Equal(x, a.Declared.ID) }) {
			out = append(out, a.Declared.ID)
		}
	}
	return out
}

func (s *shelf) nameOf(line []byte) string { return row{line: line}.name(s.source.ID) }

// isCalled says whether a row has this id, also when the id is written in another way: 7.0 for 7.
func (s *shelf) isCalled(line []byte, id string) bool {
	id = cleanName(id)
	for _, fields := range s.ids() {
		if cleanName(row{line: line}.name(fields)) == id {
			return true
		}
		var m map[string]json.RawMessage
		if parts := strings.Split(id, ","); json.Unmarshal(line, &m) == nil && len(parts) == len(fields) {
			same := true
			for i, k := range fields {
				v, ok := m[k]
				p := json.RawMessage(parts[i])
				same = same && ok && (value(v) == "s"+parts[i] || len(p) > 0 && json.Valid(p) && value(v) == value(p))
			}
			if same {
				return true
			}
		}
	}
	return false
}

// cleanName is a name as a reference writes it, on one line.
func cleanName(name string) string {
	return strings.TrimRight(strings.NewReplacer("\n", " ", "\r", " ").Replace(name), " \t\u00a0")
}

// outdated says whether the row has a newer version.
func (s *shelf) outdated(r Ref) bool {
	for i := strings.LastIndexByte(r.Name, '#'); i > 0; i = strings.LastIndexByte(r.Name[:i], '#') {
		o := r.Name[:i]
		if s.latest[o] == nil {
			s.latest[o] = map[string]string{}
			past, err := s.source.allOf(s.all, o)
			if err != nil {
				continue // what is newest is not known; check says why
			}
			rows, _ := currentRows(past)
			newest := map[string]string{}
			for _, x := range rows {
				newest[x.id] = hash(x.line)
			}
			for _, p := range past {
				for _, x := range p.rows {
					s.latest[o][hash(x.line)[:16]] = newest[x.id]
				}
			}
		}
		if sum := s.latest[o][r.Sum[:16]]; sum != "" {
			return !strings.HasPrefix(sum, r.Sum)
		}
	}
	return false
}

// namesOf gives, by hash, what the bytes were called, the first name first.
func namesOf(all []*arrival) map[string][]string {
	out := map[string][]string{}
	for _, a := range all {
		if a.void {
			continue
		}
		for _, m := range a.Set {
			if !slices.Contains(out[m.SHA256], m.Path) {
				out[m.SHA256] = append(out[m.SHA256], m.Path)
			}
		}
	}
	return out
}

// Placeholder says that a name is what a manual writes where a name belongs.
func Placeholder(name string) bool { return noPlace.MatchString(name) }

// Known says whether there is a source of that name, also when it cannot be read: that is said elsewhere.
func (f *Finder) Known(name string) bool {
	is, ok := f.known[name]
	if !ok {
		_, err := f.shelf(name)
		is = err == nil || !errors.As(err, new(ErrUndeclared))
		f.known[name] = is
	}
	return is
}

// counts says whether an arrival that is not void brought this row, or saw it again.
func (s *shelf) counts(r Ref) bool {
	if !s.whole { // the arrival that brought it again may be the one that is lost
		return true
	}
	mark := r.Sum[:16]
	for i := strings.LastIndexByte(r.Name, '#'); i > 0; i = strings.LastIndexByte(r.Name[:i], '#') {
		o := r.Name[:i]
		if s.good[o] == nil {
			s.good[o] = map[string]bool{}
			for _, a := range s.all {
				if a.void {
					continue
				}
				marks, whole := a.marks(o)
				maps.Copy(s.good[o], marks)
				if !whole {
					s.good[o][""] = true // damaged, so nobody can tell; check says so
				}
			}
		}
		if s.good[o][mark] || s.good[o][""] {
			return true
		}
	}
	return false
}

// marks gives the rows of an object that this arrival brought or saw again, by the start of their hash.
func (a *arrival) marks(object string) (out map[string]bool, whole bool) {
	out, whole = map[string]bool{}, true
	for _, p := range []string{rowsPath(object), seenPath(object)} {
		if a.sums[p] == "" {
			continue
		}
		b, err := a.readKept(p)
		if err != nil {
			whole = false
			continue
		}
		for _, l := range bytes.Split(b, []byte{'\n'}) {
			switch {
			case len(l) == 0: // behind the last line break
			case p == seenPath(object):
				out[string(l)] = true
			default:
				out[hash(l)[:16]] = true
			}
		}
	}
	return out, whole
}
