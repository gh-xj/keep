package cli

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// disk gives a folder for large files, as it is called in the world, on a disk of that kind: an image that is made and attached
// inside the world, and taken off when the test is over. "" is the disk of this computer. again takes the disk off and attaches it
// once more. Only macOS has hdiutil; where there is none, or no image can be attached, the test is skipped and says so.
func (w *world) disk(kind string) (at string, again func()) {
	w.Helper()
	if kind == "" {
		w.write("disk/x", "")
		return "disk", func() {}
	}
	if _, err := exec.LookPath("hdiutil"); err != nil {
		w.Skipf("there is no hdiutil here, so nothing was tried on %s", kind)
	}
	image, mount := w.p("disk.dmg"), w.p("mnt")
	run := func(args ...string) string { // what went wrong, or ""
		if out, err := exec.Command("hdiutil", args...).CombinedOutput(); err != nil {
			return fmt.Sprintf("hdiutil %s: %v: %s", strings.Join(args, " "), err, out)
		}
		return ""
	}
	attach := func() string { return run("attach", "-nobrowse", "-noautoopen", "-mountpoint", mount, image) }
	detach := func() string {
		said := run("detach", mount)
		if said != "" && run("detach", "-force", mount) == "" {
			return ""
		}
		return said
	}
	if err := os.Mkdir(mount, 0o700); err != nil {
		w.Fatal(err)
	}
	said := run("create", "-size", "48m", "-fs", kind, "-volname", "KEEP", "-layout", "NONE", image)
	if said == "" {
		said = attach()
	}
	if said != "" {
		w.Skipf("no disk image could be made and attached here, so nothing was tried on %s: %s", kind, said)
	}
	w.Cleanup(func() { // before the folder of the test is deleted
		if said := detach(); said != "" {
			w.Error(said)
		}
	})
	if err := os.Mkdir(filepath.Join(mount, "keepdisk"), 0o700); err != nil {
		w.Fatal(err)
	}
	return "mnt/keepdisk", func() {
		w.Helper()
		if said := detach(); said != "" {
			w.Fatal(said)
		}
		if said := attach(); said != "" {
			w.Fatal(said)
		}
	}
}

// calledBy gives what the disk calls a folder, 0 when there is none.
func calledBy(folder string) uint64 {
	if i, err := os.Lstat(folder); err == nil {
		if s, ok := i.Sys().(*syscall.Stat_t); ok {
			return uint64(s.Ino)
		}
	}
	return 0
}

