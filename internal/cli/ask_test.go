package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestATaskThatTheTrackerDoesNotHave(t *testing.T) { // INV-33
	w := newWorld(t)
	w.checkout("trips")
	f := w.write("in/page.txt", "one\n")
	const says = "trips has no W-9999 in .work"
	silent := func(args ...string) {
		t.Helper()
		out, e := w.keep(0, args...)
		if strings.Contains(out+e, ".work") || strings.Contains(out, "no_task") {
			t.Error(args, out, e)
		}
	}
	silent("put", f, "--under", "trips:W-9999") // no tracker
	os.MkdirAll(w.p("trips/.work/items"), 0o700)
	silent("put", f, "--under", "trips:W-9999") // nothing in it
	w.write("trips/.work/items/W-0040.yaml", "status: active\n")
	w.write("trips/.work/items/W-0041.yaml", "status: done\n")
	w.write("trips/.work/archive/W-0042.yaml", "status: done\n")
	for _, under := range []string{"W-0040", "W-0040/deep", "W-0041", "W-0042", "research", "."} {
		silent("put", "trips", f, "--under", under, "--json")
	}
	silent("add", "trips:W-0040", f)
	w.papers()
	silent("put", "work", f, "--under", "W-9999")

	out, e := w.keep(0, "put", f, "--under", "trips:W-9999", "--refs")
	w.has(out, "keep:trips/W-9999/page.txt ")
	w.has(e, says+". If another task is meant: void arrival ")
	w.has(e, "trips/.keep/config.yaml, and store it again under the right one")
	_, e = w.keep(0, "put", f, "--under", "trips:W-9999", "--dry-run")
	w.has(e, says+". If another task is meant: say the right one, nothing was stored yet")
	_, e = w.keep(0, "add", "trips:W-9999/deep", f)
	w.has(e, says)
	_, e = w.keep(0, "add", "trips:W-9999", "--", "echo", "x")
	w.has(e, says)
	_, e = w.keep(3, "add", "trips:W-9999", "--", "sh", "-c", "echo x; exit 4")
	w.has(e, says)
	for _, args := range [][]string{{"put", f, "--under", "trips:W-9999", "--json"}, {"put", f, "--under", "trips:W-9999", "--json", "--dry-run"},
		{"add", "trips:W-9999", f, "--json"}, {"add", "trips:W-9999", "--json", "--", "echo", "x"}} {
		out, _ = w.keep(0, args...)
		if !strings.HasSuffix(out, `,"no_task":"W-9999"}`+"\n") || !json.Valid([]byte(out)) {
			t.Error(args, out)
		}
	}

	// a task that is so far only in the linked work tree
	w.git(w.p("trips"), "worktree", "add", "-qb", "x", w.p("wt"))
	w.write("wt/.work/items/W-9999.yaml", "status: active\n")
	w.Chdir(w.p("wt/a"))
	silent("put", f, "--under", "trips:W-9999")
}

func TestACitationInAPastedLine(t *testing.T) { // INV-26
	w := newWorld(t)
	w.checkout("trips")
	one, _ := w.keep(0, "put", w.write("in/a.txt", "one\n"), "--under", "trips:W-1", "--refs")
	two, _ := w.keep(0, "put", w.write("in/b see keep c.txt", "two\n"), "--under", "trips:W-1", "--refs")
	one, two = strings.TrimSpace(one), strings.TrimSpace(two)
	for _, l := range []string{one, "- see " + one + ` says "x"`, "see " + one, "* `" + one + "`, read", "-- " + one, one + ` says "x"`, one + " and again " + one} {
		w.want(first(w.keep(0, "latest", l)), "one\n")
	}
	w.want(first(w.keep(0, "latest", "see keep:notes/other, and "+one)), "one\n")
	for _, l := range []string{two, "- see " + two + " says"} {
		w.want(first(w.keep(0, "latest", l)), "two\n")
	}
	w.has(first(w.keep(0, "latest", "- "+one, "--json")), `"name":"W-1/a.txt"`)
	for _, l := range []string{"- " + one + " and " + two, one + " and " + two} {
		out, e := w.keep(2, "latest", l)
		w.want(out, "")
		w.has(e, "2 citations")
		w.has(e, "'"+one+"' or '"+two+"'")
	}
	_, e := w.keep(2, "latest", "- see keep:trips/W-1/a.txt")
	w.has(e, "without its sha256")
	w.has(first(w.keep(0, "latest", "trips", "W-1/b see keep c.txt")), "two")
}

func TestAListNeedsNoSource(t *testing.T) { // INV-33
	w := newWorld(t)
	w.checkout("trips")
	f := w.write("in/page.txt", "one\n")
	list := w.write("in/list", f+"\thttps://example.org/page\n")
	w.Chdir(w.p("in")) // outside of every project
	w.has(first(w.keep(0, "put", "--under", "trips:W-1", "--list", list, "--refs")), "keep:trips/W-1/page.txt ")
	saw := w.write("in/saw", "W-1/x\nW-1/page.txt\nW-1/other.txt\n")
	w.keep(0, "put", "--under", "trips:W-1", "--saw", saw, f)
	w.keep(0, "put", "--under", "trips:W-1", "--saw", saw, "--list", list)
	w.keep(0, "put", "--under", "trips:W-1", "--saw", saw, "--nothing")
	w.has(first(w.keep(0, "latest", "trips", "--gone")), "W-1/other.txt")
	_, e := w.keep(2, "put", "--list", list)
	w.has(e, "which source?")
	_, e = w.keep(2, "put")
	w.has(e, "expected ")
	w.Chdir(w.p("trips"))
	_, e = w.keep(2, "put", "--list", list)
	w.has(e, "which folder?")
}
