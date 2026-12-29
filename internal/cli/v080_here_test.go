package cli

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestAColonIsNoFolderOfAnotherSource(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("house", "", "main", "a")
	f := w.write("in/page.txt", "one\n")
	for _, x := range []struct{ under, slash string }{
		{"house:W-1", "house/W-1"}, {"house:lab", "house/lab"}, {"House: W-1", "house/W-1"}, {"failed/house:W-1", "failed/house/W-1"},
	} {
		for _, args := range [][]string{{"put", "work", f, "--under", x.under}, {"add", x.under, "--source", "work", f}} {
			_, e := w.keep(2, args...)
			w.has(e, "work or house?")
			w.has(e, "a folder of work is written "+x.slash+".")
			w.has(e, "Nothing was stored")
		}
	}
	if left, _ := os.ReadDir(w.p("root/work/arrivals")); len(left) > 0 {
		t.Error("something was stored")
	}
	out, e := w.keep(0, "put", "work", f, "--under", "house/W-1", "--refs")
	w.has(out, "keep:work/house/W-1/page.txt sha256:")
	w.has(e, "work: folder house/W-1 (house is a project too; to store there, name no source: --under house:W-1)")
	_, e = w.keep(0, "add", "house/W-1", "--source", "work", f)
	w.has(e, "name no source: keep add house:W-1)")
	if _, e = w.keep(0, "put", "work", f, "--under", "nobody/W-1"); strings.Contains(e, "project") {
		t.Error(e)
	}
	w.keep(0, "put", "work", f, "--under", "nobody:W-1") // no project is called that
	w.rule("house", "was: [work/house]")
	out, _ = w.keep(0, "put", "work", f, "--under", "house:W-1", "--refs")
	w.has(out, "keep:house/W-1/page.txt sha256:")
}

func TestTheOldNameAfterAMove(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("in/page.txt", "one\n")
	old, _ := w.keep(0, "put", "work", f, "--under", "lab/W-1", "--refs")
	r := w.write("r.md", old)
	w.project("house", "was: [work/lab]", "main", "a")
	w.clock("2026-12-27T20:00:00Z")
	w.keep(0, "put", "house", f, "--under", "W-1")
	quiet := func() {
		t.Helper()
		out, e := w.keep(0, "latest", "work", "lab/W-1/page.txt")
		_, e2 := w.keep(4, "diff", "work", "lab/W-1/page.txt")
		_, e3 := w.keep(0, "check", "--refs-in", r)
		if w.want(out, "one\n"); strings.Contains(e+e2+e3, "house") {
			t.Error(e, e2, e3)
		}
	}
	quiet() // the project has the same version
	w.clock("2026-12-28T20:00:00Z")
	now, _ := w.keep(0, "put", "house", w.write("in/page.txt", "two\n"), "--under", "W-1", "--refs")
	says := "work/lab has moved to the project house, which has another version, read 2026-12-28T12:00-08:00: " + strings.TrimSpace(now)
	for _, args := range [][]string{{"lab/W-1/page.txt"}, {"lab/W-1/page.txt", "--json"}, {"lab/W-1/page.txt", "--refs"}, {"lab/"}, {"lab/", "--to", w.p("out")}, {}, {"--since", "1"}} {
		_, e := w.keep(0, append([]string{"latest", "work"}, args...)...)
		w.has(e, says)
	}
	w.want(first(w.keep(0, "latest", "work", "lab/W-1/page.txt")), "one\n")
	_, e := w.keep(4, "diff", "work", "lab/W-1/page.txt")
	w.has(e, "there is only one version")
	w.has(e, says)
	_, e = w.keep(0, "check", "--refs-in", r)
	w.has(e, "a newer version of what is cited came in since, in the project house")
	// a project that is away does not stop the old answer
	if err := os.Rename(w.p("house"), w.p("elsewhere")); err != nil {
		t.Fatal(err)
	}
	w.Chdir(w.dir)
	out, e := w.keep(0, "latest", "work", "lab/W-1/page.txt")
	w.want(out, "one\n")
	w.has(e, "the project house cannot be read now, and work/lab may have moved there")
	w.keep(0, "check", "--refs-in", r)
	if err := os.Rename(w.p("elsewhere"), w.p("house")); err != nil {
		t.Fatal(err)
	}
	// the old source is off the list
	w.write("cfg/sources.yaml", "house: "+w.p("house/.keep")+"\n")
	for _, args := range [][]string{{"latest", "work", "lab/W-1/page.txt"}, {"latest", "work/lab/W-1/page.txt"}, {"diff", "work", "lab/W-1/page.txt"}, {"latest", "keep:work/lab/W-1/page.txt"}} {
		_, e = w.keep(4, args...)
		w.has(e, "That has moved: keep "+args[0]+" house W-1/page.txt")
	}
	_, e = w.keep(4, "latest", "work", "lab/W-1/")
	w.has(e, "That has moved: keep latest house W-1/")
}