// A put is killed when its large files are in place and its arrival is not. The other project of that name and number is refused,
// and told that they can be moved out of there if nobody has such an arrival. That is done, the other project stores, and the put
// that was killed is run again. On FAT32 the folder of the other project then has the number that the disk had given to the one that
// was taken away, on ExFAT once the disk was attached again: a note that goes by that number takes it for what the killed put left.
func TestALeftoverThatWasTakenAwayFoolsNoLaterPut(t *testing.T) { // INV-39
	for _, c := range []struct {
		name, disk string
		again      bool // the disk is taken off and attached again before the other project stores
	}{{"this computer", "", false}, {"FAT32", "MS-DOS FAT32", false}, {"FAT32 attached again", "MS-DOS FAT32", true}, {"ExFAT", "ExFAT", false}, {"ExFAT attached again", "ExFAT", true}} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			at, again := w.disk(c.disk)
			n, a, b := w.twinsIn(w.p(at))
			place, taken := filepath.Join(w.p(at), "arrivals", n), "has large files of an arrival "+n+" already"
			put := []string{"put", b, "--under", "trips:W-1"}
			notes := func() []string { // not what macOS writes beside each of them on such a disk
				are, _ := filepath.Glob(filepath.Join(w.p(at), ".incoming", n+"-*.of"))
				return are
			}

			w.at("two")
			w.killed(true, put...)
			was := calledBy(place)

			w.at("one")
			_, e := w.keep(1, "put", a, "--under", "trips:W-1")
			w.has(e, taken)
			_, do, _ := strings.Cut(e, "nothing speaks of them: move ")
			folder, _, said := strings.Cut(do, " out of there, and run this again")
			if folder != place || !said || len(notes()) != 1 {
				t.Fatalf("it should say to move %s, and there should be one note, not %s:\n%s", place, notes(), e)
			}
			if err := os.CopyFS(w.p("aside"), os.DirFS(folder)); err != nil { // what it says to do: to another disk
				t.Fatal(err)
			}
			if err := os.RemoveAll(folder); err != nil {
				t.Fatal(err)
			}
			if moved := tree(t, w.p("aside")); moved[w.p("aside/files/W-1/b.mov")] == "" {
				t.Fatalf("what was moved out: %v", moved)
			}
			w.remove("aside") // and gone from there too
			if c.again {
				again()
			}

			w.at("one")
			w.keep(0, "put", a, "--under", "trips:W-1")
			w.whole("one", a)
			t.Logf("the disk called the folder that the killed put left %d, and calls the one of the other project %d", was, calledBy(place))
			if len(notes()) > 0 {
				t.Errorf("the note of the put that was killed is still there: %s", notes())
			}

			w.at("two")
			for range 2 {
				w.refused(taken, []string{at}, put[1:]...)
			}
			if left, _ := filepath.Glob(filepath.Join(w.p(at), "left-*")); len(left) > 0 {
				t.Errorf("moved aside: %s", left)
			}
			w.whole("one", a)

			// what it says to do: a folder of its own, here on the same disk. There a put of its own that was killed is found again,
			// also with the ._NAME that macOS writes beside every file and folder on such a disk
			if err := os.Mkdir(w.p(at+"2"), 0o700); err != nil {
				t.Fatal(err)
			}
			w.rewrite("two/trips/.keep/config.yaml", w.p(at)+"}", w.p(at+"2")+"}")
			w.at("two")
			w.killed(true, put...)
			w.keep(0, put...)
			if left, _ := filepath.Glob(filepath.Join(w.p(at+"2"), "left-"+n+"-*", "files", "W-1", "b.mov")); len(left) != 1 {
				t.Errorf("what the killed put left: %s", left)
			}
			w.whole("two", b)
			w.whole("one", a)
		})
	}
}

// What stands under the number counts as what the killed put left only when it holds the files that this put had built, with their
// bytes, and nothing else that could be anybody's.
func TestWhatAKilledPutLeftIsToldByWhatIsInIt(t *testing.T) { // INV-39
	const file = "files/W-1/a.mov"
	for name, c := range map[string]struct {
		do   func(w *world, place string)
		mine bool
	}{
		"as it was left": {func(w *world, place string) {}, true},
		"with what macOS writes beside files": {func(w *world, place string) {
			w.write(place+"/._files", strings.Repeat("x", 4096))
			w.write(place+"/files/W-1/._a.mov", strings.Repeat("x", 4096))
			w.write(place+"/files/.DS_Store", "x")
		}, true},
		"another file beside it": {func(w *world, place string) { w.write(place+"/files/W-1/b.txt", "b\n") }, false},
		"a large file that is called as macOS calls its own": {func(w *world, place string) {
			w.write(place+"/files/W-1/._b.mov", strings.Repeat("x", 1_000_001))
		}, false},
		"other bytes under that name": {func(w *world, place string) {
			w.remove(place + "/" + file)
			w.write(place+"/"+file, strings.Repeat("aaaaaaaaac", 100_001))
		}, false},
		"its file is gone": {func(w *world, place string) { w.remove(place + "/" + file) }, false},
		"a link in the place of its file": {func(w *world, place string) {
			w.remove(place + "/" + file)
			if err := os.Symlink(w.p("in/a.mov"), w.p(place+"/"+file)); err != nil {
				w.Fatal(err)
			}
		}, false},
		"a note that goes by the number of the folder": {func(w *world, place string) {
			notes, _ := filepath.Glob(w.p("disk/.incoming/*.of"))
			if len(notes) != 1 {
				w.Fatal(notes)
			}
			b, err := os.ReadFile(notes[0])
			if err != nil {
				w.Fatal(err)
			}
			lines := strings.SplitN(string(b), "\n", 3)
			w.remove("disk/.incoming/" + filepath.Base(notes[0]))
			w.write("disk/.incoming/"+filepath.Base(notes[0]), fmt.Sprintf("%s\n%s\n%d %d\n", lines[0], lines[1], calledBy(lines[1]), calledBy(w.p(place))))
		}, false},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			n, a, _ := w.twins()
			place := "disk/arrivals/" + n
			w.at("one")
			w.killed(true, "put", a, "--under", "trips:W-1")
			c.do(w, place)
			if !c.mine {
				w.refused("has large files of an arrival "+n+" already", []string{"disk"}, a, "--under", "trips:W-1")
				return
			}
			w.keep(0, "put", a, "--under", "trips:W-1")
			if left, _ := filepath.Glob(w.p("disk/left-" + n + "-*/" + file)); len(left) != 1 {
				t.Errorf("what the killed put left: %s", left)
			}
			w.whole("one", a)
		})
	}
}

