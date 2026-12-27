package cli

// What the first person who tried 0.1.0 without having built it ran into.

import (
	"strings"
	"testing"
)

func TestHintIsNotAnAnswer(t *testing.T) { // pasted as it is, it is refused
	w := newWorld(t)
	_, e := w.keep(4, "put", "shots", w.write("in/x.png", "1"))
	_, line, _ := strings.Cut(e, "keep declare ")
	line, _, _ = strings.Cut(line, "\n")
	w.keep(1, append([]string{"declare"}, strings.Fields(line)...)...)
}

func TestOneThingWorthKeeping(t *testing.T) {
	w := newWorld(t)
	w.keep(0, "declare", "inbox", "--kind", "files", "--what", "w", "--who", "p", "--every", "none")
	w.keep(0, "check") // nothing is expected, so nothing is missing
	w.keep(0, "put", "inbox", w.write("in/x.png", "1"))
	out, _ := w.keep(0, "put", "inbox", w.write("in/x.png", "2"))
	w.has(out, "1 new files (1 are new versions)") // the older one is no longer what latest gives
	w.keep(0, "check")
}

func TestOldFileAsANewMonth(t *testing.T) {
	w := newWorld(t)
	w.set("400d")
	f := w.write("in/oct.pdf", "october")
	w.keep(0, "put", "bank", f, "--covers", "2026-10")
	out, _ := w.keep(0, "put", "bank", f, "--covers", "2026-11")
	w.has(out, "nothing in it is new, so it does not show that 2026-11 is there")
}

func TestDeclareSaysAllThatIsMissing(t *testing.T) {
	w := newWorld(t)
	_, e := w.keep(1, "declare", "chat", "--kind", "rows", "--what", "w", "--who", "p", "--every", "1d")
	for _, f := range []string{"id (", "time (", "quiet ("} {
		w.has(e, f)
	}
}
