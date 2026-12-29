package citetext

import (
	"html"
	"iter"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// view is a text with something undone, and where each piece of it stood in the one it was made from.
type view struct {
	text   string
	pieces [][2]int // begins here, stood there
	from   *view
}

func (v *view) origin(at int) int {
	for ; v.from != nil; v = v.from {
		i, found := slices.BinarySearchFunc(v.pieces, at, func(p [2]int, at int) int { return p[0] - at })
		if !found {
			i--
		}
		at = v.pieces[i][1] + at - v.pieces[i][0]
	}
	return at
}

// views gives the text, then the text with its escapes undone, up to three deep since a transcript holds the JSON
// of other programs, and last without its tags.
func views(text string) iter.Seq[*view] {
	return func(yield func(*view) bool) {
		v := &view{text: text}
		if !yield(v) {
			return
		}
		for range 3 {
			w := v.rewrite(undo)
			if w == nil {
				break
			}
			if v = w; !yield(v) {
				return
			}
		}
		if w := v.rewrite(untag); w != nil {
			yield(w)
		}
	}
}

// rewrite asks at every byte what stands there: so many bytes, to be read as that. Nil when nothing changes.
func (v *view) rewrite(rule func(string) (int, string)) *view {
	w := &view{from: v, pieces: [][2]int{{0, 0}}}
	var b strings.Builder
	last := 0
	for i := 0; i < len(v.text); {
		n, as := 0, ""
		switch v.text[i] {
		case '\\', '%', '&', '=', 0x1b, '<', 0xe2, 0xc2, 0xef:
			n, as = rule(v.text[i:])
		}
		if n == 0 {
			i++
			continue
		}
		b.WriteString(v.text[last:i])
		if as != "" {
			w.pieces = append(w.pieces, [2]int{b.Len(), i})
			b.WriteString(as)
		}
		i += n
		last = i
		w.pieces = append(w.pieces, [2]int{b.Len(), i})
	}
	if last == 0 {
		return nil
	}
	b.WriteString(v.text[last:])
	w.text = b.String()
	return w
}

func digits(s string, from, to, base int) (int, bool) {
	if len(s) < to {
		return 0, false
	}
	n, err := strconv.ParseUint(s[from:to], base, 32)
	return int(n), err == nil
}

// undo undoes what JSON, Markdown, TeX, git, links, HTML, mail and terminals put into a text.
func undo(s string) (int, string) {
	switch s[0] {
	case '\\':
		if len(s) < 2 {
			return 0, ""
		}
		switch c := s[1]; {
		case c == '\n':
			return 2, " "
		case c == 'n':
			return 2, "\n"
		case c == 'r', c == 't':
			return 2, " "
		case c == 'u':
			n, ok := digits(s, 2, 6, 16)
			if !ok {
				return 0, ""
			}
			if low, ok := digits(s, 8, 12, 16); ok && utf16.IsSurrogate(rune(n)) && s[6:8] == `\u` {
				return 12, string(utf16.DecodeRune(rune(n), rune(low)))
			}
			return 6, string(rune(n))
		case c >= '0' && c <= '3':
			if n, ok := digits(s, 1, 4, 8); ok {
				return 4, string([]byte{byte(n)})
			}
		case c >= ' ' && c < 0x7f && !alnum(c):
			return 2, s[1:2]
		}
	case '%':
		if n, ok := digits(s, 1, 3, 16); ok {
			return 3, string([]byte{byte(n)})
		}
	case '=':
		if strings.HasPrefix(s, "=\n") {
			return 2, ""
		}
		if strings.HasPrefix(s, "=\r\n") {
			return 3, ""
		}
		if n, ok := digits(s, 1, 3, 16); ok && strings.ToUpper(s[1:3]) == s[1:3] {
			return 3, string([]byte{byte(n)})
		}
	case '&':
		if i := strings.IndexByte(s[:min(len(s), 12)], ';'); i > 1 {
			if as := html.UnescapeString(s[:i+1]); as != s[:i+1] {
				return i + 1, as
			}
		}
	case 0x1b: // a colour
		for i := 2; i < min(len(s), 24) && s[1] == '['; i++ {
			if s[i] >= '@' {
				return i + 1, ""
			}
		}
	case 0xe2, 0xc2, 0xef: // what nobody sees: no width, a soft hyphen
		if c, n := utf8.DecodeRuneInString(s); c >= 0x200b && c <= 0x200f || c == 0x2060 || c == 0xad || c == 0xfeff {
			return n, ""
		}
	}
	return 0, ""
}

// untag takes out the tags; between two cells there is a gap.
func untag(s string) (int, string) {
	if s[0] != '<' || len(s) < 3 || s[1] != '/' && s[1]|0x20 < 'a' || s[1]|0x20 > 'z' {
		return 0, ""
	}
	i := strings.IndexAny(s[1:min(len(s), 400)], "<>") + 1
	if i == 0 || s[i] != '>' {
		return 0, ""
	}
	name := strings.ToLower(strings.TrimLeft(s[1:i], "/"))
	if j := strings.IndexAny(name, " \t\n/"); j >= 0 {
		name = name[:j]
	}
	switch name {
	case "td", "th", "tr", "p", "div", "li", "dt", "dd":
		return i + 1, " "
	case "keep:": // <keep:work/a.txt> is no tag
		return 0, ""
	}
	if strings.HasPrefix(name, "keep:") {
		return 0, ""
	}
	return i + 1, ""
}