// The other project stores the very same bytes under the same names, after what the killed put left was taken away. Its files are
// what the note of that put says, to the byte: so whoever puts large files under a number first removes the notes that speak of
// files which are nowhere, and the put that was killed is refused like any other that comes second.
func TestTheSameBytesOfAnotherProjectAreNotALeftover(t *testing.T) { // INV-39
	w := newWorld(t)
	n, _, b := w.twins()
	put := []string{"put", b, "--under", "trips:W-1"}
	w.at("two")
	w.killed(true, put...)
	if err := os.Rename(w.p("disk/arrivals/"+n), w.p("aside")); err != nil {
		t.Fatal(err)
	}
	w.at("one")
	w.keep(0, put...)
	if notes, _ := filepath.Glob(w.p("disk/.incoming/*")); len(notes) > 0 {
		t.Errorf("still there: %s", notes)
	}
	w.at("two")
	for range 2 {
		w.refused("has large files of an arrival "+n+" already", []string{"disk"}, put[1:]...)
	}
	if left, _ := filepath.Glob(w.p("disk/left-*")); len(left) > 0 {
		t.Errorf("moved aside: %s", left)
	}
	w.whole("one", b)
}

// A note is removed only when its files are nowhere. That of a put which was killed before its files were in place stays with
// what it had built.
func TestANoteWhoseFilesAreThereStays(t *testing.T) { // INV-39
	w := newWorld(t)
	n, a, b := w.twins()
	w.at("two")
	w.killed(false, "put", b, "--under", "trips:W-1")
	before := tree(t, w.p("disk/.incoming"))
	built, _ := filepath.Glob(w.p("disk/.incoming/" + n + "-*/files/W-1/b.mov"))
	notes, _ := filepath.Glob(w.p("disk/.incoming/" + n + "-*.of"))
	if len(built) != 1 || len(notes) != 1 || len(before) != 2 {
		t.Fatalf("the put that was killed should have left what it built, and its note: %v", before)
	}
	w.at("one")
	w.keep(0, "put", a, "--under", "trips:W-1")
	if now := tree(t, w.p("disk/.incoming")); !maps.Equal(now, before) {
		t.Errorf("it was:\n%v\nand is:\n%v", before, now)
	}
	w.whole("one", a)
	w.at("two")
	w.refused("has large files of an arrival "+n+" already", []string{"disk"}, b, "--under", "trips:W-1")
}

// What a killed put left is moved aside as soon as the next one finds it, before anything else can refuse that one. So a put that
// is refused after that says where it is now, and so does one that stores: "Nothing was stored" alone was not all that happened.
func TestAPutSaysWhereItMovedWhatAKilledOneLeft(t *testing.T) { // INV-39
	w := newWorld(t)
	n, a, _ := w.twins()
	put := []string{"put", a, "--under", "trips:W-1"}
	aside := func(said string) string {
		t.Helper()
		_, after, _ := strings.Cut(said, "had left under arrival "+n+" is in ")
		at, _, ok := strings.Cut(after, " now, and no arrival of this project speaks of ")
		if b, err := os.ReadFile(filepath.Join(at, "files", "W-1", "a.mov")); !ok || err != nil || len(b) != 1_000_010 {
			t.Fatalf("it should say where the file of the killed put is now (%v):\n%s", err, said)
		}
		if !strings.HasPrefix(at, w.p("disk/left-"+n+"-")) || strings.Count(said, "Nothing was stored") > 1 {
			t.Fatalf("%s", said)
		}
		return at
	}
	w.at("one")
	w.killed(true, put...)
	w.git(w.p("disk"), "init", "-q") // a reason to refuse that is found after the files were looked at
	_, said := w.keep(1, put...)
	w.has(said, "git would hold 1 large files in plain text")
	w.has(said, "What a put that was killed had left under arrival "+n+" is in ")
	w.has(said, ": keep it or delete it. If another project called trips stores into "+w.p("disk")+" too, see first that keep check is fine there. Nothing was stored.")
	first := aside(said)

	_, said = w.keep(1, put...) // nothing is there to move now, and it says nothing of it
	w.hasNot(said, "left-")
	w.remove("disk/.git")
	_, said = w.keep(0, put...)
	w.hasNot(said, "left-")
	w.whole("one", a)

	w.at("two") // and when it stores: a note, with the same words
	w.write("disk2/x", "")
	w.rewrite("two/trips/.keep/config.yaml", w.p("disk"), w.p("disk2"))
	w.killed(true, put...)
	_, said = w.keep(0, put...)
	w.has(said, "trips: note: a put that was killed had left large files under arrival "+n+". They are in "+w.p("disk2/left-"+n+"-"))
	w.has(said, " now, and no arrival of this project speaks of them: keep them or delete them. If another project called trips stores into "+w.p("disk2")+" too, see first that keep check is fine there\n")
	if left, _ := filepath.Glob(w.p("disk2/left-" + n + "-*/files/W-1/a.mov")); len(left) != 1 {
		t.Errorf("what the killed put left: %s", left)
	}
	w.whole("two", a)
	if _, err := os.Stat(first); err != nil {
		t.Error(err)
	}
}

