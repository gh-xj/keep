package cli

import (
	"bufio"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gh-xj/keep/internal/store"
)

// placeJSON is one place that cites the original asked for. The text is a line of the file that was named.
type placeJSON struct {
	File string `json:"file"`
	Line int    `json:"line"`
	How  string `json:"how"` // "" for a citation of these very bytes under this name
	Text string `json:"text"`
}

// citing lists where an original is cited, so that a correction reaches every place. It does not say whether
// the citations hold. "Nowhere" is taken for leave to change something, so it says what it did not look at.
func (c *checkCmd) citing(g *cli) error {
	asked := strings.TrimSpace(*c.Citing)
	ref, full := store.ParseRef(asked)
	if !full {
		source, name, ok := strings.Cut(strings.TrimPrefix(asked, "keep:"), "/")
		if !strings.HasPrefix(asked, "keep:") || !ok || name == "" || strings.Contains(asked, "sha256:") {
			return store.ErrUsage{Text: "--citing takes 'keep:SOURCE/NAME sha256:HASH' for exactly those bytes, or 'keep:SOURCE/NAME' for every version, in quotes"}
		}
		ref = store.Ref{Source: source, Name: name}
	}
	if len(c.RefsIn) == 0 {
		return store.ErrUsage{Text: "--citing needs to know where to look: --refs-in FOLDER, more after it"}
	}
	g.asked = ref.Source + "/" + ref.Name
	f := g.home.Finder()
	original, err := f.Citing(ref)
	if err != nil { // a mistake in the question must not read as "nowhere"
		return err
	}
	if original.Damaged {
		fmt.Fprintln(g.err, "note: the original itself is damaged or missing; keep check says more")
	}
	if len(original.Also) > 0 {
		fmt.Fprintf(g.err, "note: the same bytes are kept as %s too; ask for that name as well, where the hash may have been left out\n", someOf(original.Also))
	}
	if original.Lost {
		fmt.Fprintln(g.err, "note: some of what this source keeps is damaged or missing, so a version may be left out here; keep check says more")
	}
	if len(original.Moved) > 0 {
		fmt.Fprintf(g.err, "note: from the same address there are other bytes too: %s; ask for that name as well\n", someOf(original.Moved))
	}
	places, uses, files, read, unread := 0, 0, map[string]bool{}, 0, 0
	records := map[string]int{} // ledgers: file -> places in it
	said := []string{}          // the words quoted behind a citation
	var whole []string          // where only everything it is part of is named
	var over passedOver
	given, done, passed := c.given(), map[string]bool{}, map[string]bool{}
	for _, t := range texts(c.places()) {
		at := absolute(t.name)
		if done[at] && t.name != "-" || (t.dark || t.faint) && given[at] { // the second is read under its own name
			continue
		}
		if t.dark || t.faint || t.link { // a hidden file can have another name, and is read under that one
			if passed[at] {
				continue
			}
			passed[at] = true
		} else {
			done[at] = true
		}
		if t.faint && !t.link { // hidden, so not read for you; but it is named when there is something in it
			if b, err := t.bytes(); err == nil && len(original.In(b)) == 0 || errors.Is(err, errNoText) {
				continue
			}
			t.dark = true
		}
		if t.dark && strings.HasPrefix(filepath.Base(t.name), ".") {
			over.hidden = append(over.hidden, t.name)
			continue
		}
		if t.dark || t.link {
			over.other = append(over.other, t.name)
			continue
		}
		b, err := t.bytes()
		if errors.Is(err, errNoText) {
			over.odd = append(over.odd, t.name)
			continue
		}
		if err != nil {
			unread++
			over.other = append(over.other, t.name)
			fmt.Fprintf(g.err, "keep: %s\n", err)
			continue
		}
		found, part := original.In(b), notWhole(b)
		if part {
			over.odd = append(over.odd, t.name)
		}
		if !part || len(found) > 0 {
			read++
		}
		if len(found) == 0 {
			continue
		}
		lines := strings.Split(b, "\n")
		ledger := isRecord(t.name) && !given[at]
		for _, place := range withLabels(found, lines) {
			if place.How == "" && len(said) < 3 {
				if m := itSays.FindStringSubmatch(lines[place.Line-1]); m != nil && !slices.Contains(said, m[1]) {
					said = append(said, m[1])
				}
			}
			switch {
			case place.How == store.Whole:
				if whole = append(whole, fmt.Sprintf("%s:%d", t.title(), place.Line)); !c.JSON {
					continue
				}
			case strings.HasPrefix(place.How, "uses "):
				uses++
			default:
				places++
				files[t.name] = true
			}
			if ledger && !c.JSON {
				records[t.title()]++
				continue
			}
			p, how := placeJSON{File: t.title(), Line: place.Line, How: place.How, Text: strings.TrimSpace(lines[place.Line-1])}, ""
			if c.JSON {
				if err := g.json(p); err != nil {
					return err
				}
				continue
			}
			p.Text = piece(lines[place.Line-1], place.At)
			if p.How != "" {
				how = "[" + p.How + "] "
			}
			fmt.Fprintf(g.out, "%s:%d: %s%s\n", p.File, p.Line, how, p.Text)
		}
	}
	over.sort(files)
	if places == 0 {
		g.code = exitProblem
		hidden := ""
		if len(over.hidden) > 0 { // here, or the first words are taken for the answer
			hidden = "; hidden and NOT looked into: " + over.dots()
		}
		fmt.Fprintf(g.err, "NOT FOUND in the %d files that were read, which does not show that nothing cites it%s\n", read, hidden)
	} else {
		more := ""
		if uses > 0 {
			more = fmt.Sprintf("; %d more lines use the label of such a place", uses)
		}
		fmt.Fprintf(g.err, "cited in %d places, in %d of the %d files that were read%s\n", places, len(files), read, more)
	}
	if len(records) > 0 {
		n, names := 0, slices.Sorted(maps.Keys(records))
		for _, x := range names {
			n += records[x]
		}
		fmt.Fprintf(g.err, "of these in records: %d places in %d files: %s. A record of what was done is mostly not corrected; name the file itself, or ask with --json, to see the lines\n", n, len(names), strings.SplitN(firstOf(names, 3), ": ", 2)[1])
	}
	if len(whole) > 0 {
		fmt.Fprintf(g.err, "note: lines that name only the folder or object it is in, which cites no part of it: %s\n", firstOf(whole, 3))
	}
	if text := over.say(places == 0); text != "" {
		fmt.Fprintf(g.err, "NOT everything was looked at; --json has all names%s\n", text)
	}
	if c.JSON {
		last := map[string]any{"places": places, "uses": uses, "whole": len(whole), "files_read": read, "not_read": over.all()}
		if places == 0 {
			last["note"] = "not found in the files that were read, which does not show that nothing cites it"
		}
		if err := g.json(last); err != nil {
			return err
		}
	}
	if unread > 0 || original.Lost {
		g.code = exitUnreached
	}
	search := "grep -rnIF -D skip --exclude-dir=.git"
	for _, x := range append(original.Words(), said...) {
		search += " -e " + store.ShellWord(x)
	}
	where := ""
	for _, p := range outermost(c.places()) {
		where += " " + store.ShellWord(near(p))
	}
	if where != "" {
		where = ":\n  " + search + " --" + where
	}
	fmt.Fprintf(g.err, "note: a text that says so without citing it is not found this way: search for the file name, and for the words and the numbers it was used for%s\n", where)
	return nil
}

