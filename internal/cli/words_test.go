package cli

import (
	"os"
	"strings"
	"testing"
)

func TestATaskNumberAloneInAnySpelling(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("house", "", "main", "a")
	w.project("trips", "", "main", "a")
	f := w.write("in/a.txt", "a\n")
	for _, args := range [][]string{
		{"put", f, "--under", "w-0137"},
		{"put", f, "--under", "W-0137-doors"},
		{"put", f, "--under", ".", "--name", "W-0137/z.txt"},
		{"put", w.p("in/W-0138"), "--under", "."},
		{"add", "w-0137", f},
		{"add", "W-0137-doors", f},
		{"add", ".", f, "--name", "W-0137/z.txt"},
		{"add", ".", "--name", "W-0137/z.txt", "--", "touch", w.p("ran")},
	} {
		w.write("in/W-0138/b.txt", "b\n")
		_, e := w.keep(2, args...)
		w.has(e, "Every project has its own numbers")
	}
	if _, err := os.Stat(w.p("ran")); err == nil {
		t.Error("the command was run")
	}
	// whose it is was said, or it is no task
	w.keep(0, "put", f, "--under", "trips:W-0137-doors")
	w.keep(0, "put", "trips", f, "--under", "w-0137")
	w.keep(0, "put", "trips", f, "--name", "W-0137/z.txt", "--under", ".")
	w.keep(0, "put", f, "--under", "x-ray")
	w.keep(0, "put", f, "--under", "notes-2026")
	w.keep(0, "put", "work", f, "--under", "w-0137")
}

func TestWhereItIsFromAndWhoStoredIt(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "main", "a")
	f := w.write("in/a.txt", "a\n")
	says := func(want string, args ...string) {
		t.Helper()
		_, e := w.keep(0, args...)
		if i := strings.Index(e, "not said"); want == "" && i >= 0 || want != "" && !strings.Contains(e, want) {
			t.Errorf("%q: want %q in\n%s", args, want, e)
		}
	}
	w.Setenv("KEEP_BY", "")
	both := "note: not said: where it is from (--note from=ADDRESS), and who stored it (--by NAME, or KEEP_BY)"
	says(both, "put", f, "--under", "trips:W-1")
	says(both, "put", "work", f)
	says("note: not said: who stored it (--by NAME, or KEEP_BY)", "add", "trips:W-1", f, "--from", "https://example.org/a")
	says("note: not said: who stored it", "add", "trips:W-1", "--", "echo", "hello") // the command is where it is from
	says("note: not said: where it is from (--note from=ADDRESS)\n", "put", f, "--under", "trips:W-1", "--by", "ann")
	w.Setenv("KEEP_BY", "ann")
	says("", "put", f, "--under", "trips:W-1", "--note", "from=unknown")
	says("", "put", "work", "--nothing")
	says("", "put", "work", f, "--dry-run")
	w.keep(0, "declare", "bank", "--kind", "files", "--what", "x", "--who", "me", "--every", "31d", "--due", "45d")
	says("", "put", "bank", f, "--covers", "2026-11") // a collector: its declaration says who and what
}
