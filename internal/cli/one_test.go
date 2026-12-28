package cli

import (
	"os"
	"strings"
	"testing"
)

func TestTwoFilesOfOneNameWithTheSameBytesAreOne(t *testing.T) {
	w := newWorld(t)
	w.papers()
	a, b := w.write("a/page.txt", "the page\n"), w.write("b/page.txt", "the page\n")
	out, e := w.keep(0, "put", "work", "--refs", a, b, a)
	w.has(e, "kept once: page.txt")
	if strings.Count(out, "keep:work/page.txt sha256:") != 1 || strings.Count(e, "kept once") != 1 {
		t.Error(out, e)
	}
	w.want(first(w.keep(0, "latest", "work", "page.txt")), "the page\n")
	// a folder handed twice, and standard input beside the file
	w.write("c/trip/one.txt", "one\n")
	w.write("d/trip/one.txt", "one\n")
	_, e = w.keep(0, "put", "work", w.p("c/trip"), w.p("d/trip"))
	w.has(e, "kept once: trip/one.txt")
	in, err := os.Open(a)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = in
	defer func() { os.Stdin = old }()
	_, e = w.keep(0, "put", "work", "--under", "s", "--name", "page.txt", a, "-")
	w.has(e, "kept once: s/page.txt")
	w.keep(0, "check")
	// other bytes are refused as before, and so is a second address, which would be lost
	_, e = w.keep(1, "put", "work", a, w.write("e/page.txt", "another page\n"))
	w.has(e, "two files would be called page.txt")
	list := w.write("list", a+"\thttps://example.org/one\n"+b+"\thttps://example.org/two\n")
	_, e = w.keep(1, "put", "work", "--list", list)
	w.has(e, "page.txt")
}

func TestCheckSaysThatItDidNotCompareQuotations(t *testing.T) {
	w := newWorld(t)
	w.papers()
	out, _ := w.keep(0, "put", "work", "--refs", w.write("in/a.txt", "the words\n"))
	ref := strings.TrimSpace(out)
	const say = "; 3 lines quote what the original says; keep did not compare that\n"
	r := w.write("r.md", ref+` says "the words"`+"\n- `"+ref+"` says: the words\n"+ref+" says “the words”\n"+ref+"\nwhat "+ref+" is, essays: none\n")
	got, _ := w.keep(0, "check", "--refs-in", r)
	w.has(got, "all bytes are there and unchanged"+say)
	got, _ = w.keep(0, "check", "--refs-in", r, "--json")
	w.has(got, `,"quotes":3}`+"\n")
	got, _ = w.keep(0, "check", "--refs-in", w.write("r2.md", ref+" says so himself\n"))
	if strings.Contains(got, "quote") {
		t.Error(got)
	}
}
