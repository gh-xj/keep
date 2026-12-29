package cli

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// project makes one with a .keep, on a branch, and goes to a folder in it.
func (w *world) project(name, rules, branch, folder string) {
	w.Helper()
	w.write(name+"/.git/HEAD", "ref: refs/heads/"+branch+"\n")
	for _, d := range []string{"objects", "refs"} { // with these git takes it for a repository
		if err := os.MkdirAll(w.p(name+"/.git/"+d), 0o700); err != nil {
			w.Fatal(err)
		}
	}
	w.write(name+"/"+folder+"/x", "")
	w.Chdir(w.p(name))
	w.keep(0, "declare", name, "--here", "--what", "what it rests on", "--who", "me")
	if rules != "" {
		w.rule(name, rules)
	}
	w.Chdir(w.p(name + "/" + folder))
}

func (w *world) rule(name, add string) {
	w.Helper()
	b, err := os.ReadFile(w.p(name + "/.keep/config.yaml"))
	if err != nil {
		w.Fatal(err)
	}
	w.write(name+"/.keep/config.yaml", string(b)+add+"\n")
}

func TestWhoseTaskItIsHasToBeSaid(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("house", "", "main", "sub")
	w.project("open", "closed: anybody can read it", "main", "a")
	w.project("trips", "", "W-0040", "a")
	f := w.write("in/page.txt", "one\n")
	ref := func(want string, args ...string) string {
		t.Helper()
		out, e := w.keep(0, append([]string{"put", "--refs"}, args...)...)
		w.has(out, "keep:"+want+" sha256:")
		return e
	}
	for _, at := range []string{"trips/a", "house", "in", "open"} {
		w.Chdir(w.p(at))
		ref("trips/W-0040/page.txt", f, "--under", "trips:W-0040")
		ref("house/W-0137/more/page.txt", f, "--under", "house/W-0137/more")
		ref("house/W-0137/page.txt", "house", f, "--under", "W-0137")
		_, e := w.keep(2, "put", f, "--under", "huose:W-0137")
		w.has(e, "No project here is called huose.")
		_, e = w.keep(2, "put", "trips", f, "--under", "house:W-0137")
		w.has(e, "trips or house?")
		_, e = w.keep(1, "put", f, "--under", "open:W-1")
		w.has(e, "anybody can read it")
	}
	w.keep(1, "put", "open", f, "--under", "W-1")
	// a number alone: never stored, wherever one stands and whatever there is already
	w.Chdir(w.p("trips/a"))
	for _, u := range []string{"W-0137", "W-0137/more", "W-0040", "W-9", "failed/W-9"} {
		for _, args := range [][]string{{"put", f, "--under", u}, {"add", u, "--", "sh", "-c", "echo x; touch " + w.p("ran")}} {
			_, e := w.keep(2, args...)
			whole, begins := "--under ", "--under " // add writes the lines in its own words
			if args[0] == "add" {
				whole, begins = "", "keep add "
			}
			w.has(e, "whose is "+strings.TrimPrefix(u, "failed/")+"? Every project has its own numbers, so say it whole: "+begins)
			w.has(e, whole+"trips:"+strings.TrimPrefix(u, "failed/")+" (here)")
			w.has(e, "Nothing was stored")
		}
	}
	if _, err := os.Stat(w.p("ran")); err == nil {
		t.Error("the command was run")
	}
	_, e := w.keep(2, "put", f, "--under", "W-0137")
	w.has(e, "whole: --under house:W-0137, --under trips:W-0137 (here). Nothing") // where there is something for it comes first
	w.has(ref("trips/W-0050/page.txt", f, "--under", "trips:W-0050"), "trips: folder W-0050 (new folder)")
	if e := ref("trips/W-0050/page.txt", f, "--under", "trips:W-0050"); strings.Contains(e, ": folder") {
		t.Error(e)
	}
	// without a number the place says which source
	_, e = w.keep(2, "put", f)
	w.has(e, "which folder? Say --under trips:TASK; --under . is no folder. Used last: W-0050, W-0040.")
	w.keep(2, "put", "trips", f)
	ref("trips/page.txt", f, "--under", ".")
	ref("trips/firms/page.txt", f, "--under", "firms")
	// other sources go on as they were
	ref("work/page.txt", "work", f)
	ref("work/W-0137/page.txt", "work", f, "--under", "W-0137")
	_, e = w.keep(4, "put", "wrok", "--under", "x", f)
	w.has(e, "Did you mean work")
	w.Chdir(w.p("in"))
	w.keep(4, "put", f)
	_, e = w.keep(2, "put", f, "--under", "W-0137") // in no project the answer has the lines too
	w.has(e, "whose is W-0137? Every project has its own numbers, so say it whole: --under house:W-0137, --under trips:W-0137.")
	_, e = w.keep(2, "add", "notes", "--", "echo", "hello")
	w.has(e, "There is no .keep in this folder or above it")
	w.Chdir(w.dir)
	w.keep(0, "check")
}

