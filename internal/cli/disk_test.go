package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// filmAt is a project whose one large file is in the folder at.
func (w *world) filmAt(at string) (ref, config string) {
	w.Helper()
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	b, err := os.ReadFile(w.p("one/trips/.keep/config.yaml"))
	if err != nil {
		w.Fatal(err)
	}
	w.write("one/trips/.keep/config.yaml", string(b)+"large: {over: 1MB, at: "+at+"}\n")
	ref, _ = w.keep(0, "put", w.write("one/in/film.mov", strings.Repeat("0123456789", 100_001)), "--under", "trips:W-1", "--refs")
	return ref, string(b)
}

func TestOutsideWithoutALargeLineIsAProblem(t *testing.T) {
	w := newWorld(t)
	w.write("disk/x", "")
	_, plain := w.filmAt(w.p("disk"))
	w.write("one/trips/.keep/config.yaml", plain)
	out, _ := w.keep(1, "check")
	w.has(out, "no large: line")
	if err := os.RemoveAll(w.p("disk")); err != nil {
		t.Fatal(err)
	}
	w.clock("2027-05-01T00:00:00Z")
	w.keep(1, "check", "--full")
	w.write("one/cfg/sources.yaml", "trips: {folder: "+w.p("one/trips/.keep")+", large: none}\n")
	out, _ = w.keep(0, "check")
	w.has(out, "on a disk of another computer")
}

func TestADeletedFolderAboveTheLargeOneIsALoss(t *testing.T) {
	w := newWorld(t)
	w.write("disk/keep/large/x", "")
	w.filmAt(w.p("disk/keep/large"))
	w.keep(0, "check")
	if err := os.RemoveAll(w.p("disk/keep")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"check"}, {"check", "--full"}} {
		if out, _ := w.keep(1, args...); strings.Contains(out, "not attached") {
			t.Error(out)
		}
	}
}

func (w *world) repository(dir string) {
	w.Helper()
	if b, err := exec.Command("git", "init", "-q", w.p(dir)).CombinedOutput(); err != nil {
		w.Fatal(err, string(b))
	}
}

func TestGitIsSeenThroughALinkIntoARepository(t *testing.T) {
	w := newWorld(t)
	w.repository("repo")
	w.write("repo/sub/x", "")
	if err := os.Symlink(w.p("repo/sub"), w.p("link")); err != nil {
		t.Fatal(err)
	}
	w.Chdir(w.p("link"))
	w.keep(0, "declare", "lp", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("in/a.txt", "a\n"), "--under", "lp:W-1")
	w.keep(0, "check")
	if err := os.Remove(w.p("link/.keep/.gitignore")); err != nil {
		t.Fatal(err)
	}
	_, e := w.keep(1, "put", w.write("in/b.txt", "b\n"), "--under", "lp:W-1")
	w.has(e, "git would hold")
	out, _ := w.keep(1, "check")
	w.has(out, "git would hold")
}

func TestGitWouldHoldTheLargeFiles(t *testing.T) {
	w := newWorld(t)
	w.repository("big")
	w.write("big/p/x", "")
	w.write("big/.gitignore", "p/\n")
	w.filmAt(w.p("big/p"))
	w.keep(0, "check")
	w.write("big/.gitignore", "# nothing\n")
	out, _ := w.keep(1, "check")
	w.has(out, "git would hold")
	_, e := w.keep(1, "put", w.write("one/in/other.mov", strings.Repeat("9876543210", 100_001)), "--under", "trips:W-1")
	w.has(e, "git would hold")
	w.has(e, "Nothing was stored")
	if strings.Contains(e, ".keep/.gitignore") {
		t.Error("that file is not the reason", e)
	}
}

func TestAnOldCitationSaysThatThereIsANewerVersion(t *testing.T) {
	w := newWorld(t)
	w.papers()
	f := w.write("in/o.html", "the page\n")
	old, _ := w.keep(0, "put", "work", f, "--under", "house/W-1", "--refs")
	w.project("house", "was: [work/house]", "main", "a")
	w.keep(0, "put", f, "--under", "house:W-1")
	w.clock("2026-12-26T21:00:00Z")
	w.keep(0, "put", w.write("in/o.html", "the page, again\n"), "--under", "house:W-1")
	r := w.write("r.md", old)
	out, _ := w.keep(0, "check", "--refs-in", r, "--json") // the old source still has it
	w.has(out, `"older":true`)
	w.edit("work", "void: [{arrival: 1, why: moved}]\n")
	if err := os.Rename(w.p("root/work/arrivals/000001"), w.p("gone")); err != nil {
		t.Fatal(err)
	}
	out, _ = w.keep(0, "check", "--refs-in", r, "--json")
	w.has(out, `"older":true`)
	w.has(out, `"found_in":"house"`)
}

