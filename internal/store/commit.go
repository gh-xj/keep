package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// toCommit gives the line that puts into git what an arrival of a project added to it: the hashes, and the rules where git
// does not have them as they are. Several store at once, and each has to know which arrival is theirs. It is "" without git.
func (s *Source) toCommit(arrival int) string {
	folder := resolved(s.Folder)
	top := workTree(folder)
	if top == "" {
		return ""
	}
	args := []string{"--no-optional-locks", "-C", top, "status", "--porcelain", "-z", "--untracked-files=all", "--"}
	files := []string{filepath.Join(folder, "arrivals", number(arrival), "SHA256SUMS")}
	for _, n := range []string{projectFile, ".gitignore", "README.md"} {
		files = append(files, filepath.Join(folder, n))
	}
	c := exec.Command("git", append(args, files...)...)
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			c.Env = append(c.Env, e)
		}
	}
	out, err := c.Output()
	if err != nil {
		return ""
	}
	changed := []string{}
	for _, l := range strings.Split(string(out), "\x00") {
		if len(l) > 3 {
			changed = append(changed, filepath.Join(top, l[3:]))
		}
	}
	files = slices.DeleteFunc(files, func(f string) bool { return !slices.Contains(changed, f) })
	if len(files) == 0 {
		return ""
	}
	line, from := "git add --", "."
	if at, err := os.Getwd(); err == nil {
		from = resolved(at)
	}
	if workTree(from) != top { // another repository, another work tree, or none
		to, err := filepath.Rel(from, top)
		if err != nil {
			to = top
		}
		line, from = "git -C "+ShellWord(to)+" add --", top
	}
	for _, f := range files {
		rel, err := filepath.Rel(from, f)
		if err != nil {
			rel = f
		}
		line += " " + ShellWord(rel)
	}
	return line
}
