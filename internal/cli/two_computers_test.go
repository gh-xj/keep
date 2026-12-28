package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

// computer goes to another one: with a list, a memory and a copy of the project of its own.
func (w *world) computer(name string) {
	w.Helper()
	w.Setenv("KEEP_SOURCES", w.p(name+"/cfg/sources.yaml"))
	w.Setenv("KEEP_ROOT", w.p(name+"/root"))
	if err := os.MkdirAll(w.p(name+"/trips"), 0o700); err != nil {
		w.Fatal(err)
	}
	w.Chdir(w.p(name + "/trips"))
}

// sync brings what is new of one copy to the other, as a synced folder does; only what take says.
func (w *world) sync(from, to string, take func(p string) bool) {
	w.Helper()
	root := w.p(from + "/trips")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		target := w.p(to + "/trips/" + rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if take != nil && !take(rel) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if _, err := os.Stat(target); err == nil && !strings.Contains(rel, ".last-") {
			return nil
		}
		os.Remove(target)
		return os.WriteFile(target, b, 0o600)
	})
	if err != nil {
		w.Fatal(err)
	}
}

func TestTwoComputersStoreAtOnce(t *testing.T) { // INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.sync("one", "two", nil)
	w.computer("two")
	_, e := w.keep(0, "put", w.write("two/in/b.txt", "from two\n"), "--under", "trips:W-1") // the list of this computer does not have it yet
	w.has(e, "new folder")
	b, _ := w.keep(0, "latest", "trips", "W-1/b.txt", "--refs")
	w.computer("one")
	a, _ := w.keep(0, "put", w.write("one/in/a.txt", "from one\n"), "--under", "trips:W-1", "--refs")
	w.keep(0, "put", w.write("one/in/c.txt", "same\n"), "--under", "trips:W-1")
	w.clock("2026-12-26T21:00:00Z")
	w.keep(0, "put", w.write("one/in/c.txt", "newer\n"), "--under", "trips:W-1")
	w.sync("one", "two", nil)
	w.sync("two", "one", nil)
	for _, c := range []string{"one", "two"} {
		w.computer(c)
		out, _ := w.keep(0, "check")
		w.has(out, "trips: ok")
		out, _ = w.keep(0, "latest", "trips")
		w.want(out, "W-1/a.txt\nW-1/b.txt\nW-1/c.txt\n")
		w.want(first(w.keep(0, "latest", "trips", "W-1/c.txt")), "newer\n")
		w.keep(0, "check", "--refs-in", w.write(c+"/r.md", a+b))
	}
	w.computer("two") // the newest by its time, whoever stored it
	w.clock("2026-12-26T22:00:00Z")
	w.keep(0, "put", w.write("two/in/c.txt", "newest\n"), "--under", "trips:W-1")
	w.sync("two", "one", nil)
	w.computer("one")
	w.want(first(w.keep(0, "latest", "trips", "W-1/c.txt")), "newest\n")
	w.keep(0, "check")
	out, _ := w.keep(0, "ls", "trips", "--arrivals")
	if n := regexp.MustCompile(`(?m)^[1-9]\d{3}00000[1-3] `).FindAllString(out, -1); len(n) != 5 {
		t.Error(out)
	}
	_, e = w.keep(2, "latest", "trips", "--since", "1")
	w.has(e, "several computers")
}

func TestWhatIsNotHereWholeYet(t *testing.T) { // INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
	w.sync("one", "two", nil)
	b, _ := w.keep(0, "put", w.write("one/in/b.txt", "b\n"), "--under", "trips:W-1", "--refs")
	for _, take := range []func(string) bool{
		func(p string) bool { return !strings.Contains(p, "000002/") },
		func(p string) bool { return !strings.Contains(p, "/files/") },
		func(p string) bool { return !strings.HasSuffix(p, "record.json") },
		func(p string) bool { return !strings.HasSuffix(p, "SHA256SUMS") },
		func(p string) bool { return strings.Contains(p, ".last-") },
	} {
		w.computer("two")
		os.RemoveAll(w.p("two/trips/.keep/arrivals/" + w.arrivalOf("one", 2)))
		w.sync("one", "two", take)
		w.computer("two")
		w.keep(0, "declare", "--here")
		w.want(first(w.keep(0, "latest", "trips")), "W-1/a.txt\n")
		out, _ := w.keep(0, "check")
		w.has(out, "trips: not here whole yet: 1 arrivals of another computer; the rest is ok")
		w.keep(4, "check", "--refs-in", w.write("two/r.md", b)) // neither good nor lost
		// a day later it counts as lost
		w.age("two", 48*time.Hour)
		w.keep(1, "check")
	}
	// what this computer stored itself is lost at once
	w.computer("one")
	os.Rename(w.p("one/trips/.keep/arrivals/"+w.arrivalOf("one", 2)), w.p("gone"))
	out, _ := w.keep(1, "check")
	w.has(out, "is missing")
}

