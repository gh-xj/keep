package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gh-xj/keep/internal/store"
)

// What the review before 0.6.0 found.

func TestAProjectThatIsNotHereWhole(t *testing.T) { // INV-35
	w := newWorld(t)
	w.project("outer", "", "main", "inner")
	w.keep(0, "declare", "inner", "--here", "--what", "x", "--who", "me")
	f := w.write("in/b.txt", "b\n")
	// the nearest one counts, not the outermost
	ref, _ := w.keep(0, "put", f, "--under", ".", "--refs")
	w.has(ref, "keep:inner/b.txt ")
	os.Remove(w.p("outer/inner/.keep/config.yaml"))
	for _, args := range [][]string{{"put", f, "--under", "page"}, {"put", f, "--under", "outer:W-1"}, {"add", "page", "--", "touch", w.p("ran")}} {
		_, e := w.keep(4, args...)
		w.has(e, "outer/inner/.keep")
		w.has(e, "has no config.yaml")
	}
	there(t, false, w.p("ran"))
	w.Chdir(w.dir)
	w.write("cfg/sources.yaml", "look-in: ["+w.p("")+"]\nouter: "+w.p("outer/.keep")+"\n")
	out, e := w.keep(4, "check")
	w.has(out+e, "outer/inner/.keep")
	w.has(out+e, "has no config.yaml")
	// a file of that name is nothing of ours
	os.RemoveAll(w.p("outer/inner/.keep"))
	w.write("outer/inner/.keep", "")
	w.keep(0, "check")
	w.Chdir(w.p("outer/inner"))
	ref, _ = w.keep(0, "put", f, "--under", "page", "--refs")
	w.has(ref, "keep:outer/page/b.txt ")
}

func TestWhatMovedIsNotStoredInItsOldFolder(t *testing.T) { // INV-36
	w := newWorld(t)
	w.papers()
	w.project("house", "was: [work/house]", "main", "a")
	w.project("other", "", "main", "a")
	f := w.write("in/a.txt", "a\n")
	w.write("in/house/W-1/a.txt", "a\n")
	w.write("in/House/W-1/a.txt", "a\n")
	for _, args := range [][]string{
		{"put", "work", f, "--name", "house/W-1/o.html"},
		{"put", "work", w.p("in/house")},
		{"put", "work", f, "--under", "failed/house/W-1"},
		{"put", "work", f, "--under", "house"},
		{"add", "--source", "work", ".", "--name", "house/W-1/r.txt", "--", "touch", w.p("ran")},
		{"add", "--source", "work", "HOUSE", "--", "touch", w.p("ran")},
	} {
		_, e := w.keep(1, args...)
		w.has(e, "has moved to the source house")
		if args[0] == "add" {
			w.has(e, "keep add house:")
		} else {
			w.has(e, "--under house:")
		}
	}
	there(t, false, w.p("ran"))
	_, e := w.keep(2, "put", "work", f, "--under", "house/W-1/../notes")
	w.has(e, "Nothing was stored")
	there(t, false, w.p("root/work/arrivals"))
	w.keep(0, "put", "work", f, "--under", "house/W-1") // this one says whose it is, and goes there
	out, _ := w.keep(0, "put", "work", f, "--under", "House/W-1", "--refs")
	w.has(out, "keep:house/W-1/a.txt")
	w.want(first(w.keep(0, "latest", "house")), "W-1/a.txt\n")
	w.keep(0, "put", "work", f, "--under", "houses")
	// a project that cannot be read may be the one that is meant, and holds up nothing else
	w.Chdir(w.dir)
	w.rule("other", "closd: typo")
	w.keep(4, "put", "work", f, "--under", "Other/W-1")
	w.keep(0, "put", "work", f, "--under", "mine")
}

func TestAnOldCitationIsLookedForWhereItWent(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	f := w.write("in/o.html", "the page\n")
	old, _ := w.keep(0, "put", "work", f, "--under", "house/W-1", "--refs")
	w.keep(0, "put", "work", f, "--under", "mine/W-9")
	w.project("house", "was: [work/house]", "main", "a")
	w.keep(0, "put", f, "--under", "house:W-1")
	if err := os.Rename(w.p("root/work/arrivals/000001"), w.p("gone")); err != nil {
		t.Fatal(err)
	}
	w.edit("work", "void: [{arrival: 1, why: moved}]\n")
	got, e := w.keep(0, "latest", strings.TrimSpace(old))
	w.want(got, "the page\n")
	_, e2 := w.keep(0, "check", "--refs-in", w.write("r.md", old))
	w.has(e+e2, "it has moved to house")
	// a name it never had stays wrong
	w.keep(1, "check", "--refs-in", w.write("r2.md", strings.Replace(old, "house/W-1", "house/W-2", 1)))
}

