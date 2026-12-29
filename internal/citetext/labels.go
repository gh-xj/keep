package citetext

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// label is what a line begins with that others point to: - [k1] keep:..., or [^1]: keep:..., or 【k1】
var label = regexp.MustCompile("^[\\s>\"'`*+|(#-]*(?:[0-9]+[.)]\\s+)?(?:\\[(\\^?[^\\]\\[\\s]{1,24})\\]|【([^【】\\s]{1,24})】)(?:[:：\\s`*.,)|]|$)")

var (
	inBrackets = regexp.MustCompile(`\[([^\[\]]{1,80})\]|【([^【】]{1,80})】`)
	several    = regexp.MustCompile("^[\\s>\"'`*+|(#-]*(?:[0-9]+[.)]\\s+)?(?:\\[([^\\]\\[]{3,60})\\]|【([^【】]{3,60})】)(?:[:：\\s`*.,)|]|$)") // [k1-k3] keep:..., or [k1, k3]
	aLabel     = regexp.MustCompile(`^\^?[a-z]*[0-9]{1,3}$`)
	aRange     = regexp.MustCompile(`^(\^?[a-z]*)([0-9]{1,4})[-–—~～〜](\^?[a-z]*)([0-9]{1,4})$`)
	spacedOut  = regexp.MustCompile(`([0-9])[ \t]*([-–—~～〜])[ \t]*(\^?[A-Za-z]*[0-9])`)
)

// labelKey is a label as it is compared: [^k1] is a footnote's way to write [k1]. [^1] and [1] can be two things in one text.
func labelKey(l string) string {
	l = strings.ToLower(l)
	if bare, ok := strings.CutPrefix(l, "^"); ok && strings.Trim(bare, "0123456789") != "" {
		return bare
	}
	return l
}

// foldLabels makes [^k1] and [k1] one label, unless the text says of both what they stand for. It gives how to read one in brackets.
func foldLabels(labels [][]string) (key func(string) string) {
	is := map[string]bool{}
	for _, of := range labels {
		for _, l := range of {
			is[l] = true
		}
	}
	key = func(l string) string {
		l = strings.ToLower(l)
		if bare := labelKey(l); !is[l] || !is[bare] {
			return bare
		}
		return l
	}
	for _, of := range labels {
		for i, l := range of {
			of[i] = key(l)
		}
	}
	return key
}

// parts gives what stands between the commas in brackets; k1 - k3 is one of them.
func parts(inside string) []string {
	return strings.FieldsFunc(spacedOut.ReplaceAllString(inside, "$1$2$3"), func(c rune) bool { return strings.ContainsRune(",;，、； \t", c) })
}

// between gives the labels that k1-k3 or k1-3 means, or nil.
func between(x string) (out []string) {
	m := aRange.FindStringSubmatch(strings.ToLower(x))
	if m == nil || m[3] != "" && m[3] != m[1] {
		return nil
	}
	from, _ := strconv.Atoi(m[2])
	to, _ := strconv.Atoi(m[4])
	if from >= to || to-from > 200 {
		return nil
	}
	for n := from; n <= to; n++ {
		width := 0
		if strings.HasPrefix(m[2], "0") {
			width = len(m[2])
		}
		out = append(out, fmt.Sprintf("%s%0*d", m[1], width, n))
	}
	return out
}

func labelOf(line string) string {
	if m := label.FindStringSubmatch(line); m != nil && !strings.EqualFold(m[1], "x") { // - [x] is a task that is done
		return strings.ToLower(m[1] + m[2])
	}
	return ""
}

// labelsOf gives, for every line, what it begins with that others point to.
func labelsOf(lines []string) [][]string {
	out, single := make([][]string, len(lines)), map[string]bool{}
	var more []int
	for i, line := range lines {
		if !strings.ContainsAny(line, "[【") {
			continue
		}
		if m := several.FindStringSubmatch(line); m != nil && severalIn(m[1]+m[2]) != nil {
			more = append(more, i)
		} else if l := labelOf(line); l != "" {
			out[i], single[l] = []string{l}, true
		}
	}
	for _, i := range more { // where one of them has a line of its own, this one uses them
		m := several.FindStringSubmatch(lines[i])
		if all := severalIn(m[1] + m[2]); !slices.ContainsFunc(all, func(l string) bool { return single[l] }) {
			out[i] = all
		}
	}
	return out
}