// isRecord says that a file is a ledger, or was put away: nobody corrects those.
func isRecord(file string) bool {
	switch strings.ToLower(filepath.Ext(file)) {
	case ".jsonl", ".ndjson":
		return true
	case ".json":
		return inArchive.MatchString(filepath.ToSlash(file))
	}
	return false
}

var (
	inArchive = regexp.MustCompile(`(?i)/(?:archived?|archives|history)/`)
	itSays    = regexp.MustCompile(`sha256:[0-9a-f]{12,64}\S{0,2}\s+(?i:says)\s*:?\s*["“「]([^"“”「」\\]{6,120})["”」]`)
)

// outermost leaves out what is named twice, or is in a folder that is named too.
func outermost(places []string) (out []string) {
	for i, p := range places {
		if p == "-" {
			continue
		}
		at := absolute(p)
		if !slices.ContainsFunc(places, func(q string) bool {
			in, err := filepath.Rel(absolute(q), at)
			return q != "-" && err == nil && in != "." && in != ".." && !strings.HasPrefix(in, "../") && !strings.Contains("/"+in+"/", "/.git/")
		}) && !slices.ContainsFunc(places[:i], func(q string) bool { return q != "-" && absolute(q) == at }) {
			out = append(out, p)
		}
	}
	return out
}

