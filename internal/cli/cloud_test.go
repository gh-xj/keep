package cli

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

// A record that is only in the cloud, in a program that may not fetch it, is there and cannot be read. It is not lost, however long.
func TestARecordThatIsOnlyInTheCloud(t *testing.T) { // INV-37
	for _, name := range []string{"record.json", "SHA256SUMS"} {
		for _, own := range []bool{false, true} {
			w := newWorld(t)
			w.computer("one")
			w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
			ref, _ := w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1", "--refs")
			w.keep(0, "put", w.write("one/in/b.txt", "b\n"), "--under", "trips:W-1")
			at := "one"
			first := w.arrivalOf("one", 1)
			if !own {
				w.sync("one", "two", nil)
				at = "two"
				w.computer("two")
				w.keep(0, "declare", "--here")
			}
			p := w.p(at + "/trips/.keep/arrivals/" + first + "/" + name)
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
			if _, err := os.ReadFile(p); err == nil {
				t.Skip("root reads everything")
			}
			w.age(at, 72*time.Hour)
			w.keep(1, "check") // not in the cloud: that is damage
			was := store.OnlyInCloud
			store.OnlyInCloud = func(i fs.FileInfo) bool { return i.Mode().Perm() == 0 }
			t.Cleanup(func() { store.OnlyInCloud = was })
			for _, args := range [][]string{{"check"}, {"check", "--full"}} {
				out, _ := w.keep(0, args...)
				w.has(out, "1 arrivals are only in the cloud, and this program cannot read them")
				if strings.Contains(out, "another computer") {
					t.Error(out)
				}
			}
			w.write("n.md", ref)
			out, _ := w.keep(4, "check", "--refs-in", w.p("n.md"))
			w.has(out, "in the cloud")
			if own { // what is current is not known
				_, e := w.keep(1, "latest", "trips", "W-1/a.txt")
				w.has(e, "in the cloud")
			} else {
				_, e := w.keep(0, "latest", "trips")
				w.has(e, "in the cloud")
			}
			store.OnlyInCloud = was
			os.Chmod(p, 0o400)
			w.keep(0, "check")
		}
	}
}
