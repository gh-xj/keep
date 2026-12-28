package store

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var shortRef = regexp.MustCompile(`^keep:([a-z0-9][a-z0-9-]*)/([^\n]+?) sha256:([0-9a-f]{0,15})$`)

// Short says of a citation whose hash is written too short that it is that, and which lines it can be the beginning of; "" when
// text is something else. The bytes are not given: a few characters prove nothing.
func (f *Finder) Short(text string) string {
	m := shortRef.FindStringSubmatch(strings.TrimSpace(text))
	if m == nil {
		return ""
	}
	say := fmt.Sprintf("the hash is too short: %d characters, and it takes 16 to 64", len(m[3]))
	s, err := f.shelf(m[1])
	if err != nil || s.source.Kind == Rows {
		return say
	}
	var lines []string
	for _, held := range s.sets {
		for _, x := range held {
			if line := reference(m[1], x.Path, x.SHA256); !x.void && cleanName(x.Path) == cleanName(m[2]) && strings.HasPrefix(x.SHA256, m[3]) && !slices.Contains(lines, line) {
				lines = append(lines, line)
			}
		}
	}
	slices.Sort(lines)
	switch n := len(lines); {
	case n == 0:
		return say + "; nothing kept under that name has a hash that begins so"
	case n == 1:
		return say + ". It matches: " + lines[0]
	case n <= 3:
		return say + fmt.Sprintf(". It matches %d versions: ", n) + strings.Join(lines, ", ")
	default:
		return say + fmt.Sprintf(", and %d versions begin so", n)
	}
}