// label is what a line begins with that others point to: - [k1] keep:..., or [^1]: keep:..., or 【k1】
var label = regexp.MustCompile("^[\\s>\"'`*+|(#-]*(?:[0-9]+[.)]\\s+)?(?:\\[(\\^?[^\\]\\[\\s]{1,24})\\]|【([^【】\\s]{1,24})】)(?:[:：\\s`*.,)|]|$)")

var inBrackets = regexp.MustCompile(`\[([^\[\]]{1,80})\]|【([^【】]{1,80})】`)

func labelOf(line string) string {
	if m := label.FindStringSubmatch(line); m != nil && !strings.EqualFold(m[1], "x") { // - [x] is a task that is done
		return strings.ToLower(m[1] + m[2])
	}
	return ""
}

var (
	cites   = regexp.MustCompile(`(?i)keep:`)
	begins  = regexp.MustCompile("^[\\s`*_:：.,)|\"'(<\\[-]*(?i:keep:|https?://|www\\.)") // a citation or an address, right behind a label
	whole   = regexp.MustCompile(`(?i)keep:\S.*sha-?256:?\s?[0-9a-f]{12}`)               // a remark does not have that
	inList  = regexp.MustCompile(`^\s*(?:[-*+]|[0-9]+[.)])\s`)
	fence   = regexp.MustCompile("^\\s*(?:```|~~~)")
	inCode  = regexp.MustCompile("`[^`]*`")
	number  = regexp.MustCompile(`^[0-9]+$`)
	isWord  = regexp.MustCompile(`[A-Za-z0-9_)\]]$`)
	address = regexp.MustCompile(`^\((?:[a-z]+:|[#/.]|[^()\s]+\.[A-Za-z]+[)#])`)
)

// withLabels adds the lines of the same text that point to a place by its label: they say what rests on it.
// Two sections of a file may each have their own [k1], so a line belongs to one line of that name only.
func withLabels(found []store.Place, lines []string) []store.Place {
	at, mine := map[int]bool{}, map[string][]int{} // label -> the lines, from 0, on which it stands for the original
	for _, p := range found {
		if at[p.Line] = true; p.How == store.Whole {
			continue
		}
		line := lines[p.Line-1]
		l, n := labelOf(line), p.Line-1
		for i := p.Line - 2; l == "" && i >= 0 && i >= p.Line-4; i-- { // it goes on from a line before, or stands under a heading or a label
			if above := lines[i]; strings.TrimLeft(line, " \t") != line || strings.HasPrefix(above, "#") || !inList.MatchString(line) && strings.TrimSpace(line) != "" && (labelOf(above) != "" || cites.MatchString(above) && !inList.MatchString(above)) {
				l, n = labelOf(above), i
				at[i+1] = at[i+1] || l != ""
				line = above
				continue
			}
			break
		}
		if l != "" {
			mine[l] = append(mine[l], n)
		}
	}
	if len(mine) == 0 {
		return found
	}
	all := map[string][]int{} // every line that says what a label stands for
	for i, line := range lines {
		l := labelOf(line)
		if mine[l] == nil {
			continue
		}
		next := ""
		if i+1 < len(lines) && labelOf(lines[i+1]) == "" {
			next = lines[i+1]
		}
		if behind := line[label.FindStringIndex(line)[1]:]; slices.Contains(mine[l], i) || begins.MatchString(behind) || whole.MatchString(line) || strings.TrimSpace(behind) == "" && begins.MatchString(next) {
			all[l] = append(all[l], i)
		}
	}
	type use struct {
		line, at int
		as       string
	}
	uses := map[string][]use{}
	code, inFence := false, map[int]bool{}
	for i, line := range lines {
		if fence.MatchString(line) {
			code = !code
		}
		inFence[i] = code
	}
	for i, line := range lines {
		if at[i+1] || !strings.ContainsAny(line, "[【") || mine[labelOf(line)] != nil { // the last is another one of that name
			continue
		}
		spans := inCode.FindAllStringIndex(line, -1)
		for _, m := range inBrackets.FindAllStringSubmatchIndex(line, -1) {
			from, to := m[2], m[3]
			if from < 0 {
				from, to = m[4], m[5]
			}
			if line[m[0]] == '[' && address.MatchString(line[m[1]:]) { // a link
				continue
			}
			code := inFence[i] || slices.ContainsFunc(spans, func(c []int) bool { return c[0] < m[0] && m[1] < c[1] })
			if code && number.MatchString(line[from:to]) && isWord.MatchString(line[:m[0]]) { // row[1]
				continue
			}
			for _, x := range strings.FieldsFunc(line[from:to], func(c rune) bool { return strings.ContainsRune(",;，、； \t", c) }) {
				l := strings.ToLower(x)
				if mine[l] != nil {
					uses[l] = append(uses[l], use{i, m[0], x})
				}
			}
		}
	}
	for l, of := range uses {
		// Lines that say what a label stands for, with no use between them, are one list.
		var lists [][]int
		for _, d := range all[l] {
			last := len(lists) - 1
			if last < 0 || slices.ContainsFunc(of, func(u use) bool { return u.line > lists[last][len(lists[last])-1] && u.line < d }) {
				lists = append(lists, nil)
				last++
			}
			lists[last] = append(lists[last], d)
		}
		for _, u := range of {
			meant := standsFor(u.line, lists, of[0].line, of[len(of)-1].line, lines)
			if slices.ContainsFunc(meant, func(d int) bool { return slices.Contains(mine[l], d) }) && !at[u.line+1] {
				at[u.line+1] = true
				found = append(found, store.Place{Line: u.line + 1, How: "uses [" + u.as + "]", At: u.at})
			}
		}
	}
	slices.SortFunc(found, func(a, b store.Place) int { return a.Line - b.Line })
	return found
}

