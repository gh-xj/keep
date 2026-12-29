package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// halted runs keep as a program, up to where its large files are about to be put in place, or are and its arrival is not. goOn
// lets it go on from there to its end.
func (w *world) halted(placed bool, args ...string) (c *exec.Cmd, goOn func() (code int, said string)) {
	w.Helper()
	at, out := w.p("halted"), &bytes.Buffer{}
	c = program(args...)
	c.Env = append(c.Env, "KEEP_HALT="+at, "KEEP_HALT_PLACED="+fmt.Sprint(placed))
	c.Stdout, c.Stderr = out, out
	if err := c.Start(); err != nil {
		w.Fatal(err)
	}
	goOn = func() (int, string) {
		_ = os.Remove(at)
		_ = c.Wait()
		return c.ProcessState.ExitCode(), out.String()
	}
	for start := time.Now(); time.Since(start) < time.Minute; time.Sleep(time.Millisecond) {
		if _, err := os.Stat(at); err == nil {
			return c, goOn
		}
	}
	_ = c.Process.Kill()
	_, said := goOn()
	w.Fatal("it never got there:\n" + said)
	return nil, nil
}

// killed is the same, with kill -9 there.
func (w *world) killed(placed bool, args ...string) {
	w.Helper()
	c, goOn := w.halted(placed, args...)
	if err := c.Process.Kill(); err != nil {
		w.Fatal(err)
	}
	_ = c.Wait()
	goOn()
}

// twins are two projects of one name and one number, as with settings that were copied, whose large files go to one folder. Each
// has a small file, and stores a large one next, under the same number, which it gives.
func (w *world) twins() (number, a, b string) {
	w.Helper()
	w.write("disk/x", "")
	return w.twinsIn(w.p("disk"))
}

// twinsIn is the same for a folder that is there, on whatever disk.
func (w *world) twinsIn(at string) (number, a, b string) {
	w.Helper()
	small := w.write("in/small.txt", "s\n")
	w.films("one", "one/trips", "trips", at)
	w.keep(0, "put", small, "--under", "trips:W-1")
	first := w.arrivalOf("one", 1)
	settings, err := os.ReadFile(w.p("one/cfg/computer"))
	if err != nil {
		w.Fatal(err)
	}
	w.films("two", "two/trips", "trips", at)
	w.write("two/cfg/computer", string(settings))
	w.keep(0, "put", small, "--under", "trips:W-1")
	return first[:9] + "2", w.big("a.mov", "aaaaaaaaab"), w.big("b.mov", "bbbbbbbbbc")
}

func (w *world) at(computer string) {
	w.computer(computer)
	w.Chdir(w.p(computer + "/trips"))
}

// whole says that a project has its file as it was handed over.
func (w *world) whole(computer, file string) {
	w.Helper()
	w.at(computer)
	w.keep(0, "check", "trips")
	want, err := os.ReadFile(file)
	if got, _ := w.keep(0, "latest", "trips", "W-1/"+filepath.Base(file)); err != nil || got != string(want) {
		w.Errorf("%s: %d bytes come back, not the %d of the file (%v)", file, len(got), len(want), err)
	}
}

func TestWhoComesSecondMovesNothing(t *testing.T) { // INV-39: a race that was lost, and the same put again
	for _, killed := range []bool{false, true} {
		w := newWorld(t)
		n, a, b := w.twins()
		taken := "has large files of an arrival " + n + " already"
		put := []string{"put", b, "--under", "trips:W-1"}
		if killed { // and what it left says what it was about to do
			w.killed(false, put...)
			w.at("one")
			w.keep(0, "put", a, "--under", "trips:W-1")
		} else {
			_, goOn := w.halted(false, put...) // it has seen that the place is free
			w.at("one")
			w.keep(0, "put", a, "--under", "trips:W-1")
			code, said := goOn()
			if code != 1 {
				t.Errorf("exit %d", code)
			}
			w.has(said, taken)
			w.has(said, "give trips a folder of its own: at, under large:, in ")
			w.has(said, "Nothing was stored")
			w.hasNot(said, "rename")
			if left, _ := filepath.Glob(w.p("disk/.incoming/*")); len(left) > 0 {
				t.Errorf("left behind: %s", left)
			}
		}
		w.at("two")
		w.refused(taken, []string{"disk"}, put[1:]...)
		w.write("disk/.incoming/"+n+".of", "\n"+w.real("two/trips/.keep")+"\n") // as 0.12.0 left it here
		w.refused(taken, []string{"disk"}, put[1:]...)
		w.whole("one", a)

		w.write("disk2/x", "") // what it says to do
		w.rewrite("two/trips/.keep/config.yaml", w.p("disk"), w.p("disk2"))
		w.at("two")
		w.keep(0, put...)
		w.whole("two", b)
		w.whole("one", a)
	}
}

func TestALargePutThatIsStillAtItIsLeftAlone(t *testing.T) { // INV-39
	w := newWorld(t)
	n, a, b := w.twins()
	w.at("one")
	_, goOn := w.halted(true, "put", a, "--under", "trips:W-1")
	w.at("two")
	w.refused("has large files of an arrival "+n+" already", []string{"disk"}, b, "--under", "trips:W-1")
	if code, said := goOn(); code != 0 {
		t.Errorf("exit %d: %s", code, said)
	}
	w.whole("one", a)
}

func TestAProjectThatMovedAfterTheKillAsks(t *testing.T) { // INV-39: that it is the same one, nobody can prove
	w := newWorld(t)
	n, a, _ := w.twins()
	w.at("one")
	w.killed(true, "put", a, "--under", "trips:W-1")
	if err := os.Rename(w.p("one/trips"), w.p("one/else")); err != nil {
		t.Fatal(err)
	}
	w.write("one/cfg/sources.yaml", "trips: "+w.p("one/else/.keep")+"\n")
	w.Chdir(w.p("one/else"))
	w.refused("has large files of an arrival "+n+" already", []string{"disk"}, a, "--under", "trips:W-1")
	_, e := w.keep(1, "put", a, "--under", "trips:W-1")
	_, do, _ := strings.Cut(e, "move ")
	place, _, _ := strings.Cut(do, " out of there, and run this again")
	if err := os.Rename(place, w.p("mine")); err != nil { // what it says to do
		t.Fatal(err)
	}
	w.keep(0, "put", a, "--under", "trips:W-1")
	w.keep(0, "check", "trips")
}
