package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAnothersGapIsSaidAndBlocksNothing(t *testing.T) { // INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
	w.sync("one", "two", nil)
	w.computer("two")
	w.keep(0, "put", w.write("two/in/mine.txt", "mine\n"), "--under", "trips:W-1")
	w.computer("one")
	w.clock("2026-12-26T21:00:00Z")
	w.keep(0, "put", w.write("one/in/a.txt", "newer\n"), "--under", "trips:W-1")
	second := w.arrivalOf("one", 2)
	w.sync("one", "two", func(p string) bool { return !strings.Contains(p, second+"/") }) // it is on its way
	w.computer("two")
	got, e := w.keep(0, "latest", "trips", "W-1/a.txt")
	w.want(got, "a\n")
	w.has(e, "not here whole yet: 1 arrivals of another computer, so something newer may have been stored there")
	_, e = w.keep(4, "diff", "trips", "W-1/a.txt")
	w.has(e, "not here whole yet: 1 arrivals of another computer, so something newer may have been stored there")
	out, _ := w.keep(0, "check")
	w.has(out, "not here whole yet: 1 arrivals of another computer")
	w.age("two", 48*time.Hour) // two days later it counts as lost
	w.want(first(w.keep(0, "latest", "trips", "W-1/mine.txt")), "mine\n")
	_, e = w.keep(0, "latest", "trips", "W-1/a.txt")
	w.has(e, "arrival "+second)
	out, _ = w.keep(1, "check")
	w.has(out, "arrival "+second)
}

func TestSharedBytesOnTheirWay(t *testing.T) { // INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
	ref, _ := w.keep(0, "put", w.p("one/in/a.txt"), "--under", "trips:W-2", "--refs") // its bytes are in the first arrival
	w.sync("one", "two", func(p string) bool { return !strings.Contains(p, w.arrivalOf("one", 1)+"/") })
	w.computer("two")
	w.keep(0, "declare", "--here")
	w.keep(0, "check")
	w.keep(4, "check", "--refs-in", w.write("r.md", ref))
	w.keep(4, "latest", "trips", "W-2/a.txt")
	// each computer keeps its own copy, so none of them needs the other one's
	w.sync("one", "two", nil)
	w.keep(0, "put", w.p("one/in/a.txt"), "--under", "trips:W-3")
	if _, err := os.Stat(w.p("two/trips/.keep/arrivals/" + w.arrivalOf("two", 1) + "/files/W-3/a.txt")); err != nil {
		t.Error(err)
	}
}

func TestEachComputerSaysWhereItsLargeFilesAre(t *testing.T) { // INV-37
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.write("one/disk/x", "")
	conf := func(c, text string) { w.write(c+"/cfg/sources.yaml", "trips: "+text+"\n") }
	b, _ := os.ReadFile(w.p("one/trips/.keep/config.yaml"))
	w.write("one/trips/.keep/config.yaml", string(b)+"large: {over: 1MB}\n")
	big := w.write("one/in/film.mov", strings.Repeat("0123456789", 100_001))
	_, e := w.keep(1, "put", big, "--under", "trips:W-1")
	w.has(e, "nothing says where such files go on this computer")
	conf("one", "{folder: "+w.p("one/trips/.keep")+", large: ../disk}")
	ref, _ := w.keep(0, "put", big, "--under", "trips:W-1", "--refs")
	rec, _ := os.ReadFile(w.p("one/trips/.keep/arrivals/" + w.arrivalOf("one", 1) + "/record.json"))
	w.has(string(rec), `"outside": true`)
	if strings.Contains(string(rec), "one/disk") {
		t.Error("the record names the disk")
	}
	out, _ := w.keep(0, "ls", "--json")
	w.has(out, `"outside":"`+w.p("one/disk")+`"`)
	w.sync("one", "two", func(p string) bool { return !strings.HasSuffix(p, ".mov") })
	w.computer("two") // it has no such disk, for good
	conf("two", "{folder: "+w.p("two/trips/.keep")+", large: none}")
	for _, now := range []string{"2026-12-26T22:00:00Z", "2027-05-01T00:00:00Z"} {
		w.clock(now)
		out, _ = w.keep(0, "check")
		w.has(out, "not read: 1 files (on a disk of another computer)")
	}
	w.keep(4, "check", "--refs-in", w.write("r.md", ref))
	// a broken link is no damage, and is made again
	w.computer("one")
	link := w.p("one/trips/.keep/arrivals/" + w.arrivalOf("one", 1) + "/files/W-1/film.mov")
	os.Remove(link)
	_, e = w.keep(0, "check")
	w.has(e, "keep declare --here")
	w.keep(0, "check", "--refs-in", w.p("r.md"))
	w.keep(0, "declare", "--here")
	if to, _ := filepath.EvalSymlinks(link); !strings.HasSuffix(to, "/film.mov") {
		t.Error(to)
	}
	if _, e = w.keep(0, "check"); strings.Contains(e, "links") {
		t.Error(e)
	}
}

func TestOnlyHere(t *testing.T) { // INV-36
	w := newWorld(t)
	w.papers()
	w.edit("work", "stays: only-here\n")
	out, _ := w.keep(0, "ls", "--json")
	w.has(out, `"stays":"only-here"`)
	long := strings.Repeat("a line of a chat\n", 9)
	w.keep(0, "put", "work", w.write("in/a.txt", long))
	w.project("trips", "", "main", "a")
	w.keep(1, "put", w.write("in/b.txt", long), "--under", "trips:W-1")
	w.Chdir(w.dir)
	w.edit("work", "stays: there\n")
	w.keep(4, "check", "work")
}

func TestLsForgetsWhatItLetPass(t *testing.T) { // INV-27
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
	w.keep(0, "put", w.write("one/in/b.txt", "b\n"), "--under", "trips:W-1")
	w.sync("one", "two", func(p string) bool { return !strings.Contains(p, "/files/W-1/b") })
	w.computer("two")
	w.keep(0, "declare", "--here")
	at := time.Date(2026, 12, 26, 19, 0, 0, 0, time.UTC)
	_ = filepath.WalkDir(w.p("two/trips"), func(p string, _ os.DirEntry, _ error) error { return os.Chtimes(p, at, at) })
	out, _ := w.keep(0, "ls", "trips", "--json")
	w.has(out, `"problems":[]`)
	w.clock("2026-12-29T20:00:00Z")
	out, _ = w.keep(0, "ls", "trips", "--json")
	w.has(out, `"code":"lost"`)
}

func TestRefsInNamesWhatIsNoText(t *testing.T) { // INV-31
	w := newWorld(t)
	w.papers()
	ref, _ := w.keep(0, "put", "work", w.write("in/a.txt", "a\n"), "--refs")
	w.write("notes/good.md", ref)
	w.write("notes/wide.txt", "\xff\xfek\x00e\x00e\x00p\x00")
	_, e := w.keep(0, "check", "--refs-in", w.p("notes"))
	w.has(e, "notes/wide.txt")
	out, _ := w.keep(0, "check", "--json", "--refs-in", w.p("notes"))
	w.has(out, `"not_text":[`)
}