// A put that moves what a killed one had left says where to as soon as it has moved it, and not when it ends: it copies its large
// files after that, and one that was killed or ended while it copied had moved it without a word. No later put named the folder
// then, because nothing was left for it to move, and check does not look there: a whole copy of each large file lay there unseen.
func TestAPutThatIsKilledTooHasSaidWhereItMovedWhatWasLeft(t *testing.T) { // INV-39
	w := newWorld(t)
	n, a, _ := w.twins()
	put := []string{"put", a, "--under", "trips:W-1"}
	w.at("one")
	w.killed(true, put...)             // its file is in place, and its arrival is not
	c, goOn := w.halted(false, put...) // the same put again: it has moved that aside and built the file anew, and is killed before it puts it in place
	if err := c.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_, said := goOn()
	left, _ := filepath.Glob(w.p("disk/left-" + n + "-*"))
	if len(left) != 1 {
		t.Fatalf("what the first put left should be moved aside, once: %s", left)
	}
	if b, err := os.ReadFile(filepath.Join(left[0], "files", "W-1", "a.mov")); err != nil || len(b) != 1_000_010 {
		t.Fatalf("the file of the first put should be in %s (%v)", left[0], err)
	}
	w.has(said, "trips: note: a put that was killed had left large files under arrival "+n+". They are in "+left[0]+" now, and no arrival of this project speaks of them: keep them or delete them. "+
		"If another project called trips stores into "+w.p("disk")+" too, see first that keep check is fine there\n")
	w.hasNot(said, "new files")

	_, said = w.keep(0, put...) // the third finds nothing to move, and has nothing to say of it
	w.hasNot(said, "left-")
	w.whole("one", a)
	if now, _ := filepath.Glob(w.p("disk/left-*")); len(now) != 1 || now[0] != left[0] {
		t.Errorf("moved aside: %s", now)
	}
}

