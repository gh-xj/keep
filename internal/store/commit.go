package store

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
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

// added gives the text of a file as git add took it last, where no commit has that text: it stands in the index of git and
// nowhere else, so no line that keep prints may write over it there. of is the time that the file had then, zero where git does
// not say it. It is nil for a file that git does not have like that, and for a text of nothing but white space.
func added(top, file string) (text []byte, of time.Time) {
	out, err := gitSays(top, "--literal-pathspecs", "ls-files", "-s", "--debug", "--", file)
	if err != nil {
		return nil, of
	}
	id, entries := "", 0
	for _, l := range strings.Split(string(out), "\n") {
		if at, found := strings.CutPrefix(l, "  mtime: "); found {
			sec, nsec, _ := strings.Cut(at, ":")
			s, err := strconv.ParseInt(sec, 10, 64)
			n, err2 := strconv.ParseInt(nsec, 10, 64)
			if err == nil && err2 == nil && s > 0 {
				of = time.Unix(s, n)
			}
		} else if l != "" && !strings.HasPrefix(l, " ") {
			entry, _, _ := strings.Cut(l, "\t") // mode, hash and stage: one that is not 0 is a side of a merge
			if f := strings.Fields(entry); len(f) == 3 && strings.HasPrefix(f[0], "100") && f[2] == "0" {
				id = f[1]
			}
			entries++
		}
	}
	if id == "" || entries != 1 {
		return nil, time.Time{}
	}
	if has, err := gitSays(top, "--literal-pathspecs", "ls-tree", "HEAD", "--", file); err == nil { // an error: no commit yet
		entry, _, _ := strings.Cut(string(has), "\t")
		if f := strings.Fields(entry); len(f) == 3 && f[2] == id {
			return nil, time.Time{}
		}
	}
	text, err = gitSays(top, "cat-file", "blob", id)
	if err != nil || len(strings.TrimSpace(string(text))) == 0 {
		return nil, time.Time{}
	}
	return text, of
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