func TestAnEditedNewestRecordOfAnotherComputerIsNotTaken(t *testing.T) {
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/b.txt", "b\n"), "--under", "trips:W-1") // so that something is here
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
	w.sync("one", "two", nil)
	w.computer("two")
	w.keep(0, "declare", "--here")
	p := w.p("two/trips/.keep/arrivals/" + w.arrivalOf("one", 2) + "/record.json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(p)
	w.write(filepath.ToSlash(strings.TrimPrefix(p, w.dir+"/")), strings.ReplaceAll(string(b), `"path": "W-1/a.txt"`, `"path": "W-1/z.txt"`))
	out, _ := w.keep(0, "check")
	w.has(out, "not here whole yet: 1 arrivals of another computer")
	if got, _ := w.keep(0, "latest", "trips"); strings.Contains(got, "z.txt") {
		t.Error(got)
	}
	w.age("two", 48*time.Hour)
	out, _ = w.keep(1, "check")
	w.has(out, "record was changed")
}

func TestNothingIsRememberedOfFilesOutside(t *testing.T) {
	w := newWorld(t)
	w.write("disk/x", "")
	w.filmAt(w.p("disk"))
	a := w.arrivalOf("one", 1)
	if err := os.Remove(w.p("one/trips/.keep/arrivals/" + a + "/files/W-1/film.mov")); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "check")
	out, _ := w.keep(0, "ls", "trips", "--json")
	w.has(out, `"problems":[]`)
	if err := os.Remove(w.p("disk/arrivals/" + a + "/files/W-1/film.mov")); err != nil {
		t.Fatal(err)
	}
	out, _ = w.keep(0, "ls", "trips", "--json")
	w.has(out, `"lost"`)
}

// detach takes away the disk with the folder at, and gives how to attach it again. Only below /Volumes/ can a
// disk be away, so at becomes a link to one there that is not.
func (w *world) detach(disk, at string) func() {
	w.Helper()
	do := func(err error) {
		if err != nil {
			w.Fatal(err)
		}
	}
	do(os.Rename(w.p(disk), w.p("unplugged")))
	do(os.Mkdir(w.p(disk), 0o700))
	do(os.Symlink("/Volumes/no such disk of keep/large", w.p(at)))
	return func() {
		do(os.RemoveAll(w.p(disk)))
		do(os.Rename(w.p("unplugged"), w.p(disk)))
	}
}

// The old arrival was voided after its file had moved into a project: that one has it, so the old citation holds.
func TestAnOldCitationOfWhatIsVoidWhereItWas(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	old := strings.TrimSpace(first(w.keep(0, "put", "work", f, "--under", "house/W-1", "--refs")))
	w.project("house", "was: [work/house]", "main", "a")
	w.keep(0, "put", f, "--under", "house:W-1")
	w.write("n.md", old+"\n")
	w.keep(0, "check", "--refs-in", w.p("n.md"))
	w.edit("work", "void:\n  - {arrival: 1, why: moved}\n")
	out, e := w.keep(0, "check", "--refs-in", w.p("n.md"))
	w.has(out+e, "house")
	out, e = w.keep(0, "latest", old)
	w.want(out, "a\n")
	if strings.Contains(e, "calls void") {
		t.Error(e)
	}
	// void there too, or damaged there: it does not hold
	a := w.arrivalOf(".", 1)
	kept := w.p("house/.keep/arrivals/" + a + "/files/W-1/a.txt")
	os.Chmod(kept, 0o600)
	if err := os.WriteFile(kept, []byte("b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.keep(1, "check", "--refs-in", w.p("n.md"))
	if err := os.WriteFile(kept, []byte("a\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "check", "--refs-in", w.p("n.md"))
	c, err := os.OpenFile(w.p("house/.keep/config.yaml"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	c.WriteString("void:\n  - {arrival: " + a + ", why: x}\n")
	c.Close()
	out, _ = w.keep(1, "check", "--refs-in", w.p("n.md"))
	w.has(out, "calls void")
}