// standsFor picks the list that a line means: the one before it or the one behind it, or both when that is not sure, since a
// place too many costs a look and one that is missed is not corrected. It is sure when the headings say so, or the rest of
// the file, where every list comes first or every one comes last, and the two do not contradict each other.
func standsFor(line int, lists [][]int, firstUse, lastUse int, lines []string) []int {
	i := 0
	for i < len(lists) && lists[i][0] < line {
		i++
	}
	if i == 0 {
		return lists[0]
	}
	if i == len(lists) {
		return lists[i-1]
	}
	last := lists[len(lists)-1]
	listLast := firstUse < lists[0][0] && lastUse < last[0]
	listFirst := firstUse > lists[0][0] && lastUse > last[0]
	const none = 9
	heading := func(from, to int) int { // the highest one between them
		best := none
		for _, l := range lines[from+1 : to] {
			if n := len(l) - len(strings.TrimLeft(l, "#")); n > 0 && n < best && strings.HasPrefix(l[n:], " ") {
				best = n
			}
		}
		return best
	}
	before, behind := heading(lists[i-1][len(lists[i-1])-1], line), heading(line, lists[i][0])
	switch {
	case before <= behind && listLast || before < behind && !listFirst:
		return lists[i]
	case before > behind && !listLast || before == behind && before == none && listFirst: // two headings of one rank leave it open
		return lists[i-1]
	}
	return append(slices.Clone(lists[i-1]), lists[i]...)
}

// passedOver is what a search did not look into, by what somebody may do about it.
type passedOver struct {
	hidden []string // folders and files whose name begins with a dot
	odd    []string // no plain text, or not all of it
	other  []string // links that lead nowhere or to a folder, and what may not be read
	beside []string // of odd: its neighbour of the same name cites the original
}

// noText are kinds of files in which nobody expects a text that was missed, or that are too many to name.
var noText = regexp.MustCompile(`(?i)\.(?:pdf|png|jpe?g|gif|heic|webp|tiff?|ico|icns|svgz|pyc|pyo|so|o|a|dylib|class|wasm|db|sqlite3?|zip|gz|tgz|bz2|xz|zst|7z|tar|dmg|mp3|m4a|wav|flac|ogg|mp4|mov|mkv|webm|docx|xlsx|pptx|woff2?|ttf|otf|bin|parquet|npy)$`)

func (o *passedOver) sort(cites map[string]bool) {
	work := func(p string) int {
		if filepath.Base(p) == ".work" { // where the notes are
			return 0
		}
		return 1 + strings.Count(p, "/")
	}
	slices.SortStableFunc(o.hidden, func(a, b string) int { return work(a) - work(b) })
	stem := func(p string) string { return strings.TrimSuffix(p, filepath.Ext(p)) }
	cited := map[string]bool{}
	for f := range cites {
		cited[stem(f)] = true
	}
	for _, p := range o.odd {
		if cited[stem(p)] && !cites[p] {
			o.beside = append(o.beside, p)
		}
	}
}