// A project is let into a folder that has large files only when its arrivals say that one of them is its own. Before, any arrival
// of its own under a number that was there made them so: a project declared anew under the name of the old one was refused until
// it had two small arrivals, and then stored its large files beside those of the old one, exit 0.
func TestAProjectDeclaredAnewStaysOutOfTheFolderOfTheOldOne(t *testing.T) { // INV-39
	w := newWorld(t)
	w.write("disk/x", "")
	w.films("one", "one/trips", "trips", w.p("disk"))
	under := []string{"--under", "trips:W-1"}
	small := func(name string) {
		w.Helper()
		w.keep(0, append([]string{"put", w.write("in/"+name, name+"\n")}, under...)...)
	}
	small("s1.txt")
	a, b := w.big("a.mov", "aaaaaaaaab"), w.big("b.mov", "bbbbbbbbbc")
	w.keep(0, "put", a, "--under", "trips:W-1")
	n := w.arrivalOf("one", 2)
	old, err := os.ReadFile(w.p("disk/arrivals/" + n + "/files/W-1/a.mov"))
	if err != nil {
		t.Fatal(err)
	}

	// given up, and declared anew under the same name, its large files to go where those of the old one are: it counts from 1 again
	if err := errors.Join(os.Rename(w.p("one/trips"), w.p("one/given-up")), os.Remove(w.p("one/cfg/sources.yaml"))); err != nil {
		t.Fatal(err)
	}
	w.films("one", "one/trips", "trips", w.p("disk"))
	none := w.p("disk") + " has large files of an arrival " + n + ", and trips knows none of those that are there"
	w.refused(none, []string{"disk"}, append([]string{b}, under...)...)
	small("s2.txt")
	w.refused("has large files of an arrival "+n+" already, and trips has no record of it", []string{"disk"}, append([]string{b}, under...)...)
	small("s3.txt") // its own second arrival, with no large file in it: what stands under that number in the folder is not its own
	w.refused(none, []string{"disk"}, append([]string{b}, under...)...)
	small("s4.txt")
	w.refused(none, []string{"disk"}, append([]string{b}, under...)...)

	// what it says to do: a folder of its own
	if err := os.Mkdir(w.p("disk2"), 0o700); err != nil {
		t.Fatal(err)
	}
	w.rewrite("one/trips/.keep/config.yaml", w.p("disk")+"}", w.p("disk2")+"}")
	w.keep(0, append([]string{"put", b}, under...)...)
	w.whole("one", b)
	if is, err := os.ReadFile(w.p("disk/arrivals/" + n + "/files/W-1/a.mov")); err != nil || !bytes.Equal(is, old) {
		t.Errorf("the large file of the old project is not as it was (%v)", err)
	}
}

// The same for two projects of one name and one computer number, as with settings that were copied: the second is not let in
// beside the large files of the first when it has an arrival of its own, without a large file, under their number. Not caught, as
// INV-39 says, is what a keep before 0.13.0 let in that way, or a hand put there: such two store side by side under other
// numbers, both stay whole, and the first that comes to a number of the other is refused, and what it says to do works.
func TestATwinIsLetInOnlyWhereALargeFileIsItsOwn(t *testing.T) { // INV-39
	w := newWorld(t)
	n, a, b := w.twins()
	next := n[:9] + "3"
	move := func(from, to string) {
		t.Helper()
		if err := errors.Join(os.MkdirAll(w.p(to+"/arrivals"), 0o700), os.Rename(w.p(from+"/arrivals/"+next), w.p(to+"/arrivals/"+next))); err != nil {
			t.Fatal(err)
		}
		w.rewrite("two/trips/.keep/config.yaml", w.p(from)+"}", w.p(to)+"}")
		w.at("two")
		w.keep(0, "declare", "--here") // the links lead to the other folder now
	}
	w.at("one")
	w.keep(0, "put", a, "--under", "trips:W-1")
	w.at("two")
	w.keep(0, "put", w.write("in/small2.txt", "t\n"), "--under", "trips:W-1") // its second arrival, and no large file in it
	w.refused(w.p("disk")+" has large files of an arrival "+n+", and trips knows none of those that are there", []string{"disk"}, b, "--under", "trips:W-1")
	if err := os.Mkdir(w.p("disk2"), 0o700); err != nil { // what it says to do: a folder of its own
		t.Fatal(err)
	}
	w.rewrite("two/trips/.keep/config.yaml", w.p("disk")+"}", w.p("disk2")+"}")
	w.keep(0, "put", b, "--under", "trips:W-1")
	w.whole("one", a)
	w.whole("two", b)

	move("disk2", "disk") // as a keep before 0.13.0 left them: the large files of both in the one folder, under other numbers
	for _, number := range []string{n, next} {
		there(t, true, w.p("disk/arrivals/"+number+"/files/W-1"))
	}
	w.whole("one", a)
	w.whole("two", b)
	c, d := w.big("c.mov", "cccccccccd"), w.big("d.mov", "dddddddddf")
	w.at("two")
	w.keep(0, "put", d, "--under", "trips:W-1") // one of them is its own, so it goes on there
	w.whole("two", d)
	w.at("one")
	w.refused("give that project a folder of its own, and move "+w.p("disk/arrivals/"+next)+" into the arrivals/ of that", []string{"disk"}, c, "--under", "trips:W-2")
	if err := os.Rename(w.p("disk/arrivals/"+n[:9]+"4"), w.p("disk2/arrivals/"+n[:9]+"4")); err != nil { // its other large file goes along
		t.Fatal(err)
	}
	move("disk", "disk2")
	w.at("one")
	w.keep(0, "put", c, "--under", "trips:W-2")
	w.whole("one", a)
	w.whole("two", b)
	w.whole("two", d)
}