func TestWhatStaysGoesNowhereElse(t *testing.T) { // INV-36
	w := newWorld(t)
	w.papers()
	w.chat()
	w.project("trips", "", "main", "a")
	script := w.write("in/s.sh", "# what somebody told me and nobody else is to read, longer than that\necho hi\n")
	w.keep(0, "put", "work", script)
	short := w.write("in/short.txt", "short\n")
	w.keep(0, "put", "work", short)
	w.edit("work", "stays: here\n")
	w.edit("chat", "stays: here\n")
	stored := func() int {
		l, _ := filepath.Glob(w.p("trips/.keep/arrivals/*"))
		return len(l)
	}
	no := func(args ...string) {
		t.Helper()
		_, e := w.keep(1, args...)
		w.has(e, "stays on this computer")
		if n := stored(); n != 0 {
			t.Fatalf("%q was stored", args)
		}
	}
	in := w.p("root/work/arrivals/000001/files/s.sh")
	no("add", "trips:W-1", "--", "sh", in)
	no("add", "trips:W-1", "--", "sh", script)
	at := w.p("root/work/arrivals/000002/files/short.txt")
	no("put", at, "--under", "trips:W-1")
	if _, err := os.Stat(strings.ToUpper(at)); err == nil { // a disk that takes either case
		no("put", strings.Replace(at, "/root/work/", "/ROOT/Work/", 1), "--under", "trips:W-1")
	}
	// rows that came in two arrivals and go out as one file
	w.keep(0, "put", "chat", w.write("one/ann.jsonl", `{"id":"1","text":"the first of two messages, long enough"`+stamp))
	w.keep(0, "put", "chat", w.write("two/ann.jsonl", `{"id":"2","text":"the second of two messages, long enough"`+stamp))
	all, _ := w.keep(0, "latest", "chat", "ann")
	no("put", w.write("in/export.txt", "from the chat:\n"+all), "--under", "trips:W-1")
	no("add", "trips:W-1", "--", "cat", w.p("in/export.txt"))
	w.keep(0, "put", w.write("in/mine.jsonl", `{"id":"1","text":"a message of another kind, that is mine"`+stamp), "--under", "trips:W-1")
}

func TestADeletedFolderForLargeFilesIsALoss(t *testing.T) { // INV-37
	w := newWorld(t)
	w.write("disk/large/x", "")
	w.project("trips", "large: {over: 1MB, at: "+w.p("disk/large")+"}", "main", "a")
	w.keep(0, "put", w.write("in/film.mov", strings.Repeat("0123456789", 100_001)), "--under", "trips:W-1")
	w.keep(0, "check")
	attach := w.detach("disk", "disk/large") // nobody can tell
	out, _ := w.keep(0, "check")
	w.has(out, "the disk is not attached")
	attach()
	w.keep(0, "check")
	os.RemoveAll(w.p("disk/large"))
	for _, args := range [][]string{{"check"}, {"check", "--full"}} {
		out, _ = w.keep(1, args...)
		if strings.Contains(out, "not attached") {
			t.Error(out)
		}
	}
}

func TestGitWouldHoldTheOriginalsOfAProject(t *testing.T) { // INV-15
	w := newWorld(t)
	w.project("trips", "", "main", "a")
	f := w.write("in/a.txt", "a\n")
	w.keep(0, "put", f, "--under", "trips:W-1")
	file := w.p("trips/.keep/arrivals/" + w.numberIn("trips") + "000001/files/W-1/a.txt")
	if i, err := os.Stat(file); err != nil || i.Mode().Perm() != 0o400 { // INV-1
		t.Errorf("%v %v", i.Mode(), err)
	}
	w.write("trips/.keep/.gitignore", "# nothing\n")
	_, e := w.keep(1, "put", w.write("in/b.txt", "b\n"), "--under", "trips:W-1")
	w.has(e, "git would hold")
	w.has(e, "Nothing was stored")
	w.keep(1, "check")
}

func TestAFileThatGrowsIsNotTaken(t *testing.T) { // INV-3
	w := newWorld(t)
	w.papers()
	f := w.write("in/log.txt", "start\n")
	grows := 0 // so many copies find it changed at their end
	defer func(was func(string)) { store.Copied = was }(store.Copied)
	store.Copied = func(from string) {
		if grows--; filepath.Base(from) != "log.txt" || grows < 0 {
			return
		}
		o, err := os.OpenFile(f, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(o, "more")
		o.Close()
	}
	grows = 1000
	_, e := w.keep(1, "put", "work", f)
	w.has(e, "still being written")
	there(t, false, w.p("root/work/arrivals/000001"))
	grows = 2 // then the writer is done, and all of it is taken
	w.keep(0, "put", "work", f)
	b, _ := os.ReadFile(f)
	w.want(first(w.keep(0, "latest", "work", "log.txt")), string(b))
}

func TestAProjectThatIsAwayHoldsUpNoOther(t *testing.T) { // INV-36
	w := newWorld(t)
	w.papers()
	for _, p := range []string{"trips", "house", "garden"} {
		w.project(p, "", "main", "a")
	}
	w.Chdir(w.dir)
	os.Rename(w.p("house"), w.p("elsewhere"))
	w.rule("garden", "closd: typo")
	f := w.write("in/a.txt", "a\n")
	w.keep(0, "put", f, "--under", "trips:W-1")
	w.keep(0, "put", "work", f)
	w.keep(0, "add", "trips:W-1", "--", "echo", "hello")
	// a source that may be one that stays is asked before the command runs
	w.edit("work", "stay: typo\n")
	_, e := w.keep(4, "add", "trips:W-1", "--", "touch", w.p("ran"))
	w.has(e, "work has to be asked first")
	w.has(e, "Nothing was run")
	there(t, false, w.p("ran"))
}
