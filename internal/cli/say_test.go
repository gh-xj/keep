package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// What put and add say back, as those who use them asked for it.

// commit runs the line that was said, and says what git has not got yet.
func (w *world) commit(said string) string {
	w.Helper()
	_, line, found := strings.Cut(said, "to commit: ")
	line, _, _ = strings.Cut(line, "\n")
	if !found {
		w.Fatalf("no line to commit by:\n%s", said)
	}
	c := exec.Command("sh", "-c", line)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := c.CombinedOutput(); err != nil {
		w.Fatal(line, err, string(out))
	}
	return line
}

func (w *world) status(at string) string {
	w.Helper()
	out, err := exec.Command("git", "-C", at, "status", "--porcelain", "--untracked-files=all", "--", ".keep").Output()
	if err != nil {
		w.Fatal(err)
	}
	return string(out)
}

func TestWhatToCommitIsSaid(t *testing.T) {
	w := newWorld(t)
	w.write("trips/a b/x", "x")
	w.git(w.p("trips"), "init", "-q")
	w.Chdir(w.p("trips"))
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	f := w.write("in/a.txt", "a\n")
	_, e := w.keep(0, "put", f, "--under", "trips:W-1")
	top, err := filepath.EvalSymlinks(w.p("trips"))
	if err != nil {
		t.Fatal(err)
	}
	w.Chdir(w.dir) // it holds from any folder
	line := w.commit(e)
	for _, x := range []string{"git -C " + top + " add -- .keep/arrivals/", "/SHA256SUMS", ".keep/config.yaml", ".keep/.gitignore", ".keep/README.md"} {
		w.has(line, x)
	}
	if left := w.status(w.p("trips")); strings.Contains(left, "??") {
		t.Fatal(left)
	}
	w.git(w.p("trips"), "commit", "-qm", "x")
	// from a folder below, with only what is new; a dry run has nothing to commit
	w.Chdir(w.p("trips/a b"))
	if _, e = w.keep(0, "add", "trips:W-2", f, "--dry-run"); strings.Contains(e, "to commit") {
		t.Fatal(e)
	}
	_, e = w.keep(0, "add", "trips:W-2", f)
	line = w.commit(e)
	if !strings.HasPrefix(line, "git -C "+top+" add -- .keep/arrivals/") || strings.Contains(line, "config.yaml") || strings.Count(line, "SHA256SUMS") != 1 {
		t.Fatal(line)
	}
	// JSON has it at the end
	out, _ := w.keep(0, "add", "trips:W-3", "--json", "--", "echo", "hello")
	var j struct {
		ToCommit string `json:"to_commit"`
	}
	if err := json.Unmarshal([]byte(out), &j); err != nil || !strings.HasPrefix(j.ToCommit, "git -C "+top+" add -- ") || !strings.HasSuffix(out, `SHA256SUMS"}`+"\n") || strings.LastIndex(out, `"to_commit"`) < strings.LastIndex(out, `"source"`) {
		t.Fatal(err, out)
	}
	out, _ = w.keep(0, "put", f, "--under", "trips:W-4", "--json")
	w.has(out, `,"to_commit":"git -C `+top+` add -- .keep/arrivals/`)
	// the same from another repository, and from a folder that is in none
	w.write("house/x", "x")
	w.git(w.p("house"), "init", "-q")
	for _, at := range []string{"house", "in"} {
		w.Chdir(w.p(at))
		_, e = w.keep(0, "put", f, "--under", "trips:W-5-"+at)
		if line = w.commit(e); !strings.HasPrefix(line, "git -C "+top+" add -- .keep/arrivals/") {
			t.Fatal(line)
		}
	}
}

func TestNothingToCommitWithoutGit(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "main", "a")
	os.RemoveAll(w.p("trips/.git"))
	f := w.write("in/a.txt", "a\n")
	for _, args := range [][]string{{"put", f, "--under", "trips:W-1", "--json"}, {"put", "work", f}} {
		if out, e := w.keep(0, args...); strings.Contains(out+e, "commit") {
			t.Fatal(out, e)
		}
	}
}

func TestASwitchTooMuchWithAReference(t *testing.T) {
	w := newWorld(t)
	w.papers()
	ref, _ := w.keep(0, "put", "work", w.write("in/it's.txt", "one\n"), "--refs")
	ref = strings.TrimSpace(ref)
	to := w.p("out dir")
	_, e := w.keep(2, "latest", ref, "--to", to)
	w.has(e, "--to is too much")
	_, line, _ := strings.Cut(strings.TrimSpace(e), "its bytes go to standard output: ")
	line, _, _ = strings.Cut(line, "\n")
	c := exec.Command("sh", "-c", strings.Replace(line, "keep latest", `"$0" latest`, 1), program().Path)
	c.Env = program().Env
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatal(line, err, string(out))
	}
	got, _ := os.ReadFile(to + "/it's.txt")
	w.want(string(got), "one\n")
	// what is there is not written over
	_, e = w.keep(2, "latest", ref, "--to", to)
	w.has(e, "> FILE")
	_, e = w.keep(2, "latest", ref, "--refs")
	w.has(e, "--refs is too much")
	w.has(e, "keep latest 'keep:work/it")
}

func TestWhatLiesThereIsSaidLast(t *testing.T) {
	w := newWorld(t)
	w.papers()
	f := w.write("said.txt", "said\n")
	w.unstored("work", "--name", "r.txt", "--", "cat", f)
	_, e := w.keep(0, "add", "--source", "work", ".", "--", "echo", "fine") // it is of another time, and each add would say it again
	_, e2 := w.keep(1, "add", "--source", "work", ".", "--name", "n.txt", "--", "touch", w.p("ran"), "--password="+"example"+"value99")
	if strings.Contains(e+e2, "earlier runs") {
		t.Error(e, e2)
	}
	for _, args := range [][]string{{"ls"}, {"check"}} {
		_, e = w.keep(0, args...)
		lines := strings.Split(strings.TrimSpace(e), "\n")
		if !strings.HasPrefix(lines[len(lines)-1], "note: what earlier runs printed") {
			t.Error(args, e)
		}
	}
}

func TestTheReadmeOfAProjectSaysWhatIsInIt(t *testing.T) {
	w := newWorld(t)
	w.project("trips", "", "main", "a")
	b, err := os.ReadFile(w.p("trips/.keep/README.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{"begins with 1000", "moved in", "not the originals, nor `record.json`", "`git clean -fd`, run twice", "keep latest trips TASK/", "`.lock`", "`.last-*`"} {
		w.has(string(b), x)
	}
	// what it says works without the program, also for bytes that were here already
	f := w.write("in/a.txt", "a\n")
	w.keep(0, "put", f, "--under", "trips:W-0129")
	w.keep(0, "put", f, w.write("in/b.txt", "b\n"), "--under", "trips:W-0130")
	w.keep(0, "put", f, "--under", "trips:W-0130/again")
	for line, n := range map[string]int{"ls -d arrivals/*/files/TASK": 2, "grep -l TASK/ arrivals/*/record.json": 2} {
		w.has(string(b), line)
		c := exec.Command("sh", "-c", strings.ReplaceAll(line, "TASK", "W-0130"))
		c.Dir = w.p("trips/.keep")
		if out, err := c.Output(); err != nil || strings.Count(string(out), "\n") != n {
			t.Error(line, err, string(out))
		}
	}
}