// A put of the first large file of a project is killed with the file in place, and a small arrival takes the number. What was left
// under it has no arrival, and its list says whose it was: the project passes it by, as before, and is not taken for another one.
// With the list deleted by hand nothing says so any more, and the put is refused until what was left is moved out of there.
func TestWhatAKilledPutLeftUnderANumberThatWasTakenSinceIsPassedBy(t *testing.T) { // INV-39
	w := newWorld(t)
	w.write("disk/x", "")
	w.films("one", "one/trips", "trips", w.p("disk"))
	a, b, c := w.big("a.mov", "aaaaaaaaab"), w.big("b.mov", "bbbbbbbbbc"), w.big("c.mov", "cccccccccd")
	w.killed(true, "put", a, "--under", "trips:W-1")
	w.keep(0, "put", w.write("in/small.txt", "s\n"), "--under", "trips:W-1")
	n := w.arrivalOf("one", 1)
	left := w.p("disk/arrivals/" + n)
	w.keep(0, "put", b, "--under", "trips:W-1")
	w.whole("one", b)
	there(t, true, left+"/files/W-1/a.mov")

	// the same, and the list of the killed put is deleted before the first large file is stored
	w = newWorld(t)
	w.write("disk/x", "")
	w.films("one", "one/trips", "trips", w.p("disk"))
	w.killed(true, "put", a, "--under", "trips:W-1")
	w.keep(0, "put", w.write("in/small.txt", "s\n"), "--under", "trips:W-1")
	n = w.arrivalOf("one", 1)
	lists, _ := filepath.Glob(w.p("disk/.incoming/" + n + "-*.of"))
	if len(lists) != 1 {
		t.Fatalf("not one list of the killed put: %s", lists)
	}
	if err := os.Remove(lists[0]); err != nil {
		t.Fatal(err)
	}
	w.refused(w.p("disk")+" has large files of an arrival "+n+", and trips knows none of those that are there", []string{"disk"}, c, "--under", "trips:W-1")
	if err := os.Rename(w.p("disk/arrivals/"+n), w.p("moved-out")); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "put", c, "--under", "trips:W-1")
	w.whole("one", c)
}

// Not caught, as INV-39 says. Whose the files under a number are is told by their bytes. A project of the same name and number
// that runs a keep before 0.13.0 leaves the list of a killed put where it is, and when it stores the very same bytes there after
// what was left was taken away, the killed put, run again, takes them for its own. They are moved aside and never deleted, the
// other one's check says that they are missing, and the note names the case in which they are not to be deleted.
func TestTheSameBytesFromAnOlderKeepAreNotToldApart(t *testing.T) { // INV-39
	w := newWorld(t)
	n, a, _ := w.twins()
	place := w.p("disk/arrivals/" + n)
	w.at("one")
	w.killed(true, "put", a, "--under", "trips:W-1")
	if err := os.Rename(place, w.p("away")); err != nil { // taken away by hand
		t.Fatal(err)
	}
	if err := os.CopyFS(place, os.DirFS(w.p("away"))); err != nil { // and the same bytes are there again, as an older keep of the other project puts them
		t.Fatal(err)
	}
	_, said := w.keep(0, "put", a, "--under", "trips:W-1")
	w.has(said, "trips: note: a put that was killed had left large files under arrival "+n+". They are in "+w.p("disk/left-"+n+"-"))
	w.has(said, "If another project called trips stores into "+w.p("disk")+" too, see first that keep check is fine there\n")
	if left, _ := filepath.Glob(w.p("disk/left-" + n + "-*/files/W-1/a.mov")); len(left) != 1 {
		t.Errorf("what was under the number: %s", left)
	}
	w.whole("one", a)
}

