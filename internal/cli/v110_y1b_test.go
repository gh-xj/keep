package cli

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Where nothing says of what kind a source is, its rows were not compared.
func TestASourceOfUnknownKindWasNotCompared(t *testing.T) { // INV-36
	row := msg(1, "2026-12-26T10:00:00Z", "hi")
	for name, breaks := range map[string]string{
		"records of a newer format": `chmod u+w chat/arrivals/000001/*; sed -i.b 's/"format": 1/"format": 9/' chat/arrivals/000001/record.json; rm chat/arrivals/000001/*.b chat/source.yaml`,
		"nothing left":              `rm -r chat/arrivals/* chat/.last chat/source.yaml`,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.chat()
			w.project("trips", "", "main", "a")
			w.keep(0, "put", "chat", w.write("in/ann.jsonl", row))
			c := exec.Command("sh", "-c", breaks)
			c.Dir = w.p("root")
			if out, err := c.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			_, e := w.keep(3, "put", w.write("in/p.jsonl", "{}\n"+row), "--under", "trips:W-1")
			w.has(e, "not compared with chat")
		})
	}
}

// The rules that keep the originals out of git are written before git is asked, and a refusal still puts nothing on the list.
func TestAProjectOffTheListWithoutItsGitignore(t *testing.T) { // INV-18
	for _, args := range [][]string{{"add", "trips:W-1", "FILE"}, {"add", "trips:W-1", "--", "echo", "hello"}} {
		w := newWorld(t)
		w.write("trips/.keep/config.yaml", "name: trips\nwhat: x\nwho: me\n")
		if out, err := exec.Command("git", "init", "-q", w.p("trips")).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		w.Chdir(w.p("trips"))
		if args[2] == "FILE" {
			args[2] = w.write("in/a.txt", "a\n")
		}
		w.write("trips/.git/info/exclude", "!*\n") // of a lower rank than the rules of keep
		w.keep(0, args...)
		there(t, true, w.p("trips/.keep/.gitignore"))
		there(t, true, w.p("cfg/sources.yaml"))
	}
	w := newWorld(t)
	w.write("trips/.keep/config.yaml", "name: trips\nwhat: x\nwho: me\n")
	w.write("trips/.keep/arrivals/.gitignore", "!*\n") // lets them into git
	if out, err := exec.Command("git", "init", "-q", w.p("trips")).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	w.Chdir(w.p("trips"))
	_, e := w.keep(1, "add", "trips:W-1", w.write("in/a.txt", "a\n"))
	w.has(e, "in plain text")
	there(t, false, w.p("cfg/sources.yaml"))
}

// A folder with a star in its name is one folder in every git line that is printed.
func TestAGitLineMeansOneFolder(t *testing.T) {
	w := newWorld(t)
	git := func(args ...string) string {
		t.Helper()
		args = append([]string{"-C", w.p("mono"), "-c", "user.name=x", "-c", "user.email=x@example.org", "-c", "core.hooksPath=/dev/null"}, args...)
		out, err := exec.Command("git", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	sh := func(line string) {
		t.Helper()
		if out, err := exec.Command("sh", "-c", line).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", line, err, out)
		}
	}
	w.write("mono/x", "")
	git("init", "-q")
	f := w.write("in/a.txt", "a\n")
	toCommit := ""
	for _, p := range [][2]string{{"site-b", "siteb"}, {"site-*", "star"}} {
		w.write(p[0]+"/x", "")
		if err := os.MkdirAll(w.p("mono/"+p[0]), 0o700); err != nil {
			t.Fatal(err)
		}
		w.Chdir(w.p("mono/" + p[0]))
		w.keep(0, "declare", p[1], "--here", "--what", "x", "--who", "me")
		_, e := w.keep(0, "put", f, "--under", p[1]+":W-1")
		_, toCommit, _ = strings.Cut(e, "to commit: ")
	}
	sh(toCommit)
	if got := git("diff", "--cached", "--name-only"); !strings.Contains(got, "site-*/") || strings.Contains(got, "site-b") {
		t.Errorf("to commit: %s", got)
	}
	git("add", "-f", ".") // the originals of both are in git now
	git("commit", "-q", "-m", "all")
	other := w.p("mono/site-b/.keep/config.yaml")
	w.write("mono/site-b/.keep/config.yaml", "name: siteb\nwhat: x\nwho: me\nclosed: today\n")
	if err := os.Remove(w.p("mono/site-*/.keep/config.yaml")); err != nil {
		t.Fatal(err)
	}
	_, e := w.keep(1, "declare", "--here")
	_, line, _ := strings.Cut(e, "add them again at once: git")
	line, _, _ = strings.Cut(line, "\n")
	sh("git" + line)
	there(t, true, w.p("mono/site-*/.keep/config.yaml"))
	if b, _ := os.ReadFile(other); !strings.Contains(string(b), "closed: today") {
		t.Error("the rules of the other project are gone")
	}
	o, e := w.keep(1, "check", "star")
	_, line, _ = strings.Cut(o+e, "git -C ")
	line, _, _ = strings.Cut(line, "\n")
	sh("git -C " + line)
	if got := git("ls-files", "--", "site-b/.keep/arrivals"); !strings.Contains(got, "record.json") {
		t.Error("the other project was taken out of git: " + got)
	}
	if got := git("ls-files", "--", ":(literal)site-*/.keep/arrivals"); strings.Contains(got, "record.json") {
		t.Error("the originals are still in git: " + got)
	}
}

func TestADeclarationThatNothingHas(t *testing.T) {
	w := newWorld(t)
	w.papers()
	if err := os.Remove(w.p("root/work/source.yaml")); err != nil {
		t.Fatal(err)
	}
	w.write("root/work/arrivals/.DS_Store", "")
	o, e := w.keep(4, "check", "work")
	w.has(o+e, "write it by hand")
	_, e = w.keep(1, "declare", "work", "--kind", "files", "--what", "x", "--who", "me", "--every", "none")
	w.has(e, "write it by hand")
}

func TestACommandRefusedOverABrokenSourceEndsWithFour(t *testing.T) { // INV-36
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "main", "a")
	p := w.write("in/p.txt", private)
	w.keep(0, "put", "work", p)
	w.edit("work", "stays: here\n")
	w.keep(1, "add", "trips:W-1", "--", "cat", p)
	w.edit("work", "stay: x\n")
	_, e := w.keep(4, "add", "trips:W-1", "--", "cat", p)
	w.has(e, "set aside in")
}
