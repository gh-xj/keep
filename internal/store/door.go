package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// workTree gives the git work tree a folder is in, or "".
func workTree(folder string) string {
	for d := resolved(folder); ; d = filepath.Dir(d) { // git sees the folder a link leads to
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

// inPlainGit counts the given files that git would hold in plain text: inside a work tree,
// neither ignored nor under an encryption filter. An error means git could not answer.
func inPlainGit(folder string, paths []string) (int, error) {
	top := workTree(folder)
	if top == "" || len(paths) == 0 {
		return 0, nil
	}
	real := resolved(folder) // and takes no path that goes through a link
	paths = slices.Clone(paths)
	for i, p := range paths {
		if rest, ok := strings.CutPrefix(p, folder); ok {
			paths[i] = real + rest
		}
	}
	in := []byte(strings.Join(paths, "\x00") + "\x00")
	git := func(okCodes string, args ...string) ([]string, error) {
		c := exec.Command("git", append([]string{"-C", top}, args...)...)
		for _, e := range os.Environ() {
			if !strings.HasPrefix(e, "GIT_") {
				c.Env = append(c.Env, e)
			}
		}
		c.Stdin = bytes.NewReader(in)
		out, err := c.Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) && strings.Contains(okCodes, fmt.Sprint(exit.ExitCode())) {
			err = nil
		}
		if err != nil {
			return nil, errors.New("the folder is in a git repository and git could not say whether it is encrypted")
		}
		return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
	}
	attrs, err := git("", "check-attr", "-z", "--stdin", "filter")
	if err != nil {
		return 0, err
	}
	if len(attrs) != 3*len(paths) {
		return 0, errors.New("the folder is in a git repository and git gave an answer keep does not understand")
	}
	ignored, err := git("1", "check-ignore", "-z", "--stdin")
	if err != nil {
		return 0, err
	}
	safe := map[string]bool{}
	for _, p := range ignored {
		safe[p] = true
	}
	plain := 0
	for i := 0; i+2 < len(attrs); i += 3 {
		if !strings.HasPrefix(attrs[i+2], "git-crypt") && !safe[attrs[i]] {
			plain++
		}
	}
	return plain, nil
}

// gitElsewhere gives the repository of the work tree a folder is in, when that is a folder which is not on this computer: a
// .git that is a file and came here with a synced folder. Then git answers nothing here, and nobody can commit here either.
// A repository that is here and does not answer is another matter.
func gitElsewhere(folder string) string {
	top := workTree(folder)
	if top == "" {
		return ""
	}
	i, err := os.Lstat(filepath.Join(top, ".git"))
	if err != nil || !i.Mode().IsRegular() {
		return ""
	}
	dir := gitDir(top)
	if _, err := os.Stat(dir); dir == filepath.Join(top, ".git") || !notThere(err) {
		return ""
	}
	return dir
}

// inPlainGit is asked for what is in the folder of a source. Where git cannot be used on this computer, the rules that keep
// wrote into a project answer for it, and only when they are the very same: whoever commits on another computer has them too.
func (s *Source) inPlainGit(paths []string) (int, error) {
	dir := ""
	if s.project {
		dir = gitElsewhere(s.Folder)
	}
	if dir == "" || len(paths) == 0 {
		return inPlainGit(s.Folder, paths)
	}
	s.noGit = ""
	rules := filepath.Join(s.Folder, ".gitignore")
	b, err := os.ReadFile(rules)
	i, none := os.Lstat(rules) // git follows no link there
	if err != nil || none != nil || !i.Mode().IsRegular() || string(b) != gitRules {
		return 0, lastly{fmt.Errorf("git cannot be used on this computer (%s is not here), and without it only the rules that keep wrote keep the originals out of git", dir), s.outOfGit()}
	}
	below := []string{s.arrivalsDir()} // rules further down would come before those
	for _, p := range paths {
		if rest, ok := strings.CutPrefix(p, s.arrivalsDir()+"/"); ok {
			n, _, _ := strings.Cut(rest, "/")
			below = append(below, filepath.Join(s.arrivalsDir(), n))
		}
	}
	slices.Sort(below)
	for _, d := range slices.Compact(below) {
		if _, err := os.Lstat(filepath.Join(d, ".gitignore")); !notThere(err) {
			return 0, fmt.Errorf("git cannot be used on this computer (%s is not here), and %s may let originals into git: keep did not put it there", dir, filepath.Join(d, ".gitignore"))
		}
	}
	s.noGit = fmt.Sprintf("git cannot be used on this computer (%s is not here), so keep went by the rules in %s, which are whole", dir, rules)
	return 0, nil
}