// Not caught, as INV-39 says, on this release too. A put is killed before its large files are in place, the other project of that
// name and number stores the very same bytes under the number, and then the folder that the killed put had built is deleted from
// .incoming by hand, without its list. A list without its folder says that the files under the number are those of that put, so
// its next put with a large file moves the finished file of the other project aside: never deleted, and the note names the case
// in which it is not to be deleted. check of the other says that it is missing, unless the same bytes were stored there again.
func TestAListLeftWithoutItsFolderSpeaksOfWhatStandsUnderTheNumber(t *testing.T) { // INV-39
	for name, same := range map[string]bool{"another file is stored": false, "the same bytes are stored again": true} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			n, _, b := w.twins()
			taken := "has large files of an arrival " + n + " already"
			w.at("two")
			w.killed(false, "put", b, "--under", "trips:W-1")
			built, _ := filepath.Glob(w.p("disk/.incoming/" + n + "-*/files/W-1/b.mov"))
			lists, _ := filepath.Glob(w.p("disk/.incoming/" + n + "-*.of"))
			if len(built) != 1 || len(lists) != 1 {
				t.Fatalf("the put that was killed should have left what it built, and its list: %s %s", built, lists)
			}
			w.at("one")
			w.keep(0, "put", b, "--under", "trips:W-1")
			w.whole("one", b)
			w.at("two")
			w.refused(taken, []string{"disk"}, b, "--under", "trips:W-1") // as long as the folder is there, or the list is gone with it

			w.remove("disk/.incoming/" + strings.TrimSuffix(filepath.Base(lists[0]), ".of")) // by hand, and the list stays
			next := b
			if !same {
				next = w.big("c.mov", "cccccccccd")
			}
			_, said := w.keep(0, "put", next, "--under", "trips:W-1")
			w.has(said, "trips: note: a put that was killed had left large files under arrival "+n+". They are in "+w.p("disk/left-"+n+"-"))
			w.has(said, "If another project called trips stores into "+w.p("disk")+" too, see first that keep check is fine there\n")
			if left, _ := filepath.Glob(w.p("disk/left-" + n + "-*/files/W-1/b.mov")); len(left) != 1 {
				t.Fatalf("the file of the other project should be there, moved and not deleted: %s", left)
			}
			w.whole("two", next)
			w.at("one")
			if same {
				w.whole("one", b)
				return
			}
			out, _ := w.keep(1, "check", "trips")
			w.has(out, "trips: arrival "+n+": files missing: 1")
		})
	}
}

