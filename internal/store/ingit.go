package store

import (
	"maps"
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
	// What is to stay is left out, and not taken out and added again: a list that is gone from the disk could not be added, nor
	// one that a .gitignore of the project keeps out.
	line, at := typed(top, folder)
	line += " rm -r -f -q --cached --" + at // -f: also when the rules were added and then edited
	lists, err := filepath.Rel(literal.Replace(top), filepath.Join(literal.Replace(folder), "arrivals", "*", "SHA256SUMS"))
	below, err2 := filepath.Rel(top, folder)
	if err != nil || err2 != nil {
		return ""
	}
	line += " " + ShellWord(":(exclude,glob)"+lists)
	for _, n := range []string{projectFile, ".gitignore", "README.md"} {
		line += " " + ShellWord(":(exclude,literal)"+filepath.Join(below, n))
	}
	if _, err := gitSays(top, "check-ignore", "-q", "--no-index", "--", filepath.Join(folder, projectFile)); err == nil {
		return line // the project ignores its .keep: git would add nothing, and say so by failing
	}
	if _, changed := gitLacks(folder, folder); slices.ContainsFunc(slices.Collect(maps.Keys(changed)), s.forGit) {
		line += " && " + s.addAll(top)
	}
	return line
}

// forGit says that a file in the folder of a project is one of those that belong into git.
func (s *Source) forGit(file string) bool {
	rel, err := filepath.Rel(resolved(s.Folder), file)
	list, _ := filepath.Match("arrivals/*/SHA256SUMS", rel)
	return err == nil && (list || rel == projectFile || rel == ".gitignore" || rel == "README.md")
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
