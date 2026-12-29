package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/gh-xj/keep/internal/store"
)

func TestACitationWhereASourceIsWanted(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("house", "", "main", "a")
	w.Chdir(w.dir)
	w.keep(0, "put", "work", "--under", "W-1", "--taken", "2026-12-01", w.write("in/a.txt", "one\n"))
	w.keep(0, "put", "work", "--under", "W-1", w.write("in/a.txt", "two\n"))
	w.keep(0, "add", "house:W-2", w.write("in/b.txt", "b\n"))
	ref, _ := w.keep(0, "latest", "work", "W-1/a.txt", "--refs")
	ref = strings.TrimSpace(ref)
	path, hash, _ := strings.Cut(ref, " ")
	bare := strings.TrimPrefix(path, "keep:")

	// with a hash it can mean only one thing
	for _, args := range [][]string{{ref}, {path, hash}, {bare + " " + hash}, {bare, hash}, {"work:W-1/a.txt", hash}} {
		if out, _ := w.keep(0, append([]string{"latest"}, args...)...); out != "two\n" {
			t.Errorf("%q: %q", args, out)
		}
	}
	// without one the answer is the command
	for _, x := range []string{path, bare, bare + " " + hash} {
		_, e := w.keep(2, "diff", x)
		w.has(e, "keep diff work W-1/a.txt.")
	}
	_, e := w.keep(2, "diff", "work/W-1/")
	w.has(e, "keep latest work W-1/")
	w.keep(1, "diff", "work", "W-1/a.txt")
	for _, verb := range []string{"ls", "check"} {
		for asked, want := range map[string]string{path: "keep latest work W-1/a.txt", bare: "keep latest work W-1/a.txt", "work/W-1/": "keep latest work W-1/", "house:W-2/b.txt": "keep latest house W-2/b.txt",
			"keep:work": "only work", ref: "keep latest '" + ref + "'"} {
			_, e := w.keep(4, verb, asked)
			w.has(e, want)
		}
		_, e := w.keep(4, verb, path, hash) // without quotes it is still one citation
		w.has(e, "keep latest '"+ref+"'")
	}
	_, e = w.keep(4, "ls", bare, "--arrivals")
	w.has(e, "keep latest work W-1/a.txt")
	f := w.write("in/new.txt", "new\n")
	_, e = w.keep(4, "put", ref, f)
	w.has(e, "keep put work --under W-1 FILE")
	_, e = w.keep(4, "put", "keep:house/W-2/b.txt", f)
	w.has(e, "keep put --under house:W-2 FILE")
	_, e = w.keep(2, "add", "keep:house/W-2/b.txt", f)
	w.has(e, "keep add house:W-2 "+f)
	_, e = w.keep(2, "add", path, hash, f)
	w.has(e, "keep add W-1 --source work "+f)
	_, e = w.keep(2, "add", "work/W-1/", f)
	w.has(e, "keep add W-1 --source work FILE")
	_, e = w.keep(2, "add", "lab/", f)
	w.has(e, "which project?")
	w.keep(0, "put", "work", "--under", "lab", f)
	_, e = w.keep(2, "add", "work/lab/", f)
	w.has(e, "keep add lab --source work "+f)
}

func TestAFileIsNoFolder(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("house", "", "main", "a")
	w.keep(0, "put", "work", "--under", "W-1", w.write("in/a.txt", "one\n"))
	w.keep(0, "add", "house:W-2", w.write("in/b.txt", "b\n"))
	f := w.write("in/new.txt", "new\n")
	for _, args := range [][]string{{"add", "house:W-2/b.txt"}, {"add", "house:W-2/b.txt/x"}, {"put", "--under", "house:W-2/b.txt"}, {"put", "work", "--under", "W-1/a.txt"},
		{"add", "work/W-1/a.txt"}} { // the last one stands in house, and is a file of work
		_, e := w.keep(2, append(args, f)...)
		w.has(e, "not a folder")
		w.has(e, "Nothing was stored")
	}
	w.keep(0, "add", "house:W-2", "--name", "b.txt", f) // what the answer says
	if out, _ := w.keep(0, "latest", "house", "W-2/b.txt"); out != "new\n" {
		t.Error(out)
	}
}

