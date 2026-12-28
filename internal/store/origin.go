package store

import (
	"encoding/binary"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
)

// Where things came from. It is written down at put, because nobody can find it out later.

var noteKey = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

func readNotes(given []string) (map[string]string, error) {
	out := map[string]string{}
	for _, n := range given {
		k, v, ok := strings.Cut(n, "=")
		if !ok || !noteKey.MatchString(k) || strings.TrimSpace(v) == "" {
			return nil, ErrUsage{"--note takes key=value, such as --note from=https://example.org/page; the key can only hold a-z, 0-9 and -"}
		}
		if out[k] != "" {
			return nil, ErrUsage{"--note " + k + " was given twice"}
		}
		if isCredentialName(k) {
			return nil, ErrUsage{"--note " + k + ": a login is never kept. " + nothingStored}
		}
		out[k] = cleanAddress(v)
		if label := formOf(out[k]); label != "" {
			return nil, fmt.Errorf("--note %s has a %s in it, and a login is never written down with where something came from. %s", k, label, nothingStored)
		}
	}
	return out, nil
}

// underFolder reads --under: a path inside the source, such as one for each piece of research.
func underFolder(p string) (string, error) {
	c, ok := inside(p)
	if !ok {
		return "", ErrUsage{"--under takes a folder inside the source, such as trip or 2026/trip"}
	}
	return c, nil
}

func inside(p string) (string, bool) {
	c := path.Clean(slash(p))
	return c, c != "." && !strings.HasPrefix(c, "/") && c != ".." && !strings.HasPrefix(c, "../") && !strings.ContainsAny(c, "\n\r")
}

var loginish = regexp.MustCompile(`(?i)tok|sig|key|auth|secret|pass|cred|sess|code|state|nonce|ticket`)

// cleanAddress takes out of a web address what may be a login: a name before the host, what follows #,
// and parameters that are long or sound like one. What is left still says which page it was.
func cleanAddress(a string) string {
	u, err := url.Parse(strings.TrimSpace(a))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return a
	}
	u.User, u.Fragment, u.RawFragment = nil, "", ""
	var keep []string
	for _, p := range strings.Split(u.RawQuery, "&") {
		if k, v, _ := strings.Cut(p, "="); p != "" && len(v) <= 40 && !loginish.MatchString(k) {
			keep = append(keep, p)
		}
	}
	u.RawQuery, u.ForceQuery = strings.Join(keep, "&"), false
	return u.String()
}

// addresses reads the list of texts in a binary property list, the form in which macOS notes on a
// file where it was downloaded from. Anything else gives nothing.
func addresses(b []byte) (out []string) {
	defer func() {
		if recover() != nil { // a damaged note is no reason to refuse the file
			out = nil
		}
	}()
	if len(b) < 40 || string(b[:8]) != "bplist00" {
		return nil
	}
	number := func(b []byte) (n uint64) {
		for _, x := range b {
			n = n<<8 | uint64(x)
		}
		return n
	}
	end := b[len(b)-32:]
	wide, ref := int(end[6]), int(end[7])
	top, table := number(end[16:24]), number(end[24:32])
	object := func(i uint64) []byte {
		at := int(table) + int(i)*wide
		return b[number(b[at:at+wide]):]
	}
	size := func(o []byte) (n int, rest []byte) {
		if n = int(o[0] & 15); n < 15 {
			return n, o[1:]
		}
		w := 1 << (o[1] & 15)
		return int(number(o[2 : 2+w])), o[2+w:]
	}
	list := object(top)
	if list[0]>>4 != 0xa {
		return nil
	}
	n, refs := size(list)
	for i := range n {
		o := object(number(refs[i*ref : (i+1)*ref]))
		long, text := size(o)
		s := ""
		switch o[0] >> 4 {
		case 5:
			s = string(text[:long])
		case 6:
			u := make([]uint16, long)
			for j := range u {
				u[j] = binary.BigEndian.Uint16(text[2*j:])
			}
			s = string(utf16.Decode(u))
		}
		if strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") {
			out = append(out, cleanAddress(s))
		}
	}
	return out
}

func reference(source, name, sum string) string {
	return fmt.Sprintf("keep:%s/%s sha256:%s", source, strings.NewReplacer("\n", " ", "\r", " ").Replace(name), sum[:16])
}

// citable says that the line keep prints for this name is read back as that name, by ParseRef and by the reader of texts.
func citable(source, name string) bool {
	const sum, blanks = "0123456789abcdef", " \t\u00a0"
	same := func(r Ref) bool {
		return r.Source == source && r.Sum == sum && strings.TrimRight(r.Name, blanks) == strings.TrimRight(name, blanks)
	}
	line := reference(source, name, sum)
	one, ok := ParseRef(line)
	in, err := RefsIn(strings.NewReader(line))
	return ok && same(one) && err == nil && slices.ContainsFunc(in, func(r Ref) bool { // a longer name can hold a mention of its own
		return same(r) || slices.ContainsFunc(r.Longer, same)
	})
}

func uncitable(name string) error {
	return ErrUsage{fmt.Sprintf("%q: the line keep would print to cite it cannot be read back, as with \" sha256:\" or a line break in a name. Call it something else with --name. %s", name, nothingStored)}
}