func TestAProjectOnANewComputer(t *testing.T) { // INV-35
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	ref, _ := w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1", "--refs")
	w.sync("one", "two", nil)
	w.computer("two") // whose list is empty
	w.write("two/trips/docs/r.md", ref)
	w.keep(0, "check", "--refs-in", "docs")
	w.keep(0, "check", "--refs-in", ".", "--citing", strings.TrimSpace(ref))
	w.keep(0, "check")
	w.want(first(w.keep(0, "latest", "trips")), "W-1/a.txt\n")
	// looking, trying and being refused write nothing
	f := w.write("two/in/b.txt", "b\n")
	w.keep(0, "put", f, "--under", "trips:W-1", "--dry-run")
	w.keep(2, "put", f, "--under", "trips:W-1", "--covers", "never")
	w.keep(2, "put", f, "--under", "W-1")
	if _, err := os.Stat(w.p("two/cfg/sources.yaml")); err == nil {
		t.Error("the list was written")
	}
	if left, _ := os.ReadDir(w.p("two/root")); len(left) > 0 {
		t.Error("a link was made")
	}
	w.keep(0, "put", f, "--under", "trips:W-1")
	w.Chdir(w.dir)
	w.keep(0, "check", "trips")
	// another project of that name
	w.write("two/other/.keep/config.yaml", "name: trips\nwhat: x\nwho: me\n")
	w.Chdir(w.p("two/other"))
	_, e := w.keep(4, "put", f, "--under", "trips:W-1")
	w.has(e, "two sources are called trips")
	// rules that cannot be read
	w.write("two/other/.keep/config.yaml", "name: [\n")
	w.keep(4, "check")
	w.keep(4, "put", f, "--under", "trips:W-1")
}

func TestWhatCannotBeReadIsNoPermission(t *testing.T) { // INV-36
	w := newWorld(t)
	w.papers()
	w.project("house", "was: [work/house]", "main", "a")
	w.project("trips", "", "main", "a")
	f := w.write("in/a.txt", "a\n")
	w.edit("work", "stays: here\nstay: typo\n")
	_, e := w.keep(3, "put", f, "--under", "trips:W-1") // no arrivals in work: never any, or they are gone
	w.has(e, "not compared with work")
	b, _ := os.ReadFile(w.p("root/work/source.yaml"))
	w.write("root/work/source.yaml", strings.Replace(string(b), "stay: typo\n", "", 1))
	w.keep(0, "put", f, "--under", "trips:W-1")
	w.rule("house", "closd: typo") // old commands may be meant for it
	_, e = w.keep(3, "put", "work", f, "--under", "house/W-1")
	w.has(e, "work: stored here, but the project house, where work/house has moved, could not be read whole")
	w.keep(4, "put", f, "--under", "house:W-1")
}

