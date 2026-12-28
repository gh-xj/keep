package cli

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

// inCloud makes files that nobody may read stand for those that are only in the cloud. It gives back a way to end that.
func (w *world) inCloud(files ...string) (end func()) {
	w.Helper()
	was := store.OnlyInCloud
	store.OnlyInCloud = func(i fs.FileInfo) bool { return i.Mode().Perm() == 0 }
	w.Cleanup(func() { store.OnlyInCloud = was })
	for _, f := range files {
		if err := os.Chmod(f, 0); err != nil {
			w.Fatal(err)
		}
		if _, err := os.ReadFile(f); err == nil {
			w.Skip("root reads everything")
		}
	}
	return func() {
		store.OnlyInCloud = was
		for _, f := range files {
			os.Chmod(f, 0o400)
		}
	}
}

// What is lost or changed is told, also of an arrival whose record or list of files is only in the cloud.
func TestALossBesideARecordInTheCloud(t *testing.T) { // INV-37
	for _, plain := range []bool{false, true} {
		for _, cloud := range []string{"record.json", "SHA256SUMS", "both"} {
			for _, hurt := range []string{"files gone", "one gone", "changed", "list gone"} {
				if hurt == "list gone" && cloud != "record.json" || cloud == "both" && hurt != "files gone" {
					continue // then nothing here says what there was
				}
				t.Run(fmt.Sprint(plain, " ", cloud, " ", hurt), func(t *testing.T) {
					w := newWorld(t)
					w.computer("one")
					top := w.p("one/root/bank/arrivals")
					put := func(n string) {
						f := w.write("one/in/"+n+".txt", n+"\n")
						if plain {
							w.keep(0, "put", "bank", f, w.write("one/in/"+n+"2.txt", n+"2\n"), "--under", "W-1")
							return
						}
						w.keep(0, "put", f, w.write("one/in/"+n+"2.txt", n+"2\n"), "--under", "trips:W-1")
					}
					name := "bank"
					if plain {
						w.keep(0, "declare", "bank", "--what", "x", "--who", "me", "--kind", "files", "--every", "none")
					} else {
						w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
						name, top = "trips", w.p("one/trips/.keep/arrivals")
					}
					put("a")
					put("b")
					put("c")
					dirs, _ := filepath.Glob(top + "/*")
					if len(dirs) != 3 {
						t.Fatal(dirs)
					}
					at := dirs[1]
					hidden := []string{at + "/" + cloud}
					if cloud == "both" {
						hidden = []string{at + "/record.json", at + "/SHA256SUMS"}
					}
					end := w.inCloud(hidden...)
					out, _ := w.keep(0, "check", name)
					w.has(out, "1 arrivals are only in the cloud")
					w.keep(0, "check", name, "--full")
					f := at + "/files/W-1/b.txt"
					switch hurt {
					case "files gone":
						os.Rename(at+"/files", w.p("aside"))
					case "one gone":
						os.Rename(f, w.p("aside"))
					case "changed":
						os.Chmod(f, 0o600)
						os.WriteFile(f, []byte("x\n"), 0o600)
					case "list gone":
						os.Rename(at+"/SHA256SUMS", w.p("aside"))
					}
					for _, args := range [][]string{{"check", name}, {"check", name, "--full"}} {
						out, _ := w.keep(1, args...)
						w.has(out, "arrival ")
						if strings.Contains(out, "the rest is ok") {
							t.Error(out)
						}
					}
					end()
					w.keep(1, "check", name)
				})
			}
		}
	}
}

// A later arrival points at the bytes of one that is only in the cloud.
func TestWhatIsSharedWithARecordInTheCloud(t *testing.T) { // INV-37
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), w.write("one/in/c.txt", "c\n"), "--under", "trips:W-1")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), w.write("one/in/b.txt", "b\n"), "--under", "trips:W-2")
	at := w.p("one/trips/.keep/arrivals/" + w.arrivalOf("one", 1))
	w.inCloud(at+"/record.json", at+"/SHA256SUMS")
	w.keep(0, "check", "trips")
	os.Rename(at+"/files/W-1/a.txt", w.p("aside"))
	out, _ := w.keep(1, "check", "trips")
	w.has(out, "shares with an earlier arrival are missing")
}

// Not being able to read a record is nobody's fault for a month, as with a file.
func TestARecordInTheCloudForTooLong(t *testing.T) { // INV-37
	for _, plain := range []bool{false, true} {
		w := newWorld(t)
		w.computer("one")
		args, dir := []string{"declare", "trips", "--here", "--what", "x", "--who", "me"}, w.p("one/trips/.keep/arrivals")
		if plain {
			args, dir = []string{"declare", "trips", "--what", "x", "--who", "me", "--kind", "files", "--every", "none"}, w.p("one/root/trips/arrivals")
		}
		w.Setenv("KEEP_NOW", "2026-03-01T11:00:00Z")
		w.keep(0, args...)
		for _, n := range []string{"a", "b"} {
			w.keep(0, "put", "trips", w.write("one/in/"+n+".txt", n+"\n"), "--under", "W-1")
		}
		dirs, _ := filepath.Glob(dir + "/*")
		w.Setenv("KEEP_NOW", "2026-03-01T12:00:00Z")
		end := w.inCloud(dirs[0] + "/record.json")
		w.keep(0, "check", "trips")
		w.Setenv("KEEP_NOW", "2026-03-20T12:00:00Z")
		w.keep(0, "check", "trips")
		w.Setenv("KEEP_NOW", "2026-04-20T12:00:00Z")
		out, _ := w.keep(1, "check", "trips")
		w.says(out, "for more than 31 days: 1", "in the cloud")
		end()
		w.keep(0, "check", "trips")
		w.inCloud(dirs[0] + "/record.json") // it starts anew
		w.keep(0, "check", "trips")
	}
}