// arrivalOf gives the name of the folder of an arrival that a computer stored.
func (w *world) arrivalOf(computer string, n int) string {
	w.Helper()
	b, err := os.ReadFile(w.p(computer + "/cfg/computer"))
	if err != nil {
		w.Fatal(err)
	}
	return strings.Fields(string(b))[0] + "00000" + string(rune('0'+n))
}

func (w *world) age(computer string, d time.Duration) {
	w.Helper()
	at := time.Date(2026, 12, 26, 20, 0, 0, 0, time.UTC).Add(-d)
	_ = filepath.WalkDir(w.p(computer+"/trips"), func(p string, _ fs.DirEntry, _ error) error { return os.Chtimes(p, at, at) })
}

func TestASecondCopyOfTheRules(t *testing.T) { // INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.write("one/trips/.keep/config (somebody's conflicted copy 2026-12-26).yaml", "name: trips\n")
	out, e := w.keep(1, "check")
	w.has(out, "not put there by keep")
	w.has(e, "conflicted copy")
}

func TestEveryKeepIsFound(t *testing.T) { // INV-35
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.sync("one", "two", nil)
	w.computer("two")
	w.write("two/cfg/sources.yaml", "look-in: [../]\n")
	real := func(p string) string {
		r, err := filepath.EvalSymlinks(w.p(p))
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	out, e := w.keep(1, "check")
	w.has(out, real("two/trips/.keep")+" is not in the list")
	w.has(e, "keep declare --here")
	out, _ = w.keep(0, "ls", "--json")
	w.has(out, `"not-listed"`)
	w.keep(0, "declare", "--here")
	w.keep(0, "check")
	out, _ = w.keep(0, "ls", "--json")
	w.has(out, `"folder":"`+w.p("two/trips/.keep")+`"`)
	w.has(out, `"in_project":true,"outside":null`)
	b, _ := os.ReadFile(w.p("two/cfg/sources.yaml"))
	w.has(string(b), "look-in:")
	os.Rename(w.p("two/trips"), w.p("two/moved"))
	out, _ = w.keep(4, "check")
	w.has(out, "its folder or its declaration is gone")
	w.has(out, real("two")+"/moved/.keep"+" is not in the list")
	if err := os.Chmod(w.p("two/moved"), 0); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(w.p("two/moved"), 0o700)
	out, _ = w.keep(4, "check")
	w.has(out, "nobody can say whether there is a .keep in "+real("two")+"/moved")
}

func TestWhatStaysHere(t *testing.T) { // INV-36
	w := newWorld(t)
	w.keep(0, "declare", "chat", "--kind", "files", "--what", "x", "--who", "me", "--every", "none")
	long := strings.Repeat("a line of a chat\n", 9)
	w.keep(0, "put", "chat", w.write("in/chat.txt", long))
	w.edit("chat", "stays: here\n")
	w.project("trips", "", "main", "a")
	_, e := w.keep(1, "put", w.write("in/other.txt", long), "--under", "trips:W-1")
	w.has(e, "is of chat, which stays on this computer")
	_, e = w.keep(1, "put", w.p("root/chat/arrivals/000001/files/chat.txt"), "--under", "trips:W-1")
	w.has(e, "Nothing was stored")
	w.keep(0, "put", w.write("in/mine.txt", "of my own\n"), "--under", "trips:W-1")
	w.keep(0, "put", "chat", w.write("in/empty.txt", ""), w.write("in/ok.txt", "ok\n")) // alike by chance
	w.keep(0, "put", w.p("in/empty.txt"), w.p("in/ok.txt"), "--under", "trips:W-1")
	w.keep(0, "run", "--under", "trips:W-1", "--", "echo", "ok")
	_, e = w.keep(1, "run", "--under", "trips:W-1", "--", "cat", w.p("in/other.txt"))
	w.has(e, "stays on this computer")
}

func TestTwoComputersWithOneNumber(t *testing.T) { // INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	ref, _ := w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1", "--refs")
	n := w.arrivalOf("one", 1)
	w.sync("one", "two", nil)
	w.computer("two")
	w.write("two/cfg/computer", n[:4]+" 0123456789abcdef "+w.machine("one")+"\n")
	before := tree(t, w.p("two/trips/.keep/arrivals"))
	w.keep(0, "put", w.write("two/in/b.txt", "b\n"), "--under", "trips:W-1")
	if m := w.arrivalOf("two", 1); m[:4] == n[:4] {
		t.Error("it went on with the number of the other one")
	} else if _, err := os.Stat(w.p("two/trips/.keep/arrivals/" + m)); err != nil {
		t.Error(err)
	}
	after := tree(t, w.p("two/trips/.keep/arrivals"))
	for p, was := range before {
		if after[p] != was {
			t.Error("changed: " + p)
		}
	}
	w.keep(0, "check")
	// its number was lost: it takes another one, and what it stored before is still there
	os.Remove(w.p("two/cfg/computer"))
	w.keep(0, "put", w.write("two/in/c.txt", "c\n"), "--under", "trips:W-1")
	w.want(first(w.keep(0, "latest", "trips")), "W-1/a.txt\nW-1/b.txt\nW-1/c.txt\n")
	w.keep(0, "check")

	// both had stored under one number before either saw the other: one folder with two contents
	w.computer("three")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.write("three/cfg/computer", n[:4]+" fedcba9876543210 "+w.machine("one")+"\n")
	w.keep(0, "put", w.write("three/in/z.txt", "z\n"), "--under", "trips:W-1")
	w.sync("three", "one", nil)
	w.computer("one")
	out, _ := w.keep(1, "check")
	w.has(out, "not put there by keep")
	w.keep(1, "latest", "trips", "W-1/a.txt") // nobody can say what is current
	w.want(first(w.keep(0, "latest", strings.TrimSpace(ref))), "a\n")
}

func TestShortNumbersInAProject(t *testing.T) { // INV-34
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", "old\n"), "--under", "trips:W-1")
	w.keep(0, "put", "work", w.write("in/b.txt", "b\n"), "--under", "trips:W-1")
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	if err := os.CopyFS(w.p("one/trips/.keep/arrivals"), os.DirFS(w.p("root/work/arrivals"))); err != nil {
		t.Fatal(err)
	}
	w.clock("2026-12-26T21:00:00Z")
	w.keep(0, "put", w.write("in/a.txt", "new\n"), "--under", "trips:W-1")
	w.want(first(w.keep(0, "latest", "trips", "W-1/a.txt")), "new\n")
	w.keep(0, "check")
	os.Rename(w.p("one/trips/.keep/arrivals/000001"), w.p("gone"))
	out, _ := w.keep(1, "check")
	w.has(out, "arrival 1 is missing")
	w.want(first(w.keep(1, "check")), out)
}

func TestTooLargeForTheProject(t *testing.T) { // INV-37
	w := newWorld(t)
	w.project("trips", "large: {over: 1MB, at: "+w.p("disk/trips")+"}", "main", "a")
	big := w.write("in/film.mov", strings.Repeat("0123456789", 100_001))
	_, e := w.keep(1, "put", big, "--under", "trips:W-1")
	w.has(e, "attach the disk, or make that folder once")
	os.MkdirAll(w.p("disk/trips"), 0o700)
	ref, _ := w.keep(0, "put", big, w.write("in/small.txt", "s\n"), "--under", "trips:W-1", "--refs")
	out, _ := w.keep(0, "check")
	w.has(out, "trips: ok")
	links := 0
	_ = filepath.WalkDir(w.p("trips/.keep/arrivals"), func(p string, d fs.DirEntry, _ error) error {
		if d.Type()&fs.ModeSymlink != 0 {
			links++
		}
		return nil
	})
	if links != 1 {
		t.Error(links, "links")
	}
	r := w.write("r.md", ref)
	w.keep(0, "check", "--refs-in", r)
	w.keep(0, "put", big, "--under", "trips:W-2") // its bytes are there already
	if got, _ := w.keep(0, "latest", "trips", "W-2/film.mov"); len(got) != 1_000_010 {
		t.Error(len(got))
	}
	os.Rename(w.p("disk"), w.p("away"))
	out, _ = w.keep(0, "check")
	w.has(out, "trips: not read: 1 files (the disk is not attached); the rest is ok")
	_, e = w.keep(4, "check", "--refs-in", r)
	w.keep(4, "latest", "trips", "W-1/film.mov")
	w.want(first(w.keep(0, "latest", "trips", "W-1/small.txt")), "s\n")
	w.keep(0, "latest", "trips", "--refs")
	w.clock("2027-02-01T20:00:00Z")
	out, _ = w.keep(1, "check")
	w.has(out, "files that could not be read for more than 31 days: 1 (the disk is not attached)")
	// the disk has another name now: the rules say where, not the link
	os.Rename(w.p("away"), w.p("disk2"))
	b, _ := os.ReadFile(w.p("trips/.keep/config.yaml"))
	w.write("trips/.keep/config.yaml", strings.ReplaceAll(string(b), "/disk/", "/disk2/"))
	w.keep(0, "check", "--refs-in", r)
	w.keep(0, "check")
	os.Chmod(w.p("disk2/trips/arrivals/"+w.numberIn("trips")+"000001/files/W-1/film.mov"), 0o600)
	w.write("disk2/trips/arrivals/"+w.numberIn("trips")+"000001/files/W-1/film.mov", "damaged")
	w.keep(1, "check")
	w.keep(1, "latest", "trips", "W-1/film.mov")
}

// numberIn gives the four digits of this computer.
func (w *world) numberIn(string) string {
	w.Helper()
	b, err := os.ReadFile(w.p("cfg/computer"))
	if err != nil {
		w.Fatal(err)
	}
	return strings.Fields(string(b))[0]
}

func TestOnlyInTheCloud(t *testing.T) { // INV-37
	w := newWorld(t)
	w.project("trips", "", "main", "a")
	ref, _ := w.keep(0, "put", w.write("in/a.txt", "a\n"), "--under", "trips:W-1", "--refs")
	was := store.OnlyInCloud
	defer func() { store.OnlyInCloud = was }()
	store.OnlyInCloud = func(i fs.FileInfo) bool { return i.Name() == "a.txt" }
	out, _ := w.keep(0, "check")
	w.has(out, "trips: not read: 1 files (only in the cloud)")
	out, _ = w.keep(0, "check", "--json")
	w.has(out, `"not_read":1`)
	out, _ = w.keep(0, "check", "--full") // reads it, which fetches it
	w.has(out, "trips: ok")
	f := w.p("trips/.keep/arrivals/" + w.numberIn("trips") + "000001/files/W-1/a.txt")
	os.Chmod(f, 0) // it cannot be fetched
	defer os.Chmod(f, 0o600)
	out, _ = w.keep(0, "check", "--full")
	w.has(out, "not read: 1 files")
	_, e := w.keep(4, "check", "--refs-in", w.write("r.md", ref))
	w.has(e, "")
}

func TestOldFilesKeepTheirTime(t *testing.T) { // INV-33
	w := newWorld(t)
	w.project("trips", "", "main", "a")
	at := func(s string) time.Time { x, _ := time.Parse(time.RFC3339, s); return x }
	for f, s := range map[string]string{"old/a.pdf": "2024-03-01T10:00:00Z", "old/sub/b.pdf": "2025-05-02T10:00:00Z"} {
		if err := os.Chtimes(w.write(f, f), at(s), at(s)); err != nil {
			t.Fatal(err)
		}
	}
	before := tree(t, w.p("old"))
	w.keep(0, "put", w.p("old"), "--under", "trips:W-1", "--taken", "file", "--note", "from=unknown", "--dry-run")
	w.keep(0, "put", w.p("old"), "--under", "trips:W-1", "--taken", "file", "--note", "from=unknown")
	out, _ := w.keep(0, "latest", "trips", "--json")
	w.has(out, `"modified":"2024-03-01T02:00:00-08:00"`)
	w.has(out, `"taken":"2025-05-02T03:00:00-07:00"`)
	w.has(out, `"from":"unknown"`)
	for p, was := range tree(t, w.p("old")) {
		if before[p] != was {
			t.Error("changed: " + p)
		}
	}
	w.keep(2, "put", "trips", "--nothing", "--taken", "file")
}
