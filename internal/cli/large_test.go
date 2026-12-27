package cli

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

const video = "root/bank/arrivals/000001/files/v.mp4"

// film puts one file of 64 MB, the size from which a file is not read every day.
func film(t *testing.T) *world {
	w := newWorld(t)
	w.set("none")
	p := w.write("in/v.mp4", "made up")
	if err := os.Truncate(p, 64<<20); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "put", "bank", p)
	return w
}

// hurt changes the first byte of the stored film; size and time stay.
func (w *world) hurt(b string) {
	w.Helper()
	p := w.p(video)
	i, err := os.Stat(p)
	if err != nil {
		w.Fatal(err)
	}
	_ = os.Chmod(p, 0o600)
	f, err := os.OpenFile(p, os.O_WRONLY, 0)
	if err != nil {
		w.Fatal(err)
	}
	_, _ = f.WriteAt([]byte(b), 0)
	f.Close()
	if err := os.Chtimes(p, i.ModTime(), i.ModTime()); err != nil {
		w.Fatal(err)
	}
}

// rot changes the film as a disk that goes bad does: nothing about the file tells. A write by a program
// cannot be hidden from keep, so the test makes the memory agree with it.
func (w *world) rot(b string) {
	w.Helper()
	old := w.stamp()
	w.hurt(b)
	m, err := os.ReadFile(w.p("cfg/state/read-bank"))
	if err != nil || !bytes.Contains(m, []byte(old)) {
		w.Fatal("not remembered: ", old, err)
	}
	_ = os.WriteFile(w.p("cfg/state/read-bank"), bytes.ReplaceAll(m, []byte(old), []byte(w.stamp())), 0o600)
}

func (w *world) stamp() string {
	i, err := os.Stat(w.p(video))
	if err != nil {
		w.Fatal(err)
	}
	t := i.Sys().(*syscall.Stat_t)
	sec, nsec := changed(t)
	return fmt.Sprintf("%d-%d-%d.%d-%d", i.Size(), i.ModTime().UnixNano(), sec, nsec, t.Ino)
}

func (w *world) day(n int) {
	w.clock(time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC).AddDate(0, 0, n).Format(time.RFC3339))
}

const passed = "large files not read this time: 1"

func TestLargeFileIsReadOnceAMonth(t *testing.T) { // INV-5
	w := film(t)
	w.day(0)
	if out, _ := w.keep(0, "check"); strings.Contains(out, "not read") {
		t.Fatal("the first check reads it: " + out)
	}
	for _, n := range []int{1, 14, 29} {
		w.day(n)
		out, _ := w.keep(0, "check")
		w.has(out, passed+", all read on 2026-12-27 or later")
	}
	w.day(3)
	w.rot("X")
	out, _ := w.keep(0, "check")
	w.has(out, passed)                             // the one delay there is
	for _, n := range []int{30, 31, 45, 60, 200} { // also when nobody looked on the day itself
		w.day(n)
		out, _ := w.keep(1, "check")
		w.has(out, "bank: arrival 1: files changed: 1")
	}
	w.hurt("m") // as it was
	w.keep(0, "check")
	w.day(201)
	out, _ = w.keep(0, "check")
	w.has(out, passed)
}

