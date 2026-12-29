package store

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gh-xj/keep/internal/citetext"
)

// Short says of a citation whose hash is written too short that it is that, and which lines it can be the beginning of; "" when
// text is something else. The bytes are not given: a few characters prove nothing.
func (f *Finder) Short(text string) string {
	r, ok := citetext.TooShort(text)
	if !ok {
		return ""
	}
	say := fmt.Sprintf("the hash is too short: %d characters, and it takes 16 to 64", len(r.Sum))
	s, err := f.shelf(r.Source)
	if err != nil || s.source.Kind == Rows {
		return say
	}
	var lines []string
	for _, held := range s.sets {
		for _, x := range held {
			if line := reference(r.Source, x.Path, x.SHA256); !x.void && citetext.CleanName(x.Path) == citetext.CleanName(r.Name) && strings.HasPrefix(x.SHA256, r.Sum) && !slices.Contains(lines, line) {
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
