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
	files := []string{filepath.Join(folder, "arrivals", number(arrival), "SHA256SUMS")}
	for _, n := range []string{projectFile, ".gitignore", "README.md"} {
		files = append(files, filepath.Join(folder, n))
	}
	top, changed := gitLacks(folder, files...)
	files = slices.DeleteFunc(files, func(f string) bool { // one that is gone is not to go from git too
		_, err := os.Lstat(f)
		return changed[f] == "" || err != nil
	})
	if len(files) == 0 {
		return ""
	}
	git, paths := typed(top, files...)
	return git + " add --" + paths
}

// gitLacks asks git what is new or changed at the given places, and gives the two letters git status has for each such file.
func gitLacks(folder string, places ...string) (top string, changed map[string]string) {
	if top = workTree(folder); top == "" {
		return "", nil
	}
	out, err := gitSays(top, append([]string{"--literal-pathspecs", "status", "--porcelain", "-z", "--no-renames", "--untracked-files=all", "--"}, places...)...)
	if err != nil {
		return "", nil
	}
	changed = map[string]string{}
	for _, l := range strings.Split(string(out), "\x00") {
		if len(l) > 3 {
			changed[filepath.Join(top, l[3:])] = l[:2]
		}
	}
	return top, changed
}

// gitSays asks the repository of a work tree, whatever the variables of git point to.
func gitSays(top string, args ...string) ([]byte, error) {
	c := exec.Command("git", append([]string{"--no-optional-locks", "-C", top}, args...)...)
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "GIT_") {
			c.Env = append(c.Env, e)
		}
	}
	return c.Output()
}

// typed gives the words by which git and these files are called from any folder: whoever copies them may stand elsewhere by then.
func typed(top string, files ...string) (git, paths string) {
	for _, f := range files {
		if rel, err := filepath.Rel(top, f); err == nil {
			f = rel
		}
		if strings.HasPrefix(f, ":") || strings.ContainsAny(f, `*?[\`) { // git takes these for a pattern, and it would mean others too
			f = ":(literal)" + f
		}
		paths += " " + ShellWord(f)
	}
	return "git -C " + ShellWord(top), paths
}

// notInGit gives the line that adds the lists of hashes and the rules, when a list has been there for more than a day and git
// does not have it as it is, or "". What somebody stored just now is theirs to commit. Without an answer from git it is "".
func (s *Source) notInGit(all []*arrival) string {
	folder := resolved(s.Folder)
	if gitElsewhere(folder) != "" {
		return ""
	}
	top, changed := gitLacks(folder, filepath.Join(folder, "arrivals"))
	for _, a := range all {
		p := filepath.Join(folder, "arrivals", number(a.Arrival), "SHA256SUMS")
		if x := changed[p]; x == "" || x[1] == ' ' { // the second: it is added already, and git clean lets it be
			continue
		}
		if i, err := os.Stat(p); err == nil && !s.young(i.ModTime()) {
			return s.addAll(top)
		}
	}
	return ""
}

// addAll gives the line that adds every list of hashes and the rules, and nothing else, also when no .gitignore keeps the rest out.
func (s *Source) addAll(top string) string {
	folder := resolved(s.Folder)
	rules := []string{}
	for _, n := range []string{projectFile, ".gitignore", "README.md"} {
		if _, err := os.Lstat(filepath.Join(folder, n)); err == nil {
			rules = append(rules, filepath.Join(folder, n))
		}
	}
	git, paths := typed(top, rules...)
	lists := filepath.Join(literal.Replace(folder), "arrivals", "*", "SHA256SUMS")
	if found, _ := filepath.Glob(lists); len(found) > 0 {
		if rel, err := filepath.Rel(literal.Replace(top), lists); err == nil {
			paths = " " + ShellWord(":(glob)"+rel) + paths
		}
	}
	return git + " add --ignore-removal --" + paths // a list that is gone stays in git
}
