package cli

import (
	"fmt"
	"strings"
	"testing"
)

func TestMustSayOverAJoint(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	for i, x := range []struct {
		say, printed string
		want         int
	}{
		{"rows: 0", "failed_rows: 0", 3}, {"known: 21", "un_known: 21", 3}, {"rows=0", "failed-rows=0", 3}, {"total 21", "sub.total 21", 3}, {"KNOWN", "KNOWN_ID", 3}, {"KNOWN", "KNOWN-2", 3}, {"total", "total.sub", 3},
		{"rows: 0", "failed_rows: 0, rows: 0", 0}, {"done", "all done.", 0}, {"done", "done. Next", 0}, {"rows", "--rows", 0}, {"rows", "- rows -", 0}, {"_id", "row_id", 0}, {"PASS", `{"t":"a\n-PASS"}`, 0},
		{"2026", "on 2026-12-26", 0}, {"12-26", "2026-12-26", 0}, {"5 rows", "3-5 rows", 0}, {"a-1.html", "x/a-1.html:3", 0}, {"rows: 69", "rows: 69.", 0}, {"5", "v5_000", 3},
	} {
		w.keep(x.want, "add", "--source", "work", ".", "--name", fmt.Sprintf("m%d.txt", i), "--must-say", x.say, "--", "printf", "%s\n", x.printed)
	}
}

func TestTheLineThatSaysIt(t *testing.T) { // INV-30: accepted is in "not accepted", and only a reader can tell
	w := newWorld(t)
	w.papers()
	long := strings.Repeat("x ", 40000)
	f := w.write("in/said", "first\n"+long+"not accepted by them "+long+"\n\x1b[31mrows: 3\x1b[0m\r\nlast\n")
	_, e := w.keep(0, "add", "--source", "work", ".", "--name", "a", "--must-say", "accepted", "--must-say", "rows: 3", "--", "cat", f)
	w.has(e, "not accepted by them")
	w.has(e, `"rows: 3" is in the line: `)
	if len(e) > 1200 || strings.Contains(e, "\x1b") || strings.Contains(e, "last") {
		t.Error(len(e), e)
	}
	_, e = w.keep(0, "add", "--source", "work", ".", "--name", "b", "--must-say", "found", "--", "printf", "found pass"+"word=%s\n", madeUp[:9]+"\\n")
	if strings.Contains(e, madeUp[:9]) {
		t.Error("a login was printed")
	}
	_, e = w.keep(3, "add", "--source", "work", ".", "--name", "c", "--must-say", "found", "--must-say", "gone", "--", "echo", "nothing found")
	w.has(e, "nothing found")
}

func TestAFailedOutputUnderAnotherName(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	f := w.write("in/half.txt", "half a page\n")
	w.keep(3, "add", "--source", "work", ".", "--name", "a.txt", "--", "sh", "-c", `cat "$0"; exit 4`, f)
	ref, e := w.keep(0, "put", "work", "--name", "b.txt", f, "--refs")
	says := func(want bool, ref string) {
		t.Helper()
		_, e := w.keep(0, "check", "--refs-in", w.write("r.md", ref))
		_, e2 := w.keep(0, "latest", strings.TrimSpace(ref))
		if strings.Contains(e, "exit 4") != want || strings.Contains(e2, "exit 4") != want {
			t.Error(want, e, e2)
		}
	}
	w.has(e, "exit 4") // at once
	says(true, ref)
	out, _ := w.keep(0, "latest", "work", "b.txt", "--json")
	w.has(out, `"same_bytes_failed":"exit 4"`)
	_, e = w.keep(0, "latest", "work", "b.txt")
	w.has(e, "exit 4")
	ref3, _ := w.keep(0, "put", "work", "--name", "c.txt", f, "--refs")
	says(true, ref3)
	w.keep(0, "add", "--source", "work", ".", "--name", "good.txt", "--", "cat", f) // the same from one that went well
	says(false, ref)
	says(false, ref3)

	g := w.write("in/there.txt", "it was there before\n")
	ref, _ = w.keep(0, "put", "work", g, "--refs")
	w.keep(3, "add", "--source", "work", ".", "--name", "d.txt", "--", "sh", "-c", `cat "$0"; exit 4`, g)
	says(false, ref)
	h := w.write("in/meant.txt", "it is an answer all the same\n")
	w.keep(3, "add", "--source", "work", ".", "--name", "e.txt", "--", "sh", "-c", `cat "$0"; exit 4`, h)
	ref, _ = w.keep(0, "put", "work", "--name", "f.txt", h, "--refs")
	says(true, ref)
	w.edit("work", "explained:\n  - {arrival: 7, why: that one gives 4 when there is something}\n")
	says(false, ref)
}