func TestDiffAfterAMoveWithoutCopying(t *testing.T) { // INV-33: the old source has two versions, the project only the third
	w := newWorld(t)
	w.papers()
	for _, text := range []string{"one\n", "two\n"} {
		w.keep(0, "put", "work", w.write("in/page.txt", text), "--under", "lab/W-1")
	}
	line, _ := w.keep(0, "latest", "work", "lab/W-1/page.txt", "--refs")
	r := w.write("r.md", line)
	w.project("house", "was: [work/lab]", "main", "a")
	w.clock("2026-12-27T20:00:00Z")
	w.keep(0, "put", "house", w.write("in/page.txt", "three\n"), "--under", "W-1")
	out, e := w.keep(1, "diff", "work", "lab/W-1/page.txt")
	w.has(out, "+two")
	w.has(e, "work/lab has moved to the project house, which has another version")
	_, e = w.keep(0, "check", "--refs-in", r)
	w.has(e, "came in since, in the project house")
}

func TestWhatIsWrittenOutHasItsOwnTime(t *testing.T) { // INV-38
	w := newWorld(t)
	w.papers()
	day := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	file := func(name, text, d string) string {
		p := w.write("in/"+name, text)
		if err := os.Chtimes(p, day(d), day(d)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	line, _ := w.keep(0, "put", "work", file("page.txt", "old\n", "2026-12-01"), "--under", "lab", "--refs")
	// a copy made after the day it was read: that day is nearer to the truth
	w.keep(0, "put", "work", file("copy.txt", "copy\n", "2026-12-24"), "--under", "lab", "--taken", "2026-12-05")
	w.keep(0, "latest", "work", "--to", w.p("out"))
	i, err := os.Stat(w.p("out/lab/page.txt"))
	if err != nil || !i.ModTime().Equal(day("2026-12-01")) {
		t.Fatal(i, err)
	}
	if i, err = os.Stat(w.p("out/lab/copy.txt")); err != nil || i.ModTime().After(day("2026-12-07")) || i.ModTime().Before(day("2026-12-05")) {
		t.Fatal(i, err)
	}
	// handed over again by its time, it does not come before what was read later
	w.keep(0, "declare", "notes", "--what", "x", "--who", "me", "--kind", "files", "--every", "none")
	for _, n := range []string{"page.txt", "copy.txt"} {
		w.keep(0, "put", "notes", file(n, "new\n", "2026-12-20"), "--under", "lab", "--taken", "file")
		w.keep(0, "put", "notes", w.p("out/lab/"+n), "--under", "lab", "--taken", "file")
		w.want(first(w.keep(0, "latest", "notes", "lab/"+n)), "new\n")
	}
	again, _ := w.keep(0, "latest", "work", "lab/page.txt", "--refs")
	w.want(again, line)
}

func TestAnotherSpellingOfAFolder(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "main", "a")
	f := w.write("in/page.txt", "one\n")
	w.keep(0, "put", "trips", f, "--under", "w0204/fees")
	for _, asked := range []string{"W-0204/", "w-0204/", "W_0204/", "W-0204"} {
		_, e := w.keep(4, "latest", "trips", asked)
		w.has(e, "there is: w0204/ (1 files)")
	}
	_, e := w.keep(4, "latest", "trips", "w0204/fees/Page.txt")
	w.has(e, "there is: w0204/fees/page.txt")
	_, e = w.keep(4, "diff", "trips", "W-0204/fees/page.txt")
	w.has(e, "there is: w0204/fees/page.txt")
	const says = "new folder; there is w0204 already, which differs only in spelling"
	_, e = w.keep(0, "add", "trips:W-0204", f, "--dry-run")
	w.has(e, says)
	_, e = w.keep(0, "add", "trips:W-0204/lab", f)
	w.has(e, "trips: folder W-0204/lab ("+says+")")
	if _, e = w.keep(0, "add", "trips:W-0204/more", f); strings.Contains(e, "spelling") {
		t.Error("it is there under both names by now:", e)
	}
	if _, e = w.keep(0, "add", "trips:W-02041", f); strings.Contains(e, "spelling") {
		t.Error(e)
	}
	w.keep(0, "put", "work", f, "--under", "Lab")
	_, e = w.keep(0, "put", "work", f, "--under", "lab") // a source that is no project
	w.has(e, "work: folder lab (new folder; there is Lab already, which differs only in spelling)")
}

func TestWhatOnlyTheProjectHas(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("in/page.txt", "one\n")
	w.keep(0, "put", "work", f, "--under", "house/W-1")
	w.project("house", "was: [work/house]", "main", "a")
	w.keep(0, "put", "house", f, "--under", "W-1")
	if _, e := w.keep(0, "latest", "work", "house/W-1/"); strings.Contains(e, "project") {
		t.Error(e)
	}
	for _, n := range []string{"new.txt", "more.txt"} {
		w.keep(0, "put", "house", w.write("in/"+n, n+"\n"), "--under", "W-1")
	}
	says := "only in the project house, where work/house has moved: 2 files: keep latest house"
	for _, args := range [][]string{{"house/W-1/"}, {"house/W-1/", "--to", w.p("out")}, {"house/W-1/", "--json"}} {
		_, e := w.keep(0, append([]string{"latest", "work"}, args...)...)
		w.has(e, says+" W-1/\n")
	}
	for _, args := range [][]string{{}, {"house/"}} {
		_, e := w.keep(0, append([]string{"latest", "work"}, args...)...)
		w.has(e, says+"\n")
	}
	if _, e := w.keep(0, "latest", "work", "house/W-1/page.txt"); strings.Contains(e, "project") {
		t.Error(e)
	}
	for _, verb := range []string{"latest", "diff"} {
		_, e := w.keep(4, verb, "work", "house/W-1/new.txt")
		w.has(e, "It is in the project house: keep latest house W-1/new.txt")
		_, e = w.keep(4, verb, "house:W-1/new.txt", "x")
		w.has(e, "no source is called")
	}
	_, e := w.keep(4, "latest", "house:W-1/new.txt")
	w.has(e, "That is written: keep latest house W-1/new.txt")
	_, e = w.keep(4, "latest", "house:W-1")
	w.has(e, "That is written: keep latest house W-1/")
	// the newest arrival is lost, then the whole project
	if err := os.Rename(w.p("house/.keep/arrivals/"+w.numberIn("house")+"000003"), w.p("lost")); err != nil {
		t.Fatal(err)
	}
	out, e := w.keep(0, "latest", "work", "house/W-1/page.txt")
	w.want(out, "one\n")
	w.has(e, "the project house, where work/house has moved, could not be read whole")
	w.Chdir(w.dir)
	if err := os.Rename(w.p("house"), w.p("elsewhere")); err != nil {
		t.Fatal(err)
	}
	out, e = w.keep(0, "latest", "work", "house/W-1/page.txt")
	w.want(out, "one\n")
	w.has(e, "the project house cannot be read now, and work/house may have moved there")
}
