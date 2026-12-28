package cli

import (
	"os"
	"strings"
	"testing"
)

// feed makes the text the standard input of what follows.
func (w *world) feed(text string) {
	w.Helper()
	f, err := os.Open(w.write("stdin", text))
	if err != nil {
		w.Fatal(err)
	}
	was := os.Stdin
	os.Stdin = f
	w.Cleanup(func() { os.Stdin = was; f.Close() })
}

// lines says that standard output is these citation lines and nothing else, in this order.
func (w *world) lines(out string, names ...string) {
	w.Helper()
	got := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if out == "" {
		got = nil
	}
	if len(got) != len(names) {
		w.Fatalf("want %d lines, got:\n%s", len(names), out)
	}
	for i, n := range names {
		if !strings.HasPrefix(got[i], "keep:"+n+" sha256:") {
			w.Fatalf("line %d is not of %s: %s", i+1, n, got[i])
		}
	}
}

func TestAddFiles(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "xj/W-0041-doors", "a")
	f := w.write("in/page.html", "<html>one")
	for _, n := range []string{"e", "d", "c", "b", "a"} {
		w.write("many/"+n, n)
	}
	out, e := w.keep(0, "add", "trips:W-0137", f, w.p("many"))
	w.lines(out, "trips/W-0137/page.html", "trips/W-0137/many/a", "trips/W-0137/many/b", "trips/W-0137/many/c", "trips/W-0137/many/d", "trips/W-0137/many/e")
	if !strings.HasPrefix(e[strings.Index(e, "trips:"):], "trips: folder W-0137 (new folder)\n") {
		t.Fatal(e)
	}
	_, e = w.keep(0, "add", "trips:W-0137", f)
	w.has(e, "trips: folder W-0137\n")
	out, e = w.keep(0, "add", ".", f, "--from", "https://example.org/p")
	w.lines(out, "trips/page.html")
	w.has(e, "trips: folder none\n")
	w.has(first(w.keep(0, "latest", "trips", "page.html", "--json")), `"from":"https://example.org/p"`)
	w.feed("<!doctype html><p>x")
	out, _ = w.keep(0, "add", "trips:W-0137", "-", "--name", "in.html")
	w.lines(out, "trips/W-0137/in.html")
	out, e = w.keep(0, "add", "trips:W-0138", "--dry-run", f)
	w.lines(out)
	w.has(e, "it would be called W-0138/page.html")
	out, _ = w.keep(0, "add", "trips:W-0137", f, "--json")
	w.has(out, `"refs":["keep:trips/W-0137/page.html sha256:`)
	w.keep(0, "latest", "trips", "W-0137/page.html")
	w.keep(0, "check")
}

func TestAddSaysWhoseItIs(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("house", "", "main", "a")
	w.project("trips", "", "main", "a")
	f := w.write("in/page.txt", "one\n")
	out, _ := w.keep(0, "add", "house:W-0137", f)
	w.lines(out, "house/W-0137/page.txt")
	out, e := w.keep(0, "add", "--source", "work", "W-0137", f)
	w.lines(out, "work/W-0137/page.txt")
	w.has(e, "work: folder W-0137 (new folder)")
	_, e = w.keep(0, "add", "W-0137", "--source", "work", f)
	w.has(e, "work: folder W-0137\n")
	w.Chdir(w.p("trips/a"))
	for _, c := range [][]string{{f}, {"--", "touch", w.p("ran")}} {
		_, e = w.keep(2, append([]string{"add", "W-0137"}, c...)...)
		w.has(e, "keep add house:W-0137, trips:W-0137 (here)")
	}
	_, e = w.keep(2, "add", "failed/W-9", f)
	w.has(e, "keep add trips:W-9 (here), house:W-9")
	w.Chdir(w.p("in"))
	_, e = w.keep(2, "add", "W-0040", f)
	w.has(e, "keep add house:W-0040, trips:W-0040")
	_, e = w.keep(2, "add", "notes", f)
	w.has(e, "... --source NAME")
	out, _ = w.keep(0, "add", "trips:W-0040", f)
	w.lines(out, "trips/W-0040/page.txt")
	there(w.T, false, w.p("ran"))
}