func TestWhatMovedIntoAProject(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("in/page.txt", "one\n")
	old, _ := w.keep(0, "put", "work", f, "--under", "house/W-0137", "--refs")
	w.project("house", "was: [work/house]", "main", "a")
	out, e := w.keep(0, "put", "work", f, "--under", "house/W-0137", "--refs")
	w.has(out, "keep:house/W-0137/page.txt sha256:")
	w.has(e, "house in work has moved to the source house")
	out, _ = w.keep(0, "add", "--source", "work", "house:W-0137", "--", "echo", "x")
	w.has(out, "keep:house/W-0137/")
	out, _ = w.keep(0, "put", "work", f, "--under", "houses/W-0137", "--refs")
	w.has(out, "keep:work/houses/W-0137/page.txt")
	r := w.write("r.md", old)
	w.keep(0, "check", "--refs-in", r)
	// on a computer without the source it had before; the record says what it was called there
	n := w.numberIn("house")
	rec := w.p("house/.keep/arrivals/" + n + "000001/record.json")
	b, _ := os.ReadFile(rec)
	os.Remove(rec)
	b = []byte(strings.Replace(string(b), `"path": "W-0137/page.txt",`, `"path": "W-0137/page.txt", "was": "work/house/W-0137/page.txt",`, 1))
	w.write("house/.keep/arrivals/"+n+"000001/record.json", string(b))
	// the old source is still there and never had the bytes, or has them under another name only
	for _, name := range []string{"", "other.txt"} {
		w.write("two/cfg/sources.yaml", "house: "+w.p("house/.keep")+"\nwork: "+w.p("two/work")+"\n")
		w.Setenv("KEEP_SOURCES", w.p("two/cfg/sources.yaml"))
		if w.Setenv("KEEP_ROOT", w.p("two/root")); name == "" {
			w.write("two/work/source.yaml", "name: work\nwhat: x\nwho: me\nkind: files\nevery: none\nzone: UTC\n")
		} else {
			w.keep(0, "put", "work", w.write("in/"+name, "one\n"))
		}
		_, e = w.keep(0, "check", "--refs-in", r)
		w.has(e, "it has moved to house")
	}
	w.Setenv("KEEP_SOURCES", w.p("cfg/sources.yaml"))
	w.Setenv("KEEP_ROOT", w.p("root"))
	w.write("cfg/sources.yaml", "house: "+w.p("house/.keep")+"\n")
	_, e = w.keep(0, "check", "--refs-in", r)
	w.has(e, "it has moved to house")
	w.want(first(w.keep(0, "latest", strings.TrimSpace(old))), "one\n")
	w.keep(4, "check", "--refs-in", w.write("r2.md", "keep:other/x.txt sha256:"+strings.Repeat("0", 16)))
}

func TestWhatHasNoNameGetsOne(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	in := func(text string, args ...string) string {
		t.Helper()
		f, err := os.Open(w.write("stdin", text))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		was := os.Stdin
		os.Stdin = f
		defer func() { os.Stdin = was }()
		out, _ := w.keep(0, append([]string{"put", "work", "--refs", "-"}, args...)...)
		return out
	}
	if n := in("hi\n"); !regexp.MustCompile(`^keep:work/input-20261226-120000-[0-9a-f]{6}\.txt `).MatchString(n) {
		t.Error(n)
	}
	w.has(in("<!doctype html><p>x"), ".html sha256:")
	w.has(in(`{"a": 1}`), ".json sha256:")
	w.has(in("%PDF-1.4\n%", "--note", "from=https://www.irs.gov/pub/irs-drop/rp-25-19.pdf"), "keep:work/www.irs.gov-pub-irs-drop-rp-25-19-")
	w.has(in("<html>a", "--note", "from=https://example.org/a/"), "keep:work/example.org-a-")
	one, two := in("<html>b", "--note", "from=https://example.org/a?id=1"), in("<html>c", "--note", "from=https://example.org/a?id=2")
	if strings.Fields(one)[0] == strings.Fields(two)[0] || !strings.HasPrefix(one, "keep:work/example.org-a-") {
		t.Error(one, two)
	}
	long := strings.Fields(in("x", "--note", "from=https://example.org/"+strings.Repeat("abc/", 90)+"1"))[0]
	if len(long) > 140 || long == strings.Fields(in("x", "--note", "from=https://example.org/"+strings.Repeat("abc/", 90)+"2"))[0] {
		t.Error(long)
	}
	run := func(args ...string) string {
		t.Helper()
		out, _ := w.keep(0, append([]string{"add", "--source", "work", ".", "--"}, args...)...)
		return strings.Fields(out)[0]
	}
	a, b, c := run("echo", "c", "d"), run("echo", "c", "d"), run("echo", "-n", "c", "d")
	if a != b || a == c || !regexp.MustCompile(`^keep:work/echo-[0-9a-f]{6}\.txt$`).MatchString(a) {
		t.Error(a, b, c)
	}
}