func TestLargeFileIsReadAtOnce(t *testing.T) {
	for name, do := range map[string]func(w *world){
		"a program wrote to it, size and time as before": func(w *world) {
			w.hurt("X")
		},
		"lost, and a bad copy put back": func(w *world) {
			w.hurt("X")
			if err := exec.Command("/bin/cp", "-p", w.p(video), w.p("copy")).Run(); err != nil {
				w.Fatal(err)
			}
			_ = os.Remove(w.p(video))
			w.keep(1, "check")
			if err := os.Rename(w.p("copy"), w.p(video)); err != nil {
				w.Fatal(err)
			}
		},
		"cut short": func(w *world) {
			_ = os.Chmod(w.p(video), 0o600)
			_ = os.Truncate(w.p(video), 64<<20-1)
		},
		"a reader ran into it": func(w *world) {
			w.rot("X")
			if out, _ := w.keep(1, "latest", "bank", "v.mp4"); out != "" {
				w.Fatal("damaged bytes were handed on")
			}
		},
		"it was handed over again": func(w *world) {
			w.rot("X")
			out, _ := w.keep(0, "put", "bank", w.p("in/v.mp4"))
			w.has(out, "1 new files")
		},
		"half a line at the end of the memory": func(w *world) {
			w.rot("X")
			f, err := os.OpenFile(w.p("cfg/state/read-bank"), os.O_APPEND|os.O_WRONLY, 0)
			if err != nil {
				w.Fatal(err)
			}
			_, _ = f.WriteString("\n2026-12-27 670")
			f.Close()
			w.keep(1, "latest", "bank", "v.mp4")
		},
		"every byte asked for": func(w *world) {
			w.rot("X")
			w.keep(1, "check", "--full")
		},
		"the memory is gone": func(w *world) {
			w.rot("X")
			_ = os.RemoveAll(w.p("cfg/state"))
		},
		"the memory speaks of another folder": func(w *world) {
			w.rot("X")
			b, _ := os.ReadFile(w.p("cfg/state/read-bank"))
			_ = os.WriteFile(w.p("cfg/state/read-bank"), bytes.Replace(b, []byte("/root/"), []byte("/toor/"), 1), 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := film(t)
			w.day(0)
			w.keep(0, "check")
			w.day(1)
			out, _ := w.keep(0, "check")
			w.has(out, passed)
			do(w)
			for range 2 {
				out, _ = w.keep(1, "check")
				w.has(out, "arrival 1: files changed: 1")
			}
		})
	}
	t.Run("not readable", func(t *testing.T) {
		w := film(t)
		w.keep(0, "check")
		_ = os.Chmod(w.p(video), 0)
		out, _ := w.keep(1, "check")
		w.has(out, "arrival 1: some of its files cannot be read")
	})
	t.Run("nowhere to remember", func(t *testing.T) {
		w := film(t)
		w.write("cfg/state", "a file, not a folder")
		out, _ := w.keep(1, "check")
		w.has(out, "which large files were read cannot be written down")
	})
	t.Run("no longer able to remember", func(t *testing.T) {
		w := film(t)
		w.keep(0, "check")
		w.rot("X")
		_ = os.Chmod(w.p("cfg/state/read-bank"), 0o400)
		_, e := w.keep(1, "latest", "bank", "v.mp4")
		w.has(e, "run keep check bank --full")
		out, _ := w.keep(1, "check") // it does not know of the damage, so it must not say ok
		w.has(out, "which large files were read cannot be written down")
	})
	t.Run("a copy with other times is read once", func(t *testing.T) {
		w := film(t)
		later := time.Now().Add(time.Hour)
		_ = os.Chtimes(w.p(video), later, later)
		w.keep(0, "check")
		out, _ := w.keep(0, "check")
		w.has(out, passed)
	})
}

// slow lets a film be changed while it is being handed on.
type slow struct {
	got  int
	then func()
}

func (s *slow) Write(b []byte) (int, error) {
	if s.then != nil {
		s.then()
		s.then = nil
	}
	s.got += len(b)
	return len(b), nil
}

func TestChangedWhileItWasRead(t *testing.T) { // INV-9
	w := film(t)
	out := &slow{then: func() {
		_ = os.Chmod(w.p(video), 0o600)
		_ = os.Truncate(w.p(video), 32<<20)
	}}
	var e bytes.Buffer
	if code := Execute([]string{"latest", "bank", "v.mp4"}, out, &e); code != 1 {
		t.Fatalf("exit %d after handing on %d bytes", code, out.got)
	}
	w.has(e.String(), "changed while it was read")
}

func TestDiskNotAttached(t *testing.T) { // INV-14
	w := newWorld(t)
	w.set("none")
	if err := os.Symlink("/Volumes/no such disk of keep/film", w.p("link")); err != nil {
		t.Fatal(err)
	}
	w.write("cfg/sources.yaml", "bank: "+w.p("root/bank")+"\nfilm: /Volumes/no such disk of keep/film\nlink: "+w.p("link")+"\n")
	out, _ := w.keep(4, "check") // not looked at is not "looked, and there is a problem"
	w.has(out, "film: the disk it is on is not attached, so it was not looked at")
	w.has(out, "link: the disk it is on is not attached")
	w.has(out, "bank: ok")
	_, e := w.keep(4, "put", "film", w.write("in/v.mp4", "1"))
	w.has(e, "not attached")
}