func TestAddCommand(t *testing.T) { // INV-30, INV-33
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "main", "a")
	out, e := w.keep(0, "add", "trips:W-1", "--from", "https://example.org/x", "--name", "o.txt", "--", "echo", "-n", "--", "--json")
	w.lines(out, "trips/W-1/o.txt")
	w.has(e, "trips: folder W-1 (new folder)\ntrips: arrival ")
	got, _ := w.keep(0, "latest", "trips", "W-1/o.txt")
	w.want(got, "-- --json")
	for _, c := range [][]string{{"--", "sh", "-c", "echo x; exit 4"}, {"--must-say", "y", "--", "echo", "x"}, {"--", "sh", "-c", "echo x >&2"}} {
		out, _ := w.keep(exitMarked, append([]string{"add", "trips:W-1"}, c...)...)
		w.lines(out)
	}
}

func TestAddOnlyWhereNoPeriodIsNeeded(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("31d")
	w.chat()
	f := w.write("in/page.txt", "one\n")
	for _, args := range [][]string{{f}, {"--", "touch", w.p("ran")}} {
		_, e := w.keep(exitUsage, append([]string{"add", "--source", "bank", "."}, args...)...)
		w.has(e, "keep put bank FILE --covers")
		_, e = w.keep(exitUsage, append([]string{"add", "--source", "chat", "."}, args...)...)
		w.has(e, "keep put chat OBJECT.jsonl")
	}
	if _, err := os.Stat(w.p("ran")); err == nil {
		t.Fatal("it ran")
	}
}

// Calls that an agent is likely to make; each answer says the right one, in one line, and nothing is stored or run.
func TestAddWrongCalls(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "main", "a")
	w.write("trips/a/page.html", "x")
	mark := w.p("ran")
	before := tree(t, w.p("trips/.keep"))
	for _, c := range []struct{ args, says string }{
		{"add page.html W-1", "keep add PROJECT:W-1 page.html"},
		{"add page.html", "keep add PROJECT:TASK page.html"},
		{"add W-1", "keep add PROJECT:W-1 page.html, or keep add PROJECT:W-1 -- COMMAND"},
		{"add W-1 echo hello", "keep add PROJECT:W-1 -- echo hello"},
		{"add W-1 ls -la", "keep add PROJECT:W-1 -- ls -la"},
		{"add W-1|ls -la", "keep add PROJECT:W-1 -- ls -la"},
		{"add W-1|--|ls -la", "keep add PROJECT:W-1 -- ls -la"},
		{"add echo hello", "keep add PROJECT:TASK -- echo hello"},
		{"add -- echo hello", "keep add PROJECT:TASK -- echo hello"},
		{"add --under W-1 page.html", "keep add PROJECT:W-1 page.html"},
		{"add work page.html --under W-1", "keep add W-1 page.html --source work"},
		{"add work page.html", "keep add FOLDER --source work page.html"},
		{"add trips page.html", "keep add trips:TASK page.html"},
		{"add W-1 page.html --refs", "leave it out"},
		{"add W-1 page.html --covers none", "keep put SOURCE FILE --covers"},
		{"add W-1 --nothing", "keep put SOURCE --nothing"},
		{"add W-1 page.html --timeout 1s", "--timeout is for a command"},
		{"add W-1 page.html --must-say x", "--must-say is for a command"},
		{"add W-1 --dry-run -- touch " + mark, "--dry-run is for files"},
		{"add W-1 --taken 2026 -- touch " + mark, "--taken is for files"},
		{"add W-1 page.html -- touch " + mark, "keep add PROJECT:W-1 page.html, and then keep add PROJECT:W-1 -- touch"},
		{"add", "keep add PROJECT:TASK FILE..., or keep add PROJECT:TASK -- COMMAND"},
		{"add W-1 --", "no command behind --"},
		{"add ../x page.html", "a folder inside the source"},
		{"run W-1 -- touch " + mark, "keep add PROJECT:TASK -- COMMAND"},
		{"run --under W-1 -- touch " + mark, "keep add PROJECT:TASK -- COMMAND"},
	} {
		args := strings.Fields(c.args)
		if strings.Contains(c.args, "|") { // a word with a space in it, as quotes make it
			args = append(strings.Fields(strings.Split(c.args, "|")[0]), strings.Split(c.args, "|")[1:]...)
		}
		out, e := w.keep(exitUsage, args...)
		if out != "" || !strings.Contains(e, c.says) {
			t.Errorf("%s: %q %s", c.args, out, e)
		}
		t.Logf("%s => %s", c.args, e)
	}
	if _, err := os.Stat(mark); err == nil || len(tree(t, w.p("trips/.keep"))) != len(before) {
		t.Fatal("something was run or stored")
	}
}