func TestTheZoneOfAProjectIsNotTakenInSilence(t *testing.T) {
	w := newWorld(t)
	w.project("house", "", "main", "a")
	w.Chdir(w.p("house"))
	w.keep(0, "declare", "--here")
	w.keep(0, "declare", "--here", "--zone", "America/Los_Angeles") // as it is
	_, e := w.keep(1, "declare", "--here", "--zone", "Asia/Shanghai")
	w.has(e, "not used: --zone.")
	out, _ := w.keep(0, "declare", "--here", "--json")
	var j struct{ Source, Zone string }
	if err := json.Unmarshal([]byte(out), &j); err != nil || j.Source != "house" || j.Zone != "America/Los_Angeles" {
		t.Error(out, err)
	}
	w.keep(2, "declare", "two", "--here", "--what", "x", "--who", "me", "--zone", "Local")

	_, e = w.keep(0, "check", "house")
	w.hasNot(e, "names no zone")
	w.keep(0, "put", "--under", "house:W-1", w.write("in/a.txt", "one\n"))
	b, err := os.ReadFile(w.p("house/.keep/config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	w.write("house/.keep/config.yaml", strings.Replace(string(b), "zone: America/Los_Angeles\n", "", 1))
	store.Localtime = w.p("elsewhere") // another computer
	if err := os.Symlink("/usr/share/zoneinfo/Asia/Shanghai", store.Localtime); err != nil {
		t.Fatal(err)
	}
	_, e = w.keep(0, "check", "house")
	w.has(e, "names no zone")
	w.has(e, "zone: America/Los_Angeles, which is that of its newest arrival")
}

func TestSinceGivesWhatWentBack(t *testing.T) { // INV-22
	w := newWorld(t)
	w.papers()
	for _, v := range []string{"one", "two", "one"} {
		w.keep(0, "put", "work", w.write("in/a.txt", v+"\n"))
	}
	if out, _ := w.keep(0, "latest", "work", "--since", "2"); out != "a.txt\n" {
		t.Errorf("%q", out)
	}
	if out, _ := w.keep(0, "latest", "work", "a.txt", "--since", "2"); out != "one\n" {
		t.Errorf("%q", out)
	}
	if out, _ := w.keep(0, "latest", "work", "--since", "3"); out != "" {
		t.Errorf("%q", out)
	}

	w.chat()
	for _, v := range []string{"one", "two", "one", "one"} {
		w.keep(0, "put", "chat", w.write("in/ann.jsonl", msg(1, "2026-12-26T10:00:00Z", v)))
	}
	if out, _ := w.keep(0, "latest", "chat", "--since", "2"); out != "ann\n" { // its content was given, but not its name
		t.Errorf("%q", out)
	}
	if out, _ := w.keep(0, "latest", "chat", "--since", "3"); out != "" {
		t.Errorf("%q", out)
	}
	w.keep(0, "latest", "chat", "--since", "3", "--to", w.p("none")) // no empty file for a chat in which nothing is new
	if left, _ := os.ReadDir(w.p("none")); len(left) != 0 {
		t.Error(left)
	}
}

func TestAListSaysThatTheNewestIsDoubtful(t *testing.T) { // INV-9
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", strings.Repeat("a line\n", 2000)))
	w.keep(3, "put", "work", w.write("in/a.txt", "a line\n"))
	for _, how := range []string{"--refs", "--json"} {
		_, e := w.keep(0, "latest", "work", how)
		w.has(e, "newest version is doubtful")
	}
}

func TestAFolderThatIsThereOrWasAFile(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("house", "was: [work/moved]", "main", "a")
	c := w.write("in/c.txt", "c\n")
	w.keep(0, "put", "work", w.write("in/todo", "t\n"))
	w.keep(0, "add", "house:work/todo", w.write("in/b.txt", "b\n"))
	w.keep(0, "add", "work/todo", c) // a folder that house has already
	w.keep(0, "add", "house:t", w.write("in/file.log", "one\n"), w.write("in/report", "r\n"))

	// a file that is a folder now: the answer says what works
	_, e := w.keep(2, "add", "house:t/report", c)
	w.has(e, "hand over that folder whole, as report and into the same place")
	w.write("new/report/i.html", "i\n")
	w.keep(0, "add", "house:t", w.p("new/report"))
	w.keep(0, "add", "house:t/report", c)

	// an old name of a file that moved: one answer, and it works
	for _, where := range []string{w.p("house"), w.dir} {
		w.Chdir(where)
		for _, args := range [][]string{{"add", "work/moved/t/file.log", c}, {"add", "moved/t/file.log", "--source", "work", c}, {"put", "work", "--under", "moved/t/file.log", c}} {
			_, e := w.keep(2, args...)
			w.has(e, "A new version of it: "+map[string]string{"add": "keep add house:t", "put": "keep put --under house:t"}[args[0]]+" --name file.log FILE. If it has become a folder")
		}
		_, e := w.keep(2, "add", "keep:work/moved/t/file.log", c)
		w.has(e, "keep add house:t "+c)
	}
	w.keep(0, "add", "house:t", "--name", "file.log", c)

	// nobody can say what a lost source had: no refusal
	if err := os.Remove(w.p("root/work/source.yaml")); err != nil {
		t.Fatal(err)
	}
	w.Chdir(w.p("house"))
	_, e = w.keep(0, "add", "work/x.txt", c)
	w.has(e, "new folder")
	_, e = w.keep(4, "put", "work", c)
	w.has(e, "othing was stored")
}
