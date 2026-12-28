package store

import (
	"path/filepath"
	"slices"
	"strings"
)

// ToCommit gives the line that adds the rules of a project to git, or "" when git has them or there is no git. open says that git
// has never had the .gitignore, so that git clean would delete it.
func (s *Source) ToCommit() (line string, open bool) {
	rules := filepath.Join(resolved(s.Folder), ".gitignore")
	_, changed := gitLacks(resolved(s.Folder), rules)
	return s.toCommit(0), changed[rules] == "??" // there is no arrival 0
}

// takeOut gives the line that takes the originals out of git and leaves them on the disk, or "" when git has none of them. No
// rule of a .gitignore does that.
func (s *Source) takeOut() string {
	folder := resolved(s.Folder)
	top := workTree(folder)
	if top == "" {
		return ""
	}
	arrivals := filepath.Join(folder, "arrivals")
	out, _ := gitSays(top, "--literal-pathspecs", "ls-files", "-z", "--", arrivals)
	if !slices.ContainsFunc(strings.Split(string(out), "\x00"), func(f string) bool {
		rel, err := filepath.Rel(arrivals, filepath.Join(top, f))
		hashes, _ := filepath.Match("*/SHA256SUMS", rel)
		return f != "" && err == nil && !hashes
	}) {
		return ""
	}
	git, at := typed(top, folder)
	return git + " rm -r -f -q --cached --" + at + " && " + s.addAll(top) // -f: also when the rules were added and then edited
}

// stray gives a .gitignore below the one of the project, which comes before it, or "".
func (s *Source) stray() string {
	for _, p := range []string{".gitignore", "*/.gitignore"} {
		if found, _ := filepath.Glob(filepath.Join(literal.Replace(s.arrivalsDir()), p)); len(found) > 0 {
			return found[0]
		}
	}
	return ""
}