// The disk of the large files is off, and an empty folder stands where it was attached: only below /Volumes is that told from the
// folder itself. A put stored its large file into it, exit 0, and with the disk back the file lay hidden under the disk and the
// arrival was without it. The arrivals of the project say that it has large files in that folder, and neither one of them nor the
// file source is there: so the put is refused, and names the three things that can be done.
func TestNoLargeFileGoesIntoAnEmptyFolderWhereItsDiskWas(t *testing.T) { // INV-37
	w := newWorld(t)
	off := func(to string) { // the disk goes, and its mount point stays
		t.Helper()
		if err := errors.Join(os.Rename(w.p("mnt"), w.p(to)), os.Mkdir(w.p("mnt"), 0o700)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(w.p("mnt"), 0o700); err != nil {
		t.Fatal(err)
	}
	w.films("one", "one/trips", "trips", w.p("mnt"))
	a, b, c := w.big("a.mov", "aaaaaaaaab"), w.big("b.mov", "bbbbbbbbbc"), w.big("c.mov", "cccccccccd")
	w.keep(0, "put", a, "--under", "trips:W-1")
	w.whole("one", a)

	off("disk")
	no := w.p("mnt") + " has no file source and none of the large files that trips has stored, so it is not the folder that they are in. A disk that is off leaves such an empty folder where it was attached, " +
		"and what is stored into that is hidden when the disk is back: attach it, or move them into this folder. If they are lost for good, write trips into " + w.p("mnt/source") + ", and run this again. Nothing was stored."
	w.refused(no, []string{"mnt"}, b, "--under", "trips:W-1")
	if left := tree(t, w.p("mnt")); len(left) > 0 {
		t.Fatalf("under the mount point: %v", left)
	}

	if err := errors.Join(os.Remove(w.p("mnt")), os.Rename(w.p("disk"), w.p("mnt"))); err != nil { // the first: the disk is attached again
		t.Fatal(err)
	}
	w.keep(0, "put", b, "--under", "trips:W-1")
	w.whole("one", a)
	w.whole("one", b)

	off("disk") // the second: they are moved into the folder
	w.refused(no, []string{"mnt"}, c, "--under", "trips:W-1")
	if err := os.Rename(w.p("disk/arrivals"), w.p("mnt/arrivals")); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "put", c, "--under", "trips:W-1")
	for _, file := range []string{a, b, c} {
		w.whole("one", file)
	}
	if owner, _ := os.ReadFile(w.p("mnt/source")); string(owner) != "trips\n" {
		t.Errorf("the folder should name its project again: %q", owner)
	}

	off("lost") // the third: they are lost, and somebody says so by hand
	d := w.big("d.mov", "dddddddddf")
	w.refused(no, []string{"mnt"}, d, "--under", "trips:W-1")
	w.write("mnt/source", "trips\n")
	w.keep(0, "put", d, "--under", "trips:W-1")
	out, _ := w.keep(1, "check", "trips")
	w.has(out, "files missing: 1")
	if got, _ := w.keep(0, "latest", "trips", "W-1/d.mov"); len(got) != 1_000_010 {
		t.Errorf("%d bytes of d.mov come back", len(got))
	}
}

// What a killed put left is moved aside and never deleted, so it takes its room. On a disk that has no room for the files twice
// the same put again is refused, each time, until somebody deletes what was moved or takes it to another disk; the first refusal
// names the folder. To finish by itself, a put would have to take over what the killed one left in place of copying again.
func TestWhatWasMovedAsideTakesTheRoomOfASecondCopy(t *testing.T) { // INV-4
	w := newWorld(t)
	at, _ := w.disk("ExFAT") // of 48 MB
	w.films("one", "one/trips", "trips", w.p(at))
	film := w.write("in/film.mov", strings.Repeat("0123456789abcdef", 26_000_000/16))
	put := []string{"put", film, "--under", "trips:W-1"}
	w.killed(true, put...)
	_, said := w.keep(1, put...)
	left, _ := filepath.Glob(filepath.Join(w.p(at), "left-*"))
	if len(left) != 1 {
		t.Fatalf("not one folder of what was left: %s\n%s", left, said)
	}
	w.has(said, "no space left on device. What a put that was killed had left under arrival "+w.arrivalOf("one", 1)+" is in "+left[0]+" now")
	w.has(said, "Nothing was stored")
	for range 2 {
		_, said = w.keep(1, put...)
		w.has(said, "no space left on device")
		w.has(said, "Nothing was stored")
	}
	if again, _ := filepath.Glob(filepath.Join(w.p(at), "left-*")); len(again) != 1 {
		t.Errorf("what was left: %s", again)
	}
	if err := os.RemoveAll(left[0]); err != nil {
		t.Fatal(err)
	}
	w.keep(0, put...)
	w.whole("one", film)
}

// A disk without hard links gets the file source made and then written, so there a put that is killed between the two leaves it
// empty on this release too. A minute later the next put moves it aside, sees that it is empty, and names the folder anew.
func TestAnEmptyNameOnADiskWithoutHardLinksIsWrittenAnew(t *testing.T) { // INV-4, INV-39
	for _, kind := range []string{"MS-DOS FAT32", "ExFAT"} {
		t.Run(kind, func(t *testing.T) {
			w := newWorld(t)
			at, _ := w.disk(kind)
			w.films("one", "one/trips", "trips", w.p(at))
			a, b := w.big("a.mov", "aaaaaaaaab"), w.big("b.mov", "bbbbbbbbbc")
			owner := w.write(at+"/source", "")
			if err := os.Link(owner, owner+"-2"); err == nil {
				t.Fatal("this disk has hard links, so it shows nothing here")
			}
			w.refused(owner+" is empty, so nobody can say whose large files these are", []string{at}, a, "--under", "trips:W-1")
			named := func(film string) {
				t.Helper()
				ago := time.Now().Add(-2 * time.Minute)
				if err := os.Chtimes(owner, ago, ago); err != nil {
					t.Fatal(err)
				}
				w.keep(0, "put", film, "--under", "trips:W-1")
				if is, err := os.ReadFile(owner); err != nil || string(is) != "trips\n" {
					t.Errorf("source says %q (%v)", is, err)
				}
				if left, _ := filepath.Glob(filepath.Join(w.p(at), ".incoming", "*")); len(left) > 0 {
					t.Errorf("left behind: %s", left)
				}
				w.whole("one", film)
			}
			named(a)
			w.write(at+"/source", "") // and with large files of the project in the folder
			named(b)
			w.whole("one", a)
		})
	}
}
