package store

import (
	"errors"
	"io"
	"iter"
	"net/url"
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
	others  map[string]bool     // SOURCE/NAME that has the number in it: is there such an original
	Moved   []string            // names of other bytes that came from the same address
	numbers []string            // what in its name is a number of its own, such as that of a mail
	pages   []string            // the addresses it came from, as page has them
	Also    []string            // other names of the same bytes in that source; a citation without a hash may use one
}

// Place is one mention in a text. How is empty for a citation of these bytes under this name.
type Place struct {
	Line int
	How  string
	At   int // the byte in that line
}

// ways to cite, the best first: a line is named once, for the best one in it.
var ways = []string{"", "with another hash", "without a hash", "under another name", "cut short, may be it", "only its hash", "only its number", "only its address", Whole}

// Whole is a mention of everything in a folder or an object. It cites no part of it.
const Whole = "the folder or object it is in"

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
	a := &Asked{f: f, ref: r, sums: map[string][]string{}, held: map[string]bool{}, others: map[string]bool{}}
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
				if other := cleanName(m.Path); m.Bytes > 0 && a.wanted(m.SHA256) && other != cleanName(r.Name) && !slices.Contains(a.Also, "keep:"+r.Source+"/"+other) {
					a.Also = append(a.Also, "keep:"+r.Source+"/"+other)
				}
			}
		}
	}
	if s != nil {
		a.traces(s)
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

// everybodys is a name that says nothing about what is in the file.
var everybodys = regexp.MustCompile(`(?i)^(?:page|index|output|out|result|results|data|file|download|text|content|response|main|default|untitled|screenshot|readme)[-_ ]?[0-9]{0,2}(?:\.[a-z0-9]{1,5}){0,2}$`)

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
	var named [][2]int     // where the very name stands, of whatever version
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
			if a.cutShort(here) {
				add(i, "cut short, may be it")
				continue
			}
			if a.within != nil {
				if m := a.within.FindStringIndex(here); m != nil && (ends.MatchString(here[m[1]:]) || strings.HasPrefix(here[m[1]:], "…") || strings.HasPrefix(here[m[1]:], "...")) {
					add(i, Whole)
				}
			}
			continue
		}
		named = append(named, [2]int{i, i + m[1]})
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
	for _, x := range a.numbers {
		for i := range places(text, x) {
			if i > 0 && alnum(text[i-1]) || i+len(x) < len(text) && alnum(text[i+len(x)]) {
				continue
			}
			n, _ := slices.BinarySearchFunc(named, i+1, func(n [2]int, at int) int { return n[0] - at }) // the first that begins behind it
			if n > 0 && i < named[n-1][1] || a.another(text[max(0, i-300):], min(i, 300)) {
				continue
			}
			add(i, "only its number")
		}
	}
	for _, x := range a.pages {
		for i := range places(text, x[strings.IndexByte(x, '/'):]) { // the host can be in capitals
			from := i - strings.IndexByte(x, '/')
			if from >= 0 && strings.EqualFold(text[from:i], x[:i-from]) && pageBefore(text[:from]) && !goesOnAs(text[from+len(x):]) {
				add(from, "only its address")
			}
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
	if how == "only its hash" || how == "under another name" {
		if strings.HasPrefix(nothingHash, strings.ToLower(text[hash:hash+12])) { // that of every empty file
			return
		}
	}
	add(at, how)
}

const nothingHash = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

var (
	longNumber = regexp.MustCompile(`[0-9a-fA-F]{12,}`)
	aDay       = regexp.MustCompile(`^(?:19|20)[0-9]{2}(?:0[1-9]|1[0-2])(?:0[1-9]|[12][0-9]|3[01])[0-9]*$`) // with its time or without
	short      = regexp.MustCompile("^(?i:keep(?:[:：∶﹕]" + open + `|[ \t]+latest[ \t]+)([a-z0-9-]+))(?:/|[ \t]+)` + "['\"]?" + `([^\n"<>|` + "`" + `]{3,300}?)(?:…|\.{3})([^\s"'<>|` + "`" + `]*)`)
	inCitation = regexp.MustCompile("(?i:keep):([a-z0-9-]+)/([^\\s\"'<>|`]*)$")
	restOfName = regexp.MustCompile("^[^\\s\"'<>|`)\\]]*")
	onward     = regexp.MustCompile(`^(?:[0-9A-Za-z_%~=-]|/+[0-9A-Za-z_%~-]|\.[0-9A-Za-z])`) // the address is a longer one
)

// traces collects what else than its name and hash leads to an original: a number in its name, and the address it came from.
func (a *Asked) traces(s *shelf) {
	if _, id, one := strings.Cut(a.ref.Name, "#"); a.rows && one {
		if len(id) >= 8 && strings.ContainsAny(id, "0123456789") && !aDay.MatchString(id) {
			a.numbers = append(a.numbers, id)
		}
	} else if !a.rows && !strings.HasSuffix(a.ref.Name, "/") {
		for _, x := range longNumber.FindAllString(a.ref.Name[strings.LastIndexByte(a.ref.Name, '/')+1:], -1) {
			if strings.ContainsAny(x, "0123456789") && !aDay.MatchString(x) && !slices.Contains(a.numbers, x) {
				a.numbers = append(a.numbers, x)
			}
		}
	}
	if a.rows || strings.HasSuffix(a.ref.Name, "/") {
		return
	}
	type came struct{ name, page, sum string }
	var all []came
	for _, x := range s.all {
		for _, m := range x.Set {
			from := m.Notes["from"]
			if from == "" {
				from = x.Notes["from"]
			}
			if p := page(from); p != "" {
				all = append(all, came{cleanName(m.Path), p, m.SHA256})
			}
		}
	}
	for _, x := range all {
		if a.wanted(x.sum) && !slices.Contains(a.pages, x.page) {
			a.pages = append(a.pages, x.page)
			if plain, err := url.PathUnescape(x.page); err == nil && plain != x.page {
				a.pages = append(a.pages, plain)
			}
		}
	}
	for _, x := range all {
		if other := "keep:" + s.source.Name + "/" + x.name; slices.Contains(a.pages, x.page) && !a.wanted(x.sum) && x.name != cleanName(a.ref.Name) && !slices.Contains(a.Moved, other) {
			a.Moved = append(a.Moved, other)
		}
	}
}

// page writes an address so that two people write it the same: without https://, www. and a / at its end. A bare host is
// no page: everybody names it.
func page(address string) string {
	_, rest, ok := strings.Cut(address, "://")
	if !ok || !strings.HasPrefix(strings.ToLower(address), "http") {
		return ""
	}
	host, path, _ := strings.Cut(strings.TrimRight(rest, "/"), "/")
	if path == "" {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(host), "www.") + "/" + path
}

// pageBefore says that what stands before a host is not part of a longer one.
func pageBefore(before string) bool {
	if n := len(before); n >= 4 && strings.EqualFold(before[n-4:], "www.") {
		before = before[:n-4]
	}
	return before == "" || !alnum(before[len(before)-1]) && before[len(before)-1] != '-' && before[len(before)-1] != '.'
}

// another says that what stands there is in the citation of an original that there is, and that is not this one.
func (a *Asked) another(text string, at int) bool {
	m := inCitation.FindStringSubmatch(text[:at])
	if m == nil {
		return false
	}
	name := strings.TrimRight(m[2]+restOfName.FindString(text[at:]), ".,;:!?*_")
	key := m[1] + "/" + name
	is, known := a.others[key]
	if !known {
		is, _ = a.f.called(Ref{Source: strings.ToLower(m[1]), Name: name})
		a.others[key] = is
	}
	return is
}

func goesOnAs(rest string) bool {
	return onward.MatchString(rest) || len(rest) > 1 && rest[0] == '?' && alnum(rest[1]) && !strings.HasPrefix(rest, "?utm_") // another page
}

// places gives where a text stands in another one.
func places(text, x string) iter.Seq[int] {
	return func(yield func(int) bool) {
		for from := 0; ; {
			i := strings.Index(text[from:], x)
			if i < 0 || !yield(from+i) {
				return
			}
			from += i + 1
		}
	}
}

// cutShort says that this mention ends in dots, and that its name begins as the one asked for does.
func (a *Asked) cutShort(here string) bool {
	m := short.FindStringSubmatch(here)
	if m == nil || !strings.EqualFold(m[1], a.ref.Source) || len(m[2]) >= len(a.ref.Name) || !strings.HasPrefix(a.ref.Name, m[2]) {
		return false
	}
	if end := strings.TrimRight(m[3], ".,;:!?)]}*_"); strings.HasPrefix(end, "/") || strings.HasSuffix(m[2], "/") { // visa/.../page.html
		return len(end) > 1 && strings.HasSuffix(a.ref.Name, end)
	}
	return true
}

// Words gives what to search for by hand: the last part of its name, its number and its address.
func (a *Asked) Words() (out []string) {
	object, id, one := strings.Cut(a.ref.Name, "#")
	name := strings.TrimSuffix(object, "/")
	name = name[strings.LastIndexByte(name, '/')+1:]
	if a.rows && one {
		if len(a.numbers) == 0 {
			name += "#" + id
		} else {
			name = id
		}
	} else {
		name = a.ref.Name[strings.LastIndexByte(strings.TrimSuffix(a.ref.Name, "/"), '/')+1:]
		name = strings.TrimSuffix(name, "/")
	}
	if m := everybodys.FindString(name); m != "" && !a.rows { // the folder says more
		if above := strings.Split(strings.TrimSuffix(a.ref.Name, "/"), "/"); len(above) > 1 {
			name = above[len(above)-2]
		}
	}
	out = append(out, name)
	more := append(slices.Clone(a.numbers), a.pages...)
	for _, m := range a.Moved {
		if n := m[strings.LastIndexByte(m, '/')+1:]; !everybodys.MatchString(n) && len(more) < 12 {
			more = append(more, n)
		}
	}
	for _, x := range more {
		if !slices.Contains(out, x) {
			out = append(out, x)
		}
	}
	return out
}
