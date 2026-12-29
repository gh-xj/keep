package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// films makes a project on a computer, or in another folder of it, whose large files go to disk/, and gives a large file.
func (w *world) films(computer, folder, name, at string) {
	w.Helper()
	w.computer(computer)
	if err := os.MkdirAll(w.p(folder), 0o700); err != nil {
		w.Fatal(err)
	}
	w.Chdir(w.p(folder))
	w.keep(0, "declare", name, "--here", "--what", "x", "--who", "me")
	b, err := os.ReadFile(w.p(folder + "/.keep/config.yaml"))
	if err != nil {
		w.Fatal(err)
	}
	w.write(folder+"/.keep/config.yaml", string(b)+"large: {over: 1MB, at: "+at+"}\n")
}

func (w *world) big(name, of string) string {
	w.Helper()
	return w.write("in/"+name, strings.Repeat(of, 1_000_010/len(of)))
}

// refused says that a put, and the dry run of it, are refused and change nothing in the folders.
func (w *world) refused(want string, folders []string, args ...string) {
	w.Helper()
	before := map[string]string{}
	for _, f := range folders {
		for p, was := range tree(w.T, w.p(f)) {
			before[p] = was
		}
	}
	for _, more := range [][]string{{"--dry-run"}, nil} {
		_, e := w.keep(1, append(append([]string{"put"}, args...), more...)...)
		w.has(e, want)
		w.has(e, "Nothing was stored")
	}
	for _, f := range folders {
		for p, is := range tree(w.T, w.p(f)) {
			if before[p] != is && !strings.HasSuffix(p, ".lock") {
				w.Error("changed: " + p)
			}
			delete(before, p)
		}
	}
	for p := range before {
		w.Error("gone: " + p)
	}
}

func TestAFolderForLargeFilesServesOneProject(t *testing.T) { // INV-39
	w := newWorld(t)
	w.write("disk/x", "")
	w.films("one", "one/trips", "trips", w.p("disk"))
	w.keep(0, "put", w.big("a.mov", "aaaaaaaaab"), "--under", "trips:W-1")

	// another name
	w.films("one", "one/house", "house", w.p("disk"))
	b := w.big("b.mov", "bbbbbbbbbc")
	w.refused("belongs to the source trips", []string{"disk"}, b, "--under", "house:W-1")

	// the same name on another computer
	w.films("two", "two/trips", "trips", w.p("disk"))
	w.refused("knows none of those that are there", []string{"disk"}, b, "--under", "trips:W-1")

	// the same name on the same computer, after the first project left the list: it counts from 1 again
	w.computer("one")
	if err := os.Remove(w.p("one/cfg/sources.yaml")); err != nil {
		t.Fatal(err)
	}
	w.films("one", "one/again", "trips", w.p("disk"))
	w.refused("has no record of it", []string{"disk"}, b, "--under", "trips:W-1")
	w.keep(0, "put", w.write("in/small.txt", "s\n"), "--under", "trips:W-1")

	// the first one goes on
	if err := os.Remove(w.p("one/cfg/sources.yaml")); err != nil {
		t.Fatal(err)
	}
	w.Chdir(w.p("one/trips"))
	w.keep(0, "put", b, "--under", "trips:W-1")
	out, _ := w.keep(0, "check", "trips")
	w.has(out, "trips: ok")
}

func TestLargeFilesGoIntoNoSource(t *testing.T) { // INV-39
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", "a\n"))
	w.films("one", "one/other", "other", w.p("none"))
	w.keep(0, "put", w.p("in/a.txt"), "--under", "other:W-1")
	big := w.big("a.mov", "aaaaaaaaab")
	for i, at := range []string{"one/other/.keep", "one/p2/.keep", "root/work"} {
		name := []string{"p1", "p2", "p3"}[i]
		w.films("one", "one/"+name, name, w.p(at))
		w.refused("is where a source keeps its own arrivals", []string{at}, big, "--under", name+":W-1")
	}
}

