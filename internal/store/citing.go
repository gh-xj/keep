package store

import (
	"errors"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// Asked is an original whose citations are looked for. "Cited nowhere" is taken for leave to change something, so
// the search does not depend on reading a citation as one: it looks for the hashes and for the name, however the
// two are written. One place too many costs a look; one too few leaves a mistake standing.
type Asked struct {
	f       *Finder
	ref     Ref
	rows    bool
	name    *regexp.Regexp
	within  *regexp.Regexp      // the folders above it, or its object
	sums    map[string][]string // first 12 characters -> whole hashes, or as much of one as the question has
	Damaged bool                // it is cited by its hash, and cannot be opened any more
	Lost    bool                // some of what that source keeps cannot be read, and its hashes are not looked for
	held    map[string]bool     // what Open said, since many places cite the same
	Also    []string            // other names of the same bytes in that source; a citation without a hash may use one
}

// Place is one mention in a text. How is empty for a citation of these bytes under this name.
type Place struct {
	Line int
	How  string
	At   int // the byte in that line
}

// ways to cite, the best first: a line is named once, for the best one in it.
var ways = []string{"", "with another hash", "without a hash", "under another name", "only its hash", "the folder or object it is in"}

const dressing = "[ \\t\\r\\x{a0}\\x{3000}>*#|`_(（)）\\[\\],;\"'+-]*" // what may stand between a name and its hash, in a table or a quote

var (
	itsHash   = regexp.MustCompile(`^` + dressing + `(?:\n` + dressing + `)?(?:(?i:sha[-_ ]?256)[^0-9A-Za-z]{0,4}([0-9A-Za-z]*)|([0-9A-Fa-f]{12,}))`)
	coloured  = regexp.MustCompile("\x1b\\[[0-9;]*m$")
	gaps      = regexp.MustCompile(`\s+`)
	hashToken = regexp.MustCompile(`[0-9a-fA-F]{12,}`)
	strict    = regexp.MustCompile(`^` + refRule.String())
	ends      = regexp.MustCompile("^[.,:;]?(?:$|[\\s`\"'*_)）\\]>|<。，、；：」』”’])")
	goesOn    = regexp.MustCompile(`^(?:[0-9A-Za-z]|[-_.~@%][0-9A-Za-z]|[/\\／][\pL\pN_.-])`) // the name is a longer one
)

// Citing makes the question, or says that there is no such original: a mistake must not read as "nowhere".
func (f *Finder) Citing(r Ref) (*Asked, error) {
	a := &Asked{f: f, ref: r, sums: map[string][]string{}, held: map[string]bool{}}
	want := func(sum string) { a.sums[sum[:12]] = append(a.sums[sum[:12]], sum) }
	s, err := f.shelf(r.Source)
	if err == nil {
		a.rows = s.source.Kind == Rows
	} else if r.Sum == "" {
		return nil, err
	}
	switch {
	case r.Sum != "":
		if err := f.Open(r, io.Discard); err != nil {
			there, _ := f.called(r)
			if s == nil || errors.As(err, new(ErrMisnamed)) || !a.rows && s.called(r.Sum) == "" || a.rows && (s.whole || !there) {
				return nil, unreached(err)
			}
			a.Damaged = true
		}
		want(r.Sum)
	case a.rows:
		known := false
		for _, o := range objects(s.all) {
			id, one := strings.CutPrefix(r.Name, o+"#")
			if !one && !covers(r.Name, o) {
				continue
			}
			for _, versions := range s.readRows(f.home, o) {
				for _, l := range versions {
					if !one || s.isCalled(l, id) {
						known = true
						want(hash(l))
					}
				}
			}
		}
		if !known {
			return nil, ErrUnreached{s.source.nothing(r.Name)}
		}
	default:
		held := func(name, sum string) {
			if covers(r.Name, name) && len(sum) == 64 {
				want(sum)
			}
		}
		for _, x := range s.all {
			for _, m := range x.Set {
				held(m.Path, m.SHA256)
			}
			if x.Run != nil && x.Run.Script != nil {
				held(x.Run.Script.Path, x.Run.Script.SHA256)
			}
			if x.Pointers != nil {
				for _, p := range x.Pointers.Files {
					held(p.Path, p.SHA256)
				}
			}
		}
		if len(a.sums) == 0 {
			return nil, ErrUnreached{s.source.nothing(r.Name)}
		}
	}
	a.Lost = r.Sum == "" && !s.whole
	if s != nil && !a.rows && !strings.HasSuffix(r.Name, "/") {
		for _, x := range s.all {
			for _, m := range x.Set {
				if other := cleanName(m.Path); a.wanted(m.SHA256) && other != cleanName(r.Name) && !slices.Contains(a.Also, "keep:"+r.Source+"/"+other) {
					a.Also = append(a.Also, "keep:"+r.Source+"/"+other)
				}
			}
		}
	}
	head := `^(?i:keep(?:[ \t\x{a0}]*[:：∶﹕]` + wrap + open + `|[ \t]+(?:latest|diff)[ \t]+` + open + `|[ \t]+))(?i:` + regexp.QuoteMeta(r.Source) + `)(?:[/／\\]|[` + "`" + `"']?[ \t:]+[` + "`" + `"']?)` + wrap
	stem := strings.TrimSuffix(r.Name, "/")
	end := ""
	if stem != r.Name {
		end = `[/／\\]?`
	}
	if a.name, err = regexp.Compile(head + anyForm(stem) + end); err != nil {
		return nil, err
	}
	var above []string
	if o, _, one := strings.Cut(stem, "#"); a.rows && one {
		above = append(above, anyForm(o))
	} else if !a.rows {
		for i := strings.LastIndexByte(stem, '/'); i > 0; i = strings.LastIndexByte(stem[:i], '/') {
			above = append(above, anyForm(stem[:i])+`[/／\\]?`)
		}
	}
	if len(above) > 0 {
		a.within, err = regexp.Compile(head + `(?:` + strings.Join(above, "|") + `)`)
	}
	return a, err
}

const (
	wrap = `(?:[ \t\r]*\n[ \t>*#|/;%]*)?` // a long name goes on in the next line
	open = "[ \t\u00a0/`*_\"'(\\[]*"      // keep: `work/...`
)

// anyForm makes the expression for a name as people, editors and file systems write it. A part of it can look like an escape,
// as in page=10.html or a%20b.txt; where a text has its escapes undone, that is undone too.
func anyForm(name string) string {
	forms := []string{escaped(name)}
	v := &view{text: name}
	for range 2 { // what is undone twice; the first time is in escaped
		if v = v.rewrite(undo); v == nil {
			break
		}
		if form := escaped(v.text); !slices.Contains(forms, form) {
			forms = append(forms, form)
		}
	}
	return `(?:` + strings.Join(forms, "|") + `)`
}

// escaped lets each part of a name that looks like an escape stand for itself, or for what it would be.
func escaped(name string) string {
	var b strings.Builder
	last := 0
	for i := 0; i < len(name); {
		n, as := 0, ""
		for i+n < len(name) { // é is two of them
			more, is := undo(name[i+n:])
			if more == 0 {
				break
			}
			n, as = n+more, as+is
		}
		if n == 0 {
			i++
			continue
		}
		b.WriteString(plainForm(name[last:i]) + `(?:` + plainForm(name[i:i+n]) + `|` + plainForm(as) + `)`)
		i += n
		last = i
	}
	return b.String() + plainForm(name[last:])
}

func plainForm(name string) string {
	var b strings.Builder
	all := []rune(gaps.ReplaceAllString(name, " "))
	for i, c := range all {
		switch {
		case c == ' ':
			b.WriteString(`(?:[ \t\r\x{a0}]+|[ \t\r]*\n[ \t>*#|/;%]*|\+)`) // the last one as a form sends it
		case c == '/':
			b.WriteString(`[/／\\]` + wrap)
		case c == '-':
			b.WriteString(`[-‐‑–—]`)
		case strings.ContainsRune("(（", c):
			b.WriteString(`[(（]`)
		case strings.ContainsRune(")）", c):
			b.WriteString(`[)）]`)
		case strings.ContainsRune(`'‘’`, c):
			b.WriteString(`['‘’]`)
		case strings.ContainsRune(`"“”`, c):
			b.WriteString(`["“”]`)
		case unicode.Is(unicode.Mn, c): // read with the letter before it
		case i+1 < len(all) && unicode.Is(unicode.Mn, all[i+1]), c >= 0xc0 && c < 0x250, c >= 0x1e00 && c < 0x1f00:
			b.WriteString(`(?:` + regexp.QuoteMeta(string(c)) + `\p{Mn}*|[a-zA-Z]\p{Mn}+|[\x{c0}-\x{24f}\x{1e00}-\x{1eff}])`) // é in one piece or in two
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
			if c >= 0x2e80 && i+1 < len(all) {
				b.WriteString(wrap)
			}
		}
	}
	return b.String()
}

// covers says that a question for this name, folder or object means that one too.
func covers(asked, name string) bool {
	asked, name = cleanName(asked), cleanName(name)
	return name == asked || strings.HasSuffix(asked, "/") && strings.HasPrefix(name, asked)
}

// holds says that there is such an original, and that it is whole.
func (a *Asked) holds(r Ref) bool {
	ok, known := a.held[r.Source+"/"+r.Name+" "+r.Sum]
	if !known {
		ok = a.f.Open(r, io.Discard) == nil
		a.held[r.Source+"/"+r.Name+" "+r.Sum] = ok
	}
	return ok
}

func (a *Asked) wanted(token string) bool {
	if len(token) < 12 {
		return false
	}
	var first [12]byte // this is asked at every place where a hash could begin
	for i := range first {
		if first[i] = token[i]; first[i] >= 'A' && first[i] <= 'Z' {
			first[i] |= 0x20
		}
	}
	near := a.sums[string(first[:])]
	if near == nil {
		return false
	}
	token = strings.ToLower(token[:min(len(token), 64)])
	return slices.ContainsFunc(near, func(s string) bool {
		return strings.HasPrefix(s, token) || strings.HasPrefix(token, s)
	})
}

// In finds the places in one text, in order. The text is searched as it stands, and again with what JSON, HTML,
// links, mail and Markdown make of a citation undone.
func (a *Asked) In(text string) (out []Place) {
	var starts []int // of the lines
	best := map[int]Place{}
	for v := range views(text) {
		a.in(v.text, func(at int, how string) {
			at = v.origin(at)
			if starts == nil {
				starts = append(starts, 0)
				for i := range len(text) {
					if text[i] == '\n' {
						starts = append(starts, i+1)
					}
				}
			}
			n, found := slices.BinarySearch(starts, at)
			if found {
				n++
			}
			if old, ok := best[n]; !ok || slices.Index(ways, how) < slices.Index(ways, old.How) {
				best[n] = Place{n, how, at - starts[n-1]}
			}
		})
	}
	for _, p := range best {
		out = append(out, p)
	}
	slices.SortFunc(out, func(x, y Place) int { return x.Line - y.Line })
	return out
}

func alnum(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' || c >= '0' && c <= '9' }
func isHex(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'f' || c >= '0' && c <= '9' }

func (a *Asked) in(text string, add func(at int, how string)) {
	folder := strings.HasSuffix(a.ref.Name, "/")
	object := a.rows && !strings.Contains(a.ref.Name, "#")
	mine := map[int]bool{} // where a hash begins that stands behind the very name
	for i := 0; i+4 < len(text); i++ {
		if text[i]|0x20 != 'k' || i > 0 && alnum(text[i-1]) && !coloured.MatchString(text[max(0, i-24):i]) || !strings.EqualFold(text[i:i+4], "keep") {
			continue
		}
		here := text[i:min(len(text), i+8192)]
		if n := strings.Index(here[4:], "keep:"); n >= 0 { // the next one is no part of this one
			here = here[:4+n]
		}
		m := a.name.FindStringIndex(here)
		if m == nil {
			if a.within != nil {
				if m := a.within.FindStringIndex(here); m != nil && ends.MatchString(here[m[1]:]) {
					add(i, "the folder or object it is in")
				}
			}
			continue
		}
		rest := here[m[1]:]
		if bare := folder && !strings.ContainsAny(here[m[1]-1:m[1]], `/\`) && !strings.HasSuffix(here[:m[1]], "／"); bare || !folder {
			if goesOn.MatchString(rest) {
				continue
			}
			if bare {
				add(i, "without a hash")
				continue
			}
		}
		h := itsHash.FindStringSubmatchIndex(rest)
		if h != nil && h[2] < 0 { // no word before it, as in a table: it counts when it is the right one
			if h[2], h[3] = h[4], h[5]; !a.wanted(rest[h[2]:h[3]]) {
				h = nil
			}
		}
		if s := strict.FindStringSubmatch(here); s != nil && h == nil && cleanName(s[2]) != cleanName(a.ref.Name) {
			// a longer name with its hash, as "ch 1.txt" is for "ch"; when the hash is wanted, it is found below
			longer := Ref{Source: s[1], Name: s[2], Sum: s[3]}
			if there, _ := a.f.called(longer); a.wanted(s[3]) || there && a.holds(longer) {
				continue
			}
			if object && strings.HasPrefix(rest, "#") || folder {
				add(i, "with another hash")
				continue
			}
		}
		switch {
		case h == nil || h[2] == h[3] || strings.Trim(strings.ToLower(rest[h[2]:h[3]]), "0123456789abcdef") != "":
			add(i, "without a hash")
		case a.wanted(rest[h[2]:h[3]]):
			mine[i+m[1]+h[2]] = true
			add(i, "")
		case a.ref.Sum != "" && h[3]-h[2] >= 16 && a.holds(Ref{Source: a.ref.Source, Name: a.ref.Name, Sum: strings.ToLower(rest[h[2]:h[3]])}):
			// another version
		default:
			add(i, "with another hash")
		}
	}
	for i := 0; i < len(text); i++ {
		end := i
		for end < len(text) && isHex(text[end]) {
			end++
		}
		for ; i+12 <= end; i++ { // also where something is glued to it, as in sha256%3Afadf...
			if !a.wanted(text[i:end]) {
				continue
			}
			if !mine[i] {
				a.byHash(text, i, add)
			}
			break
		}
		i = end
	}
}

// byHash names a place that has the hash, and not behind the very name.
func (a *Asked) byHash(text string, hash int, add func(at int, how string)) {
	at, how := hash, "only its hash"
	from := max(0, hash-400)
	before := text[from:hash]
	if all := loosely.FindAllStringSubmatchIndex(before, -1); len(all) > 0 {
		l := all[len(all)-1]
		if named := before[l[1]:]; l[4] < l[5] && !hashToken.MatchString(named) && strings.Count(named, "\n") < 2 {
			at, how = from+l[0], "under another name"
			if m := a.name.FindStringIndex(before[l[0]:]); m != nil && (strings.HasSuffix(a.ref.Name, "/") || !goesOn.MatchString(before[l[0]+m[1]:])) { // (version of 3 May, sha256:...)
				how = ""
			}
			o, _, _ := strings.Cut(a.ref.Name, "#")
			if strings.EqualFold(before[l[2]:l[3]], a.ref.Source) && (a.rows && strings.HasPrefix(named, o+"#") || strings.HasSuffix(a.ref.Name, "/") && strings.HasPrefix(named, a.ref.Name)) {
				how = ""
			}
		}
	}
	add(at, how)
}
