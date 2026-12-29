package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const private = "a page that somebody gave me and that is to stay on this computer, longer than that\n"

// One source that cannot be read, whatever the reason, stops nothing that is not its own.
func TestABrokenSourceStopsOnlyItsOwn(t *testing.T) { // INV-36
	yaml, folder, record := "root/work/source.yaml", "root/work", "root/work/arrivals/000001/record.json"
	for name, c := range map[string]struct {
		breaks       func(w *world) error
		other, itsOf int // the exit code for a file of nobody, and for one that is kept in that source
	}{
		"typo":             {func(w *world) error { w.edit("work", "stay: x\n"); return nil }, 0, 4},
		"declaration gone": {func(w *world) error { return os.Remove(w.p(yaml)) }, 0, 4},
		"record damaged": {func(w *world) error {
			return os.Rename(w.write("x", "x"), w.p(record))
		}, 3, 1},
		"folder gone":   {func(w *world) error { return os.Rename(w.p(folder), w.p("away")) }, 3, 3},
		"arrivals gone": {func(w *world) error { return os.RemoveAll(w.p(folder + "/arrivals")) }, 3, 3},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.papers()
			w.project("trips", "", "main", "a")
			f, p := w.write("in/a.txt", "a\n"), w.write("in/p.txt", private)
			w.keep(0, "put", "work", p)
			w.edit("work", "stays: here\n")
			w.keep(1, "put", p, "--under", "trips:W-1")
			if err := c.breaks(w); err != nil {
				t.Fatal(err)
			}
			for _, args := range [][]string{{"put", f, "--under", "trips:W-1", "--dry-run"}, {"put", f, "--under", "trips:W-1"}, {"add", "trips:W-1", "--", "echo", "hello"}} {
				_, e := w.keep(c.other, args...)
				if c.other == 3 {
					w.has(e, "not compared with work, ")
					o, _ := w.keep(3, append([]string{args[0], "--json"}, args[1:]...)...)
					w.has(o, `"not_compared_with":[{"source":"work"`)
				} else {
					w.hasNot(e, "not compared")
				}
			}
			before := tree(t, w.p("trips/.keep"))
			_, e := w.keep(c.itsOf, "put", p, "--under", "trips:W-1")
			if c.itsOf != 3 {
				w.has(e, "is of work")
				if len(tree(t, w.p("trips/.keep"))) != len(before) {
					t.Error("something was written")
				}
			}
		})
	}
}

// Rows are compared by the records, when the declaration is gone.
func TestRowsOfASourceWithoutItsDeclaration(t *testing.T) { // INV-36
	w := newWorld(t)
	w.chat()
	w.project("trips", "", "main", "a")
	row := msg(1, "2026-12-26T10:00:00Z", "hi") + "\n"
	w.keep(0, "put", "chat", w.write("in/ann.jsonl", row))
	if err := os.Remove(w.p("root/chat/source.yaml")); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "put", w.write("in/other.jsonl", msg(2, "2026-12-26T11:00:00Z", "ho")+"\n"), "--under", "trips:W-1")
	_, e := w.keep(4, "put", w.write("in/part.jsonl", "{}\n"+row), "--under", "trips:W-1")
	w.has(e, "a line of ")
	// one file of rows is damaged: those of the others are still refused
	two := msg(3, "2026-12-26T12:00:00Z", "hey") + "\n"
	w = newWorld(t)
	w.chat()
	w.project("trips", "", "main", "a")
	w.keep(0, "put", "chat", w.write("in/ann.jsonl", row))
	w.keep(0, "put", "chat", w.write("in/ann.jsonl", two))
	w.edit("chat", "stays: here\n")
	if err := os.Remove(w.p("root/chat/arrivals/000001/files/ann.jsonl")); err != nil {
		t.Fatal(err)
	}
	_, e = w.keep(1, "put", w.write("in/two.jsonl", two), "--under", "trips:W-1")
	w.has(e, "stays on this computer")
	w.keep(3, "put", w.write("in/one.jsonl", row), "--under", "trips:W-1")
}

// Several sources that are away are one line.
func TestSourcesThatAreAwayAreOneLine(t *testing.T) { // INV-36
	w := newWorld(t)
	w.papers()
	w.chat()
	w.project("trips", "", "main", "a")
	for _, s := range []string{"chat", "work"} {
		if err := os.RemoveAll(w.p("root/" + s)); err != nil {
			t.Fatal(err)
		}
	}
	_, e := w.keep(3, "put", w.write("in/a.txt", "a\n"), "--under", "trips:W-1")
	w.has(e, "not compared with chat, work, which")
	if n := strings.Count(e, "not compared"); n != 1 {
		t.Errorf("%d lines:\n%s", n, e)
	}
}

func TestARefusedPutIsNotOnTheList(t *testing.T) { // INV-35
	w := newWorld(t)
	w.write("trips/.keep/config.yaml", "name: trips\nwhat: x\nwho: me\nlarge: {over: 1MB, at: "+w.p("disk")+"}\n")
	w.Chdir(w.p("trips"))
	w.keep(1, "put", w.big("b.mov", "film"), "--under", "trips:W-1")
	there(t, false, w.p("cfg/sources.yaml"))
	there(t, false, w.p("root/trips"))
	w.keep(0, "put", w.write("in/a.txt", "a\n"), "--under", "trips:W-1")
	there(t, true, w.p("cfg/sources.yaml"))
}

// What is printed to get a lost declaration back is run as it is.
func TestALostDeclarationIsBackByTheLinePrinted(t *testing.T) { // INV-5
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq")
	}
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "main", "a")
	git := func(args ...string) {
		t.Helper()
		args = append([]string{"-C", w.p("trips"), "-c", "user.name=x", "-c", "user.email=x@example.org", "-c", "core.hooksPath=/dev/null"}, args...)
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	line := func(text, with string) string {
		t.Helper()
		for _, l := range strings.Split(text, "\n") {
			if _, cmd, ok := strings.Cut(l, "add them again at once: "); ok && strings.Contains(cmd, with) {
				return cmd
			}
		}
		t.Fatalf("no line with %q in:\n%s", with, text)
		return ""
	}
	f := w.write("in/a.txt", "a\n")
	w.edit("work", "from: 2026-01-01\n")
	w.keep(0, "put", "work", f)
	w.keep(0, "put", f, "--under", "trips:W-1")
	git("add", ".keep/config.yaml")
	git("commit", "-q", "-m", "rules")
	for _, c := range []struct{ name, file, with string }{
		{"work", "root/work/source.yaml", "jq -j"}, {"trips", "trips/.keep/config.yaml", "jq -j"}, {"trips", "trips/.keep/config.yaml", "checkout HEAD"},
	} {
		was, _ := os.ReadFile(w.p(c.file))
		if err := os.Remove(w.p(c.file)); err != nil {
			t.Fatal(err)
		}
		w.Chdir(filepath.Dir(w.p("trips")))
		o, e := w.keep(4, "check", c.name)
		cmd := line(o+e, c.with)
		w.has(o+e, "nothing will miss them")
		if c.name == "trips" { // also from where it is declared
			w.Chdir(w.p("trips"))
			_, e = w.keep(1, "declare", "--here")
			w.want(line(e, c.with), cmd)
		}
		if out, err := exec.Command("sh", "-c", cmd).CombinedOutput(); err != nil {
			t.Fatalf("%s: %v: %s", cmd, err, out)
		}
		is, _ := os.ReadFile(w.p(c.file))
		w.want(string(is), string(was))
		w.keep(0, "check", c.name)
	}
}
