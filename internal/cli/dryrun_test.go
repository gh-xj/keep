package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// everything is every file and folder of the world's sources, with what is in it and when it was written.
func (w *world) everything() string {
	w.Helper()
	var s strings.Builder
	err := filepath.WalkDir(w.p("root"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.Name() == ".lock" || d.IsDir() {
			return err
		}
		i, _ := d.Info()
		b, err := os.ReadFile(p)
		s.WriteString(p + " " + i.ModTime().Format(time.RFC3339Nano) + " " + string(b) + "\n")
		return err
	})
	if err != nil {
		w.Fatal(err)
	}
	return s.String()
}

func TestDryRun(t *testing.T) { // INV-2: it says what put would say, and leaves everything as it was
	w := newWorld(t)
	w.strict()
	w.papers()
	a, big := w.write("in/a.txt", "one"), w.write("in/big.txt", strings.Repeat("long ", 50))
	w.keep(0, "put", "work", a, big)
	before := w.everything()
	none, out := w.keep(0, "put", "work", "--dry-run", "--refs", a, w.write("in/b.txt", "two"))
	w.has(out, "nothing was stored")
	w.has(out, "1 new files, 1 already kept")
	w.has(out, "it would be called b.txt")
	w.has(out, "not stored yet; it would be cited as keep:work/b.txt sha256:")
	if none != "" || strings.Contains(out, "arrival 2") {
		t.Fatalf("something to cite that is not there: %s", none)
	}
	w.write("in/big.txt", "short")
	_, e := w.keep(3, "put", "work", "--dry-run", big) // as put would exit
	w.has(e, "would be marked")
	if strings.Contains(e, "is stored") {
		t.Fatal(e)
	}
	w.keep(1, "put", "work", "--dry-run", w.write("in/s.env", "API_KEY="+strings.Repeat("z9", 8)))
	out, _ = w.keep(0, "put", "work", "--dry-run", "--json", a)
	w.has(out, `"arrival":null`)
	w.has(out, `"dry_run":true`)
	out, _ = w.keep(0, "put", "work", "--dry-run", "--pointer", "too large", w.p("in/b.txt"))
	w.has(out, "nothing was stored")
	if after := w.everything(); after != before {
		t.Fatalf("before:\n%s\nafter:\n%s", before, after)
	}
	kept, state := w.p("root/work/arrivals/000001/files/a.txt"), w.p("cfg/state")
	w.keep(0, "ls")
	_ = os.Chmod(kept, 0o600)
	w.write("root/work/arrivals/000001/files/a.txt", "rot")
	w.write("root/work/.incoming/000009/left", "over")
	was, remembered := w.everything(), tree(t, state)
	w.keep(0, "put", "work", "--dry-run", a) // the good bytes of what was damaged
	if w.everything() != was || len(tree(t, state)) != len(remembered) {
		t.Fatal("a try left something behind, or took something away")
	}
	w.chat()
	out, _ = w.keep(0, "put", "chat", "--dry-run", w.write("in/x.jsonl", msg(1, "2026-12-26T19:00:00Z", "hi")))
	w.has(out, "1 new rows")
	w.keep(4, "latest", "chat", "x")
	out, _ = w.keep(0, "put", "work", "--json", a)
	w.has(out, `"arrival":2`)
	w.has(out, `"dry_run":false`)
}
