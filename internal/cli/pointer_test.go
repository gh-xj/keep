package cli

import (
	"os"
	"strings"
	"testing"
)

func TestPointer(t *testing.T) { // INV-29
	w := newWorld(t)
	w.papers()
	big := w.write("out/raw/a.img", "large a")
	w.write("out/raw/b.img", "large b")
	out, said := w.keep(0, "put", "work", "--under", "x", "--refs", "--pointer", "too large", "--until", "2027-01-31", w.p("out/raw"))
	refs := strings.Split(strings.TrimSpace(out), "\n")
	w.has(said, "the bytes are not kept: 2 files")
	w.has(refs[0], "keep:work/x/raw/a.img sha256:")
	if n, _ := os.ReadDir(w.p("root/work/arrivals/000001/files")); len(n) != 0 {
		t.Fatal("bytes were kept")
	}
	report := w.write("r.md", strings.Join(refs, "\n"))
	got, e := w.keep(0, "latest", refs[0])
	w.want(got, "large a")
	w.has(e, "only a pointer")
	got, _ = w.keep(0, "latest", "work", "x/raw/a.img")
	w.want(got, "large a")
	out, _ = w.keep(0, "check", "--refs-in", report)
	w.has(out, "not kept, only pointed at: 2")
	out, _ = w.keep(0, "check", "work")
	w.has(out, "not kept, only pointed at: 2 files")
	out, _ = w.keep(0, "latest", "work", "--json")
	w.has(out, `"only_pointer_to":"`)
	_, e = w.keep(1, "latest", "work", "--to", w.p("to"))
	w.has(e, "left out: 2")

	w.keep(0, "ls") // what ls remembers must not hide what happens elsewhere
	w.write("out/raw/a.img", "LARGE A")
	os.Remove(w.p("out/raw/b.img"))
	for _, now := range []string{"2026-12-28T20:00:00Z", "2027-01-31T20:00:00Z"} { // the last day still counts
		w.clock(now)
		out, _ = w.keep(1, "check", "work")
		w.has(out, "work: arrival 1: files that were not kept, only pointed at, are no longer there: 1\n")
		w.has(out, "have other bytes now: 1\n")
		if strings.Contains(out, ".img") {
			t.Fatal("a name was printed: ", out)
		}
	}
	out, _ = w.keep(0, "ls", "--json")
	w.has(out, "pointer-gone")
	got, _ = w.keep(1, "latest", refs[0])
	w.want(got, "") // never the new bytes
	w.clock("2027-02-02T20:00:00Z")
	w.keep(0, "check", "work")
	out, _ = w.keep(1, "check", "--refs-in", report)
	w.has(out, "until 2027-01-31 only")

	// the originals come in, one of them under another name
	w.write("in/other.img", "large b")
	w.keep(0, "put", "work", w.p("in/other.img"), w.write("in/a.img", "large a"))
	os.Remove(big)
	out, _ = w.keep(0, "check", "--refs-in", report)
	if strings.Contains(out, "pointer") {
		t.Fatal(out)
	}
	got, e = w.keep(0, "latest", "work", "x/raw/b.img")
	w.want(got, "large b")
	if strings.Contains(e, "pointed") {
		t.Fatal(e)
	}
	w.keep(0, "latest", "work", "--to", w.p("to2"))
}

func TestPointerSettled(t *testing.T) { // INV-29
	w := newWorld(t)
	w.papers()
	f := w.write("out/a.img", "a")
	w.keep(2, "put", "work", "--pointer", "", f)
	w.keep(2, "put", "work", "--until", "2027-01-31", f)
	w.keep(2, "put", "work", "--pointer", "x", "--until", "2026-01-31", f)
	w.keep(2, "put", "work", "--pointer", "x")
	w.keep(2, "put", "work", "--pointer", "x", "--name", "y", "-")
	w.keep(2, "put", "work", "--pointer", "x", "--list", w.write("list", f+"\thttps://example.org\n"))
	out, _ := w.keep(0, "put", "work", "--pointer", "x", "--refs", f)
	ref := strings.Split(out, "\n")[0]
	out, _ = w.keep(0, "latest", ref, "--json")
	w.has(out, "only_pointer_to")
	i, _ := os.Stat(f) // other bytes, same size and time: only reading tells
	w.write("out/a.img", "b")
	if err := os.Chtimes(f, i.ModTime(), i.ModTime()); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "check", "work")
	w.keep(1, "check", "work", "--full")
	w.keep(1, "latest", ref)
	os.Remove(f)
	w.keep(1, "check", "work")
	w.edit("work", "explained:\n  - {arrival: 1, why: nobody needs it}\n")
	w.keep(0, "check", "work")
	w.edit("work", "void:\n  - {arrival: 1, why: a trial}\n")
	w.keep(4, "latest", ref)
}