func (o *passedOver) all() []string {
	return append(append(append([]string{}, o.hidden...), o.odd...), o.other...)
}

// say names what somebody can read, and counts the rest by its kind.
func (o *passedOver) say(hiddenSaid bool) (text string) {
	for _, p := range o.beside {
		text += "\n  " + near(p) + " (beside a file that cites it)"
	}
	if len(o.hidden) > 0 && !hiddenSaid {
		text += "\n  hidden: " + o.dots()
	}
	kinds, named := map[string]int{}, []string{}
	for _, p := range o.odd {
		if noText.MatchString(p) {
			kinds[strings.ToLower(filepath.Ext(p))]++
		} else if !slices.Contains(o.beside, p) {
			named = append(named, p)
		}
	}
	if len(named) > 0 {
		text += "\n  not plain UTF-8 text all through: " + firstOf(named, 3)
	}
	if len(kinds) > 0 {
		names := slices.SortedFunc(maps.Keys(kinds), func(a, b string) int { return cmp.Or(kinds[b]-kinds[a], strings.Compare(a, b)) })
		for i, k := range names {
			names[i] = fmt.Sprintf("%s: %d", k, kinds[k])
		}
		text += "\n  by kind: " + strings.Join(names, ", ")
	}
	if len(o.other) > 0 {
		text += "\n  links to a folder or to nowhere, and what cannot be read: " + firstOf(o.other, 3)
	}
	if text == "" && len(o.hidden) > 0 {
		return " (what is hidden, see above)"
	}
	return text
}

// dots names every .work, up to five, and three where there is none.
func (o *passedOver) dots() string {
	n := 0
	for n < len(o.hidden) && n < 5 && filepath.Base(o.hidden[n]) == ".work" {
		n++
	}
	return firstOf(o.hidden, max(n, 3))
}

// near writes a path the short way when it is in the current folder.
func near(p string) string {
	if wd, err := os.Getwd(); err == nil {
		if in, err := filepath.Rel(absolute(wd), p); err == nil && !strings.HasPrefix(in, "..") {
			return in
		}
	}
	return p
}

// firstOf gives the number and the first few names.
func firstOf(names []string, most int) string {
	more := ""
	if n := len(names) - most; n > 0 {
		more = fmt.Sprintf(" and %d more", n)
	}
	some := slices.Clone(names[:min(len(names), most)])
	for i := range some {
		some[i] = near(some[i])
	}
	return fmt.Sprintf("%d: %s%s", len(names), strings.Join(some, ", "), more)
}

func (t text) title() string {
	if t.name == "-" {
		return "standard input"
	}
	return t.name
}

var errNoText = errors.New("it is no text")

// bytes gives the whole text; what holds a NUL at its beginning is none.
func (t text) bytes() (string, error) {
	if t.err != nil {
		return "", t.err
	}
	f := os.Stdin
	if t.name != "-" {
		var err error
		if f, err = os.Open(t.name); err != nil {
			return "", err
		}
		defer f.Close()
	}
	r := bufio.NewReader(f)
	if head, _ := r.Peek(4096); bytes.IndexByte(head, 0) >= 0 {
		return "", errNoText
	}
	b, err := io.ReadAll(r)
	if bytes.IndexByte(b, '\n') < 0 { // lines of an old Mac
		b = bytes.ReplaceAll(b, []byte("\r"), []byte("\n"))
	}
	return string(b), err
}

var inBase64 = regexp.MustCompile(`(?im)^content-transfer-encoding:[ \t]*base64`)

// notWhole says that a text may hold what cannot be seen in it as it stands.
func notWhole(b string) bool {
	return strings.HasPrefix(b, "%PDF-") || strings.IndexByte(b, 0) >= 0 || !utf8.ValidString(b) || strings.Contains(b, "ase64") && inBase64.MatchString(b)
}

// piece is what is shown of a line: all of it, or what stands around the place.
func piece(line string, at int) string {
	if utf8.RuneCountInString(line) <= 300 {
		return strings.TrimSpace(line)
	}
	before, after := []rune(line[:at]), []rune(line[at:])
	out := ""
	if len(before) > 60 {
		before, out = before[len(before)-60:], "..."
	}
	if out += string(before); len(after) > 300 {
		return out + string(after[:300]) + "..."
	}
	return strings.TrimSpace(out + string(after))
}
