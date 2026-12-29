package cli

import (
	"os"
	"testing"
)

func TestAFlagGivenTwice(t *testing.T) { // NO-6: the first value was dropped, and nothing said so
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	for _, args := range [][]string{
		{"put", "work", "--covers", "2026-01", "--covers", "2026-02", f},
		{"put", "work", "--covers=2026-01", "--covers=2026-01", f},
		{"put", "work", "--under", "W-1", "--under", "W-2", f},
		{"put", "work", "--by", "a", "--by", "b", f},
		{"add", ".", "--source", "work", "--from", "https://a.example/", "--from", "https://b.example/", f},
		{"latest", "work", "--to", w.p("x"), "--to", w.p("y")},
	} {
		_, e := w.keep(2, args...)
		w.has(e, "was given twice and holds one value")
	}
	if n, _ := os.ReadDir(w.p("root/work/arrivals")); len(n) != 0 {
		t.Fatal("something was stored", n)
	}
	w.keep(0, "put", "work", "--failed", "a", "--failed", "b", "--note", "k=1", "--note", "l=2", f) // these can be repeated
	t.Setenv("KEEP_BY", "me")
	w.keep(0, "put", "work", "--by", "you", w.write("in/b.txt", "b\n")) // the environment is not a second time
}