func TestTheLineToCiteIsThereAtOnce(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	out, _ := w.keep(0, "put", "work", w.write("in/a.txt", "one\n"))
	w.has(out, "work: arrival 1: 1 new files, 0 already kept\nkeep:work/a.txt sha256:")
	out, _ = w.keep(0, "add", "--source", "work", ".", "--name", "n.txt", "--", "echo", "x")
	if !strings.HasPrefix(out, "keep:work/n.txt sha256:") || strings.Count(out, "\n") != 1 {
		t.Error(out)
	}
	for _, n := range []string{"1", "2", "3", "4"} {
		w.write("many/"+n, n)
	}
	for _, args := range [][]string{{"put", "work", w.p("many")}, {"put", "work", "--json", w.p("in/a.txt")}, {"put", "work", "--dry-run", w.p("in/a.txt")}, {"add", "--source", "work", ".", "--name", "e.txt", "--", "true"}} {
		if out, _ := w.keep(0, args...); strings.Contains(out, "keep:work/") {
			t.Error(args, out)
		}
	}
	if out, _ := w.keep(3, "add", "--source", "work", ".", "--name", "f.txt", "--", "sh", "-c", "echo x; exit 4"); strings.Contains(out, "keep:work/") {
		t.Error(out)
	}
}

func TestRunInAProject(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "main", "a")
	w.keep(0, "declare", "echo", "--kind", "files", "--what", "x", "--who", "me", "--every", "none") // what stands behind -- is the command, also when a source is called so
	for _, line := range [][]string{{"add", "trips/W-7", "--", "echo", "hello"}, {"add", "trips:W-7", "--", "pwd"}, {"add", "trips/W-7", "--", "echo", "-n", "--", "--json"}} {
		out, _ := w.keep(0, line...)
		w.has(out, "keep:trips/W-7/"+line[slices.Index(line, "--")+1]+"-")
	}
	w.keep(0, "add", "--source", "work", "trips/W-7", "--", "echo", "named")
	w.write("W-9/x", "")
	_, e := w.keep(2, "add", "--", "echo", "which folder") // add never works the folder out
	w.has(e, "the folder comes first")
	for _, line := range [][]string{{"add"}, {"add", "--"}, {"add", "work"}, {"add", "--source", "work", ".", "--"}, {"add", "--name", "x"}} {
		_, e = w.keep(2, line...)
		w.has(e, "-- COMMAND")
	}

	short := func(e, want string) {
		t.Helper()
		w.has(e, want)
		if strings.Contains(e, "keep declare") || strings.Count(e, "\n") > 2 {
			t.Error(e)
		}
	}
	_, e = w.keep(2, "add", "printf", "hello") // no folder and no --
	short(e, "keep add PROJECT:TASK -- printf hello")
	_, e = w.keep(4, "put", "a.html", "--under", "trips/W-7")
	short(e, "there is no file a.html here")
	short(e, "The source of this folder is trips")
	_, e = w.keep(4, "put", "in/a", "--under", "trips/W-7")
	short(e, "there is no file in/a here")

	w.write("free/b.html", "b")
	w.Chdir(w.p("free"))
	f := w.p("free/b.html")
	_, e = w.keep(4, "put", "b.html")
	short(e, "keep put SOURCE b.html")
	w.keep(0, "put", f, "--under", "trips/W-7") // the name says it, from anywhere
	_, e = w.keep(2, "add", "T", "--", "echo", "hello")
	short(e, "keep add T ... --source NAME")
	short(e, "Known: echo, trips, work")
	_, e = w.keep(4, "put", "news", f) // this could be a source
	w.has(e, "keep declare news")
	w.Chdir(w.p("trips"))
	w.write("trips/.keep/config.yaml", "name: trips\nwho: me\n")
	_, e = w.keep(4, "add", "T", "--", "echo", "hello")
	short(e, "config.yaml: what is missing")
}