// Dropbox fetches what is only in the cloud one by one, a second each, unless more are asked for at once.
func TestRecordsAreReadAtOnce(t *testing.T) {
	w := newWorld(t)
	w.keep(0, "declare", "bank", "--what", "x", "--who", "me", "--kind", "files", "--every", "none")
	for i := range 20 {
		w.keep(0, "put", "bank", w.write(fmt.Sprintf("in/%d.txt", i), fmt.Sprint(i)), "--under", "W-1")
	}
	before, _ := w.keep(0, "check", "bank", "--json")
	var now, most atomic.Int64
	was := store.ReadRecord
	defer func() { store.ReadRecord = was }()
	store.ReadRecord = func(p string) ([]byte, error) {
		n := now.Add(1)
		for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
		}
		time.Sleep(10 * time.Millisecond)
		defer now.Add(-1)
		return was(p)
	}
	after, _ := w.keep(0, "check", "bank", "--json")
	if n := most.Load(); n < 4 || n > 8 {
		t.Error("read at once:", n)
	}
	w.want(after, before)
}

func TestAVoidCitationThatHoldsElsewhereSaysWhy(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	old := strings.TrimSpace(first(w.keep(0, "put", "work", f, "--under", "house/W-1", "--refs")))
	w.project("house", "was: [work/house]", "main", "a")
	w.keep(0, "put", f, "--under", "house:W-1")
	w.write("n.md", old+"\n")
	w.edit("work", "void:\n  - {arrival: 1, why: it was the wrong page}\n")
	_, e := w.keep(0, "check", "--refs-in", w.p("n.md"))
	w.says(e, "house", "void", "it was the wrong page")
	_, e = w.keep(0, "latest", old)
	w.says(e, "house", "void", "it was the wrong page")
}

// The name of a login can stand on a line before its value.
func TestTheNameOfALoginStandsOnALineBefore(t *testing.T) {
	w := newWorld(t)
	w.papers()
	for _, text := range []string{
		"password=\nexample-Fake-a1b2 500\n",
		"password:\n\n  example-Fake-a1b2 500\n",
		"\"password\":\r\n  \"example-Fake-a1b2 500\"\r\n",
		"password: >\n  example-Fake-a1b2 500\n",
		"password=\\\nexample-Fake-a1b2 500\n",
	} {
		_, e := w.keep(0, "add", "--source", "work", ".", "--name", "x", "--must-say", "500", "--", "cat", w.write("in/out.txt", text))
		if strings.Contains(e, "a1b2") || !strings.Contains(e, "not shown") {
			t.Errorf("%q: %s", text, e)
		}
	}
	for _, text := range []string{"total\n500 paid\n", "password: example-Fake-a1b2\nname\nsum\n500 paid\n"} {
		_, e := w.keep(0, "add", "--source", "work", ".", "--name", "x", "--must-say", "500", "--", "cat", w.write("in/out.txt", text))
		w.has(e, "500 paid")
	}
}

func TestNoProjectIsCalledFailed(t *testing.T) { // INV-35
	w := newWorld(t)
	w.project("trips", "", "main", "a")
	f := w.write("in/a.txt", "a\n")
	for _, args := range [][]string{
		{"put", f, "--under", "failed:W-1"}, {"add", "failed:W-1", f}, {"add", "Failed: W-1", f},
		{"put", f, "--under", "failed/failed:W-1"}, {"put", "trips", f, "--under", "failed:W-1"},
	} {
		_, e := w.keep(2, args...)
		w.says(e, "failed", "othing was stored")
	}
	w.keep(2, "declare", "failed", "--what", "x", "--who", "me", "--kind", "files", "--every", "none")
	w.write("other/x", "")
	w.Chdir(w.p("other"))
	w.keep(2, "declare", "failed", "--here", "--what", "x", "--who", "me")
	there(t, false, w.p("other/.keep"))
	w.Chdir(w.p("trips/a"))
	w.keep(0, "put", f, "--under", "failed/trips:W-1")
}

// The same on the other computer: for a day it may still be on its way, then it is lost.
func TestALossBesideARecordOfAnotherComputer(t *testing.T) { // INV-37
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	for _, n := range []string{"a", "b", "c"} {
		w.keep(0, "put", w.write("one/in/"+n+".txt", n+"\n"), "--under", "trips:W-1")
	}
	second := w.arrivalOf("one", 2)
	w.sync("one", "two", func(p string) bool { return !strings.Contains(p, second+"/files") })
	w.computer("two")
	w.keep(0, "declare", "--here")
	w.inCloud(w.p("two/trips/.keep/arrivals/" + second + "/record.json"))
	out, _ := w.keep(0, "check")
	w.has(out, "not here whole yet")
	for _, days := range []int{3, 400} {
		w.age("two", time.Duration(days)*24*time.Hour)
		out, _ = w.keep(1, "check", "--full")
		w.has(out, "arrival "+second+": files missing: 1")
	}
}