// severalIn reads k1, k3 and k1-k3. [1-3] and [2026-12] say too little to name something by.
func severalIn(inside string) (out []string) {
	for _, x := range parts(inside) {
		if aLabel.MatchString(strings.ToLower(x)) {
			out = append(out, strings.ToLower(x))
		} else if all := between(x); all != nil && strings.Trim(all[0], "^0123456789") != "" {
			out = append(out, all...)
		} else {
			return nil
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

var (
	headed  = regexp.MustCompile(`^#+(?:\s|$)`)
	inRow   = regexp.MustCompile(`^\s*\|\s*[^\s|]`) // one with an empty first cell goes on from the row before
	quoting = regexp.MustCompile(`^(?:[ \t]*>)+[ ]?`)
	begins  = regexp.MustCompile("^[\\s`*_:：.,)|\"'(<\\[-]*(?i:keep:|https?://|www\\.)") // a citation or an address, right behind a label
	whole   = regexp.MustCompile(`(?i)keep:\S.*sha-?256:?\s?[0-9a-f]{12}`)               // a remark does not have that
	inList  = regexp.MustCompile(`^\s*(?:[-*+]|[0-9]+[.)])\s`)
	fence   = regexp.MustCompile("^\\s*(?:```|~~~)")
	inCode  = regexp.MustCompile("`[^`]*`")
	number  = regexp.MustCompile(`^[0-9]+$`)
	isWord  = regexp.MustCompile(`[A-Za-z0-9_)\]]$`)
	address = regexp.MustCompile(`^\((?:[a-z]+:|[#/.]|[^()\s]+\.[A-Za-z]+[)#])`)
)

// blocks gives, for every line, the line whose label it stands under, or -1. A block is what stands together: it ends with an
// empty line, unless what follows is indented under the label, at a heading, and in a list at the next point of the same rank.
func blocks(lines []string, labels [][]string) []int {
	type shape struct {
		indent                 int
		item, row, head, blank bool
	}
	shapes, out := make([]shape, len(lines)), make([]int, len(lines))
	for i, line := range lines {
		line = strings.ReplaceAll(line[len(quoting.FindString(line)):], "\t", "    ")
		text := strings.TrimLeft(line, " ")
		shapes[i] = shape{len(line) - len(text), inList.MatchString(line) || inRow.MatchString(line), inRow.MatchString(line), headed.MatchString(text), strings.TrimSpace(text) == ""}
	}
	above := func(i int) int {
		my := shapes[i]
		if my.blank || my.head {
			return -1
		}
		for j := i - 1; j >= 0; j-- {
			at := shapes[j]
			switch {
			case at.blank:
				if j > 0 && shapes[j-1].head { // most leave one below a heading
					return out[j-1]
				}
				if j > 0 && !shapes[j-1].blank && out[j-1] >= 0 && my.indent > shapes[out[j-1]].indent { // a second paragraph of that point or footnote
					return out[j-1]
				}
				return -1
			case at.head:
				return out[j]
			case at.indent > my.indent && my.item, at.item && at.indent >= my.indent && !my.item && my.indent > 0:
				continue // it belongs to a point before this one
			}
			same := my.item && (at.row || !my.row)                             // a row right below a point goes on with it
			if at.item && at.indent == my.indent && same && labels[j] != nil { // each point has its own, and this one has none
				return -1
			}
			if o := out[j]; o >= 0 && my.item && shapes[o].item && (shapes[o].row || !my.row) && shapes[o].indent >= my.indent {
				return -1
			}
			return out[j]
		}
		return -1
	}
	for i := range lines {
		if out[i] = i; labels[i] == nil {
			out[i] = above(i)
		}
	}
	return out
}

// use is a place that points to a label.
type use struct {
	line, at int
	as       string
}

// WithLabels adds the lines of the same text that point to a place by its label: they say what rests on it.
// Two sections of a file may each have their own [k1], so a line belongs to one line of that name only.
// A range of labels that may mean the original, with an end that is no label, is no use; notes gives those.
func WithLabels(found []Place, lines []string) (places []Place, notes []string) {
	at, mine := map[int]bool{}, map[string][]int{} // label -> the lines, from 0, on which it stands for the original
	labels := labelsOf(lines)
	if !slices.ContainsFunc(labels, func(l []string) bool { return l != nil }) {
		return found, nil
	}
	key, under := foldLabels(labels), blocks(lines, labels)
	for _, p := range found {
		if at[p.Line] = true; p.How == Whole {
			continue
		}
		if n := under[p.Line-1]; n >= 0 {
			at[n+1] = true
			for _, l := range labels[n] {
				mine[l] = append(mine[l], n)
			}
		}
	}
	if len(mine) == 0 {
		return found, nil
	}
	says := map[int]bool{} // the lines with a label that have a citation under it
	for i, n := range under {
		if n >= 0 && !says[n] && whole.MatchString(lines[i]) {
			says[n] = true
		}
	}
	// Every line that says what a label stands for. It is plain where the citation is on that line or right below the bare label;
	// one with words behind it and a citation further down can also be a sentence that begins with the label.
	all, plain, known, footnotes := map[string][]int{}, map[string][]int{}, map[string]bool{}, false
	for i, line := range lines {
		for _, l := range labels[i] {
			known[l] = true
			if mine[l] == nil {
				continue
			}
			next, m := "", label.FindStringIndex(line)
			if m == nil {
				m = several.FindStringIndex(line)
			}
			if footnotes = footnotes || strings.Contains(line[:m[1]], "[^"); i+1 < len(lines) && labels[i+1] == nil {
				if next = lines[i+1]; strings.TrimSpace(next) == "" && i+2 < len(lines) && under[i+2] == i {
					next = lines[i+2]
				}
			}
			behind := line[m[1]:]
			if begins.MatchString(behind) || whole.MatchString(line) || strings.TrimSpace(behind) == "" && begins.MatchString(next) {
				plain[l] = append(plain[l], i)
			} else if !says[i] && !slices.Contains(mine[l], i) {
				continue
			}
			all[l] = append(all[l], i)
		}
	}
	uses, order := map[string][]use{}, []string(nil) // order: of the first use, so that every run names the same label of a line
	used := func(l string, u use) {
		if uses[l] == nil {
			order = append(order, l)
		}
		uses[l] = append(uses[l], u)
	}
	code, inFence := false, map[int]bool{}
	for i, line := range lines {
		if fence.MatchString(line) {
			code = !code
		}
		inFence[i] = code
	}
	for i, line := range lines {
		if at[i+1] || !strings.ContainsAny(line, "[【") || slices.ContainsFunc(labels[i], func(l string) bool { return mine[l] != nil }) { // the last is another one of that name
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
			if m[0] > 0 && line[m[0]-1] == '[' && strings.HasPrefix(line[m[1]:], "]") { // [[k1]] is a page of a wiki
				continue
			}
			code := inFence[i] || slices.ContainsFunc(spans, func(c []int) bool { return c[0] < m[0] && m[1] < c[1] })
			if code && number.MatchString(line[from:to]) && isWord.MatchString(line[:m[0]]) { // row[1]
				continue
			}
			for _, x := range parts(line[from:to]) {
				if code && strings.HasPrefix(x, "^") && !footnotes { // [^k1] in a pattern
					continue
				}
				if l := key(x); known[l] {
					if mine[l] != nil {
						used(l, use{i, m[0], x})
					}
					continue
				}
				some := between(x)
				if some == nil || code {
					continue
				}
				for i := range some {
					some[i] = key(some[i])
				}
				first, last := known[some[0]], known[some[len(some)-1]]
				if first != last && strings.Trim(some[0], "^0123456789") != "" && slices.ContainsFunc(some, func(l string) bool { return mine[l] != nil }) {
					notes = append(notes, fmt.Sprintf("%d: [%s] is a range with an end that is no label here, so it is not counted as a use", i+1, x))
				}
				if first && last { // not the 4-12 of a measure
					for _, l := range some {
						if mine[l] != nil {
							used(l, use{i, m[0], l})
						}
					}
				}
			}
		}
	}
	for _, l := range order {
		of := uses[l]
		lists, sure := inLists(all[l], of), [][]int(nil)
		if len(plain[l]) < len(all[l]) {
			sure = inLists(plain[l], of)
		}
		for _, u := range of {
			meant := standsFor(u.line, lists, of[0].line, of[len(of)-1].line, lines)
			if len(sure) > 0 { // a sentence that begins with the label must not hide the plain one
				meant = append(slices.Clone(meant), standsFor(u.line, sure, of[0].line, of[len(of)-1].line, lines)...)
			}
			if slices.ContainsFunc(meant, func(d int) bool { return slices.Contains(mine[l], d) }) && !at[u.line+1] {
				at[u.line+1] = true
				found = append(found, Place{Line: u.line + 1, How: "uses [" + u.as + "]", At: u.at})
			}
		}
	}
	slices.SortFunc(found, func(a, b Place) int { return a.Line - b.Line })
	return found, notes
}

// inLists puts lines that say what a label stands for together, where no use stands between them.
func inLists(says []int, of []use) (lists [][]int) {
	for _, d := range says {
		last := len(lists) - 1
		if last < 0 || slices.ContainsFunc(of, func(u use) bool { return u.line > lists[last][len(lists[last])-1] && u.line < d }) {
			lists = append(lists, nil)
			last++
		}
		lists[last] = append(lists[last], d)
	}
	return lists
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
