package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// clean does what git clean -x does to a project, or a fresh clone: only what git has is there.
func (w *world) clean(keepFolder string, but func(rel string) bool) {
	w.Helper()
	err := filepath.WalkDir(keepFolder+"/arrivals", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() == "SHA256SUMS" || but != nil && but(p) {
			return err
		}
		return os.Remove(p)
	})
	if err != nil {
		w.Fatal(err)
	}
}

func TestOriginalsThatAreGoneAreNotOnTheirWay(t *testing.T) { // INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	k := w.p("one/trips/.keep")
	for _, n := range []string{"a", "b"} {
		w.keep(0, "put", w.write("one/in/"+n+".txt", n+"\n"), "--under", "trips:W-1")
	}
	own := w.arrivalOf("one", 1)[:4]
	w.sync("one", "two", nil)
	// this computer's own: lost at once
	w.clean(k, func(p string) bool { return strings.Contains(p, own+"000002") })
	out, _ := w.keep(1, "check")
	w.has(out, own+"000001")
	// nothing at all is here, and nobody knows whose the numbers are
	w.clean(k, nil)
	w.keep(1, "check")
	for _, last := range []bool{true, false} {
		if !last {
			l, _ := filepath.Glob(k + "/.last-*")
			for _, f := range l {
				os.Remove(f)
			}
		}
		os.Remove(w.p("one/cfg/computer"))
		for _, args := range [][]string{{"check"}, {"check", "trips"}, {"check", "--full"}} {
			out, e := w.keep(4, args...)
			w.has(out+e, "none of its originals is here")
		}
		out, _ := w.keep(0, "ls", "--json")
		if strings.Contains(out, `"problems":0`) {
			t.Error(out)
		}
	}
	// what another computer has stored may still be on its way
	w.computer("two")
	w.keep(0, "put", w.write("two/in/c.txt", "c\n"), "--under", "trips:W-1")
	w.clean(w.p("two/trips/.keep"), func(p string) bool { return !strings.Contains(p, own+"000002") })
	out, _ = w.keep(0, "check")
	w.has(out, "not here whole yet: 1 arrivals")
	w.age("two", 25*time.Hour) // but not for ever
	w.keep(1, "check")
}

func TestWhatMovedInIsNotOnItsWay(t *testing.T) { // INV-34
	w := newWorld(t)
	w.papers()
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
	of := w.arrivalOf("one", 1)
	arrivals := w.p("one/trips/.keep/arrivals/")
	for _, d := range []string{"", "/files", "/files/W-1"} { // as the script does it that moves them in
		if err := os.Mkdir(arrivals+"/1000000001"+d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"record.json", "SHA256SUMS", "files/W-1/a.txt"} {
		b, err := os.ReadFile(arrivals + "/" + of + "/" + f)
		if err != nil {
			t.Fatal(err)
		}
		if f == "record.json" {
			b = []byte(strings.ReplaceAll(string(b), of, "1000000001"))
		}
		if err := os.WriteFile(arrivals+"/1000000001/"+f, b, 0o400); err != nil {
			t.Fatal(err)
		}
	}
	w.keep(0, "check")
	w.clean(w.p("one/trips/.keep"), func(p string) bool { return !strings.Contains(p, "1000000001") })
	out, _ := w.keep(1, "check")
	w.has(out, "1000000001")
}
