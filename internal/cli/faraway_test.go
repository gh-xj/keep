package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func (w *world) gitSays(dir string, args ...string) string {
	w.Helper()
	c := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=x", "-c", "user.email=x@example.org"}, args...)...)
	out, err := c.CombinedOutput()
	if err != nil {
		w.Fatal(args, err, string(out))
	}
	return string(out)
}

// apart makes a project whose repository lies apart, in a folder that only one of two computers has.
func (w *world) apart() {
	w.Helper()
	for _, d := range []string{"trips", "dirs"} {
		if err := os.MkdirAll(w.p(d), 0o700); err != nil {
			w.Fatal(err)
		}
	}
	w.gitSays(w.dir, "init", "-q", "--separate-git-dir", w.p("dirs/trips.git"), w.p("trips"))
	w.write("trips/a/x", "")
	w.Chdir(w.p("trips"))
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.Chdir(w.p("trips/a"))
}

// away hides the repository, as on the computer that got the project through a synced folder.
func (w *world) away(hidden bool) {
	w.Helper()
	from, to := w.p("dirs"), w.p("elsewhere")
	if !hidden {
		from, to = to, from
	}
	if err := os.Rename(from, to); err != nil {
		w.Fatal(err)
	}
}

func TestTheRepositoryIsOnAnotherComputer(t *testing.T) { // INV-9
	w := newWorld(t)
	w.apart()
	f := w.write("in/a.txt", "a\n")
	w.keep(0, "put", f, "--under", "trips:W-1")
	w.gitSays(w.p("trips"), "add", "-A")
	w.gitSays(w.p("trips"), "commit", "-qm", "x")

	w.away(true)
	for _, at := range []string{"trips/a", "in"} {
		w.Chdir(w.p(at))
		for i, args := range [][]string{{"put", w.write("in/b.txt", fmt.Sprintf("b %10s\n", at)), "--under", "trips:W-1"}, {"add", "trips:W-1", w.write("in/c.txt", fmt.Sprintf("c %10s\n", at))}, {"add", "trips:W-1", "--name", "d.txt", "--", "echo", at}} {
			_, e := w.keep(0, args...)
			w.has(e, "git cannot be used on this computer")
			w.has(e, ".gitignore")
			if strings.Contains(e, "to commit") {
				t.Error(i, e)
			}
		}
		_, e := w.keep(0, "put", f, "--under", "trips:W-1", "--dry-run")
		w.has(e, "git cannot be used on this computer")
	}
	w.keep(0, "check")
	w.keep(0, "check", "--full")

	// back where git works, git sees no original
	w.away(false)
	w.keep(0, "check")
	w.gitSays(w.p("trips"), "add", "-A")
	for _, l := range strings.Fields(w.gitSays(w.p("trips"), "ls-files", "--", ".keep")) {
		switch b := filepath.Base(l); b {
		case "config.yaml", ".gitignore", "README.md", "SHA256SUMS":
		default:
			t.Error("git holds " + l)
		}
	}
	if s := w.gitSays(w.p("trips"), "status", "--porcelain", "-uall"); strings.Contains(s, "files/") || strings.Contains(s, "record.json") {
		t.Error(s)
	}
}

func TestWithoutGitTheRulesHaveToBeWhole(t *testing.T) { // INV-9
	w := newWorld(t)
	w.apart()
	f := w.write("in/a.txt", "a\n")
	w.keep(0, "put", f, "--under", "trips:W-1")
	rules := w.p("trips/.keep/.gitignore")
	whole, err := os.ReadFile(rules)
	if err != nil {
		t.Fatal(err)
	}
	w.away(true)
	set := func(text string) {
		t.Helper()
		os.Remove(rules)
		if err := os.WriteFile(rules, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	n := 0
	refused := func(why string) {
		t.Helper()
		for _, args := range [][]string{{"put", w.write("in/b.txt", why), "--under", "trips:W-1"}, {"add", "trips:W-1", "--", "touch", w.p("ran")}} {
			_, e := w.keep(1, args...)
			w.has(e, "othing was")
		}
		there(t, false, w.p("ran"))
		if out, _ := w.keep(1, "check"); !strings.Contains(out, "git") {
			t.Error(why, out)
		}
		n++
	}
	set(strings.Replace(string(whole), "*\n", "", 1))
	refused("a line less")
	set(string(whole) + "!/arrivals/*/record.json\n")
	refused("a line more")
	set(strings.ReplaceAll(string(whole), "\n", "\r\n"))
	refused("other line ends")
	os.Remove(rules)
	refused("no rules")
	w.write("in/rules", string(whole)) // git does not follow a link there
	if err := os.Symlink(w.p("in/rules"), rules); err != nil {
		t.Fatal(err)
	}
	refused("a link")
	set(string(whole))
	w.write("trips/.keep/arrivals/.gitignore", "!/*/record.json\n")
	refused("other rules below")
	os.Remove(w.p("trips/.keep/arrivals/.gitignore"))
	os.Remove(rules)
	w.Chdir(w.p("trips"))
	w.keep(0, "declare", "--here") // it writes them again
	w.keep(0, "put", w.write("in/z.txt", "z\n"), "--under", "trips:W-1")
	w.keep(0, "check")
	if n != 6 {
		t.Fatal(n)
	}
}

func TestADamagedRepositoryIsNoneThatIsAway(t *testing.T) { // INV-9
	w := newWorld(t)
	w.apart()
	f := w.write("in/a.txt", "a\n")
	w.keep(0, "put", f, "--under", "trips:W-1")
	if err := os.Remove(w.p("dirs/trips.git/HEAD")); err != nil {
		t.Fatal(err)
	}
	_, e := w.keep(1, "put", w.write("in/b.txt", "b\n"), "--under", "trips:W-1")
	w.has(e, "git could not say")
	w.keep(1, "check")
	// a source that is no project has no rules of its own to go by
	w = newWorld(t)
	w.papers()
	w.write("root/.git", "gitdir: "+w.p("dirs/none.git")+"\n")
	_, e = w.keep(1, "put", "work", w.write("in/a.txt", "a\n"))
	w.has(e, "git could not say")
}

// Projects in each other, each with a repository that is away: each stays its own.
func TestAProjectInAnotherOneWithoutGit(t *testing.T) { // INV-33
	w := newWorld(t)
	w.apart()
	w.write("trips/inner/a/x", "")
	w.gitSays(w.dir, "init", "-q", "--separate-git-dir", w.p("dirs/inner.git"), w.p("trips/inner"))
	w.Chdir(w.p("trips/inner"))
	w.keep(0, "declare", "inner", "--here", "--what", "x", "--who", "me")
	w.away(true)
	f := w.write("in/a.txt", "a\n")
	for at, want := range map[string]string{"trips/a": "trips", "trips/inner/a": "inner"} {
		w.Chdir(w.p(at))
		out, _ := w.keep(0, "put", f, "--under", "notes", "--refs")
		w.has(out, "keep:"+want+"/notes/a.txt")
		out, _ = w.keep(0, "put", f, "--under", "inner:W-1", "--refs")
		w.has(out, "keep:inner/W-1/a.txt")
	}
}