func TestAnyFolderBehindTheNameOfAProject(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("life", "", "main", "a")
	w.project("trips", "", "main", "a")
	f := w.write("in/page.txt", "one\n")
	for _, at := range []string{"trips/a", "life", "in"} {
		w.Chdir(w.p(at))
		for under, want := range map[string]string{"life:model-y": "life/model-y", "life/model-y": "life/model-y", "life:model-y/seats": "life/model-y/seats", "trips:W-1": "trips/W-1"} {
			for _, args := range [][]string{{"put", f, "--under", under, "--refs"}, {"add", under, "--name", "page.txt", "--", "cat", f}, {"add", under, f}} {
				out, _ := w.keep(0, args...)
				w.has(out, "keep:"+want+"/page.txt sha256:")
			}
		}
		_, e := w.keep(2, "put", f, "--under", "lief:model-y")
		w.has(e, "No project here is called lief. Known: ")
		_, e = w.keep(2, "put", f, "--under", "life:")
		w.has(e, "which folder of life?")
		_, e = w.keep(2, "put", "trips", f, "--under", "life:model-y")
		w.has(e, "trips or life?")
	}
	// a source that was named keeps its folders
	for under, want := range map[string]string{"model-y": "work/model-y", "life/model-y": "work/life/model-y", "a:b": "work/a:b"} {
		out, _ := w.keep(0, "put", "work", f, "--under", under, "--refs")
		w.has(out, "keep:"+want+"/page.txt sha256:")
	}
}

func TestTheNameOfAProjectAsPeopleWriteIt(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("health", "", "main", "a")
	w.project("trips", "", "main", "a")
	f := w.write("in/page.txt", "one\n")
	for _, at := range []string{"trips/a", "health", "in"} {
		w.Chdir(w.p(at))
		for under, want := range map[string]string{"Health:W-0009": "W-0009", "Health:lab": "lab", "HEALTH:lab": "lab", "health: lab": "lab", "Health : lab/x ": "lab/x", "health: W-0009": "W-0009", "Health/W-0009": "W-0009", "Health/lab": "lab"} {
			ways := [][]string{{"put", f, "--under", under, "--refs"}, {"add", under, f}, {"add", under, "--name", "page.txt", "--", "cat", f}}
			if at != "in" { // the three ways ask the same question: all of them outside of any project
				ways = ways[:1]
			}
			for _, args := range ways {
				out, _ := w.keep(0, args...)
				w.has(out, "keep:health/"+want+"/page.txt sha256:")
			}
		}
		for _, under := range []string{"Helth:W-0009", "Helth:lab", "other: lab", "Other/W-0009", "my notes: lab", "10:30 call"} {
			for _, args := range [][]string{{"put", f, "--under", under}, {"add", under, f}} {
				_, e := w.keep(2, args...)
				w.has(e, "No project here is called ")
				w.has(e, "Known: ")
			}
		}
		_, e := w.keep(2, "put", f, "--under", "Health: ")
		w.has(e, "which folder of health?")
	}
	// a source that was named keeps its folders, also those with a colon from before
	for _, under := range []string{"Old:papers", "old: papers"} {
		ref, _ := w.keep(0, "put", "work", f, "--under", under, "--refs")
		w.has(ref, "keep:work/"+under+"/page.txt sha256:")
		w.want(first(w.keep(0, "latest", strings.TrimSpace(ref))), "one\n")
		w.want(first(w.keep(0, "latest", "work", under+"/page.txt")), "one\n")
	}
}
