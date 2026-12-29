// Package citetext finds and reads citations in a text: references, the words quoted behind them, labels, and what a
// format makes of all that. It opens no file and knows nothing of what is kept; internal/store looks that up.
package citetext

import (
	"bufio"
	"errors"
	"fmt"
	"io"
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

var itSays = regexp.MustCompile(`sha256:[0-9a-f]{12,64}\S{0,2}\s+(?i:says)\s*:?\s*["“「]([^"“”「」\\]{6,120})["”」]`)

// Says gives the words of the original that a line quotes behind a citation, or "".
func Says(line string) string {
	if m := itSays.FindStringSubmatch(line); m != nil {
		return m[1]
	}
	return ""
}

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

var noHash = regexp.MustCompile(`^keep:([a-z0-9][a-z0-9-]*)/(.+)$`)

// WithoutHash says what to type instead of a reference that lacks its hash, or "" when text is something else.
func WithoutHash(text string) string {
	m := noHash.FindStringSubmatch(text)
	if m == nil || strings.Contains(text, " sha256:") {
		return ""
	}
	return fmt.Sprintf("without its sha256 that does not say which version. The newest one: keep latest %s '%s'; with --refs you get the line to cite", m[1], strings.ReplaceAll(m[2], "'", `'\''`))
}

var shortRef = regexp.MustCompile(`^keep:([a-z0-9][a-z0-9-]*)/([^\n]+?) sha256:([0-9a-f]{0,15})$`)

// TooShort reads a citation whose hash is written too short to say which bytes it stands for.
func TooShort(text string) (Ref, bool) {
	m := shortRef.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return Ref{}, false
	}
	return Ref{Source: m[1], Name: m[2], Sum: m[3]}, true
}

// CleanName is a name as a reference writes it, on one line.
func CleanName(name string) string {
	return strings.TrimRight(strings.NewReplacer("\n", " ", "\r", " ").Replace(name), " \t\u00a0")
}

// Placeholder says that a name is what a manual writes where a name belongs.
func Placeholder(name string) bool { return noPlace.MatchString(name) }