func TestAKilledPutOfALargeFileBlocksNothing(t *testing.T) { // INV-4, INV-39
	for _, placed := range []bool{false, true} { // the large files, when the kill comes
		w := newWorld(t)
		n, a, b := w.twins()
		w.at("one")
		w.killed(placed, "put", a, "--under", "trips:W-1")
		if placed {
			taken := "has large files of an arrival " + n + " already"
			w.at("two")
			w.refused(taken, []string{"disk"}, b, "--under", "trips:W-1") // it cannot know whose they are
			w.at("one")
			proof, _ := filepath.Glob(w.p("disk/.incoming/*"))
			if len(proof) != 1 {
				t.Fatalf("not one file that says whose these are: %s", proof)
			}
			stage := strings.TrimSuffix(proof[0], ".of")
			if err := os.Mkdir(stage, 0o700); err != nil { // what it had built never left that place, so it is not what stands there
				t.Fatal(err)
			}
			w.refused(taken, []string{"disk"}, b, "--under", "trips:W-1")
			if err := os.Remove(stage); err != nil {
				t.Fatal(err)
			}
		}
		w.keep(0, "put", b, "--under", "trips:W-1", "--dry-run")
		w.keep(2, "put", w.write("in/empty", ""), "--under", "trips:W-1") // refused for a reason of its own: the proof stays
		if err := os.RemoveAll(w.p("one/cfg/state")); err != nil {        // and so it does when the state folder is gone
			t.Fatal(err)
		}
		w.keep(0, "put", b, "--under", "trips:W-1")
		w.whole("one", b)
		if left, _ := filepath.Glob(w.p("disk/.incoming/*")); len(left) > 0 {
			t.Errorf("the arrival is in place, and this is still there: %s", left)
		}
		if left, _ := filepath.Glob(w.p("disk/left-" + n + "-*/files/W-1/a.mov")); placed != (len(left) == 1) {
			t.Errorf("the bytes of the killed put: %s", left)
		}
	}
}

// A put that has made the file source writes the name into it at once. Killed between the two, it left the file empty, and every
// put after that was refused until somebody wrote the name into it by hand. One that is empty for a minute is what such a put
// left: the folder is taken as one without the file, so what is in it says whether the project may store there.
func TestAnEmptyOwnerIsSaidSo(t *testing.T) { // INV-4, INV-39
	w := newWorld(t)
	old := func() {
		t.Helper()
		w.write("disk/source", " \n")
		ago := time.Now().Add(-2 * time.Minute)
		if err := os.Chtimes(w.p("disk/source"), ago, ago); err != nil {
			t.Fatal(err)
		}
	}
	owner := func(want string) {
		t.Helper()
		if is, _ := os.ReadFile(w.p("disk/source")); string(is) != want {
			t.Errorf("source says %q, not %q", is, want)
		}
	}
	w.write("disk/source", "")
	w.films("one", "one/trips", "trips", w.p("disk"))
	a, b := w.big("a.mov", "aaaaaaaaab"), w.big("b.mov", "bbbbbbbbbc")
	w.refused(w.p("disk/source")+" is empty, so nobody can say whose large files these are: another put is just writing it, or was killed while it did. Run this again in a minute", []string{"disk"}, a, "--under", "trips:W-1")
	old()
	w.keep(0, "put", a, "--under", "trips:W-1", "--dry-run")
	owner(" \n")
	w.keep(0, "put", a, "--under", "trips:W-1") // the same put again finishes by itself
	owner("trips\n")
	w.whole("one", a)

	// emptied later, with the large files of the project in the folder: no other project gets in by it, and its own goes on
	old()
	n := w.arrivalOf("one", 1)
	w.films("one", "one/house", "house", w.p("disk"))
	w.refused(w.p("disk")+" has large files of an arrival "+n+" already, and house has no record of it", []string{"disk"}, b, "--under", "house:W-1")
	w.keep(0, "put", w.write("in/small.txt", "s\n"), "--under", "house:W-1") // it counts as the other does, and has that number now
	w.refused(w.p("disk")+" has large files of an arrival "+n+", and house knows none of those that are there", []string{"disk"}, b, "--under", "house:W-1")
	owner(" \n")
	w.Chdir(w.p("one/trips"))
	w.keep(0, "put", b, "--under", "trips:W-1")
	owner("trips\n")
	w.whole("one", a)
	w.whole("one", b)

	// by hand, as before: the name written into it
	w = newWorld(t)
	w.write("disk/source", "")
	w.films("one", "one/trips", "trips", w.p("disk"))
	big := w.big("a.mov", "aaaaaaaaab")
	w.refused("nobody can say whose", []string{"disk"}, big, "--under", "trips:W-1")
	w.write("disk/source", "trips\n")
	w.keep(0, "put", big, "--under", "trips:W-1")
}

func TestTheNamesOfADryRunAlsoWithJSON(t *testing.T) {
	w := newWorld(t)
	w.papers()
	out, e := w.keep(0, "put", "work", w.write("in/f/a.txt", "a\n"), "--under", "W-1", "--dry-run", "--refs", "--json")
	w.has(e, "it would be called W-1/a.txt")
	w.has(out, `"refs":null`)
}
