package cli

// What somebody who only had the program and the documents found on 2026-12-26 by trying to make
// keep lose or misreport data without a word. One test per finding, or per shared cause.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (w *world) remove(rel string) {
	w.Helper()
	_ = filepath.Walk(w.p(rel), func(p string, _ os.FileInfo, _ error) error { return os.Chmod(p, 0o700) })
	if err := os.RemoveAll(w.p(rel)); err != nil {
		w.Fatal(err)
	}
}

func (w *world) rewrite(rel, from, to string) {
	w.Helper()
	p := w.p(rel)
	b, err := os.ReadFile(p)
	if err != nil || !bytes.Contains(b, []byte(from)) {
		w.Fatalf("%s has no %q (%v)", rel, from, err)
	}
	_ = os.Chmod(p, 0o600)
	if err := os.WriteFile(p, bytes.Replace(b, []byte(from), []byte(to), 1), 0o600); err != nil {
		w.Fatal(err)
	}
}

const at = "2026-12-26T01:00:00Z"

func TestLastArrivalLost(t *testing.T) { // 1
	w := newWorld(t)
	w.chat()
	for i, s := range []string{"a", "b", "c"} {
		w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(i, at, s)))
	}
	w.remove("root/chat/arrivals/000003")
	out, _ := w.keep(1, "check")
	w.has(out, "arrival 3 is missing")
	out, _ = w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(9, at, "d")))
	w.has(out, "arrival 4") // the number is not used again
	out, _ = w.keep(1, "check")
	if strings.TrimSpace(out) != "chat: arrival 3 is missing" {
		t.Fatalf("got:\n%s", out)
	}
	w.edit("chat", "void:\n  - {arrival: 3, why: lost}\n")
	w.keep(0, "check")
}

func TestSeenAgainIsRemembered(t *testing.T) { // 2 and 3
	w := newWorld(t)
	w.chat()
	a, b := w.write("a/c.jsonl", msg(1, at, "A")), w.write("b/c.jsonl", msg(1, at, "B"))
	w.keep(0, "put", "chat", a, "--taken", "2026-12-26T10:00Z")
	w.keep(0, "put", "chat", a) // now: still A
	w.keep(0, "put", "chat", b, "--taken", "2026-12-26T11:00Z")
	out, _ := w.keep(0, "latest", "chat", "c")
	w.has(out, `"text":"A"`)
	w.edit("chat", "void:\n  - {arrival: 1, why: test}\n") // arrival 2 was handed the same row and is not void
	out, _ = w.keep(0, "latest", "chat", "c")
	w.has(out, `"text":"A"`)
}

func TestNamesThatAreOneNameOnThisDisk(t *testing.T) { // 4
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("a/ann.jsonl", msg(1, at, "lower")))
	w.keep(0, "put", "chat", w.write("b/Ann.jsonl", msg(2, at, "upper")))
	if _, err := os.Stat(w.p("a/ANN.jsonl")); err != nil {
		t.Skip("this disk tells upper and lower case apart")
	}
	_, e := w.keep(1, "latest", "chat", "--to", w.p("out"))
	w.has(e, "is not complete")
	out, _ := w.keep(0, "latest", "chat", "Ann")
	w.has(out, "upper")
}

func TestNewestRecordEdited(t *testing.T) { // 5
	w := newWorld(t)
	w.set("31d")
	w.write("in/st/a", "a")
	w.write("in/st/b", "b")
	w.keep(0, "put", "bank", "--covers", "none", w.p("in/st"))
	w.rewrite("root/bank/arrivals/000001/record.json", "st/b", "st/x")
	out, _ := w.keep(1, "check")
	w.has(out, "arrival 1: its record was changed")
	w.keep(1, "latest", "bank", "st/a")
	w.keep(0, "put", "bank", "--nothing") // the next arrival does not make the edit true
	out, _ = w.keep(1, "check")
	w.has(out, "arrival 1: its record was changed")
}

func TestPartNotRead(t *testing.T) { // 6 and 7
	w := newWorld(t)
	w.set("31d")
	w.clock("2026-02-01T20:00:00Z")
	w.write("in/e/chk", "1")
	sav := w.write("in/e/sav", "2")
	w.keep(0, "put", "bank", w.p("in/e"), "--covers", "2026-01")
	_ = os.Remove(sav)
	_ = os.Remove(w.p("in/e/chk"))
	w.write("in/e/chk-2", "3")
	w.clock("2026-03-01T20:00:00Z")
	w.keep(0, "put", "bank", w.p("in/e"), "--covers", "2026-02", "--failed", "sav")
	out, _ := w.keep(0, "latest", "bank", "e/sav")
	if out != "2" {
		t.Fatalf("the last good copy is gone: %q", out)
	}
	w.clock("2026-04-10T20:00:00Z")
	w.keep(0, "put", "bank", "--nothing")
	out, _ = w.keep(1, "check")
	w.has(out, "no data from 2026-02-01") // February was not read whole
	w.write("in/e/chk-3", "4")
	out, _ = w.keep(0, "put", "bank", w.p("in/e"), "--covers", "2026-02", "--partial")
	w.has(out, "fills no period")
	out, _ = w.keep(1, "check")
	w.has(out, "no data from 2026-02-01")
}

func TestNeverAnyStatement(t *testing.T) { // next to 8 and 16
	w := newWorld(t)
	w.set("31d")
	for _, d := range []string{"2026-01-01", "2026-02-01", "2026-03-01", "2026-04-01"} {
		w.clock(d + "T20:00:00Z")
		w.keep(0, "put", "bank", "--nothing")
	}
	out, _ := w.keep(1, "check")
	w.has(out, "no data from 2026-01-01")
	_, e := w.keep(2, "put", "bank", w.write("in/x.pdf", "x"), "--covers", "2026-12")
	w.has(e, "had not started")
}

func TestLineForAnArrivalThatIsNotThere(t *testing.T) { // 9
	w := newWorld(t)
	w.chat()
	f := w.write("in/a.jsonl", msg(1, at, "x"))
	w.keep(0, "put", "chat", f)
	w.edit("chat", "void:\n  - {arrival: 2, why: typo for 1}\n")
	out, _ := w.keep(1, "check")
	w.has(out, "line for arrival 2, which does not exist")
	_, e := w.keep(1, "put", "chat", f)
	w.has(e, "Nothing was stored")
}

func TestSourceElsewhereDropsOffTheList(t *testing.T) { // 10
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", "--nothing")
	args := []string{"declare", "far", "--what", "x", "--who", "y", "--kind", "files", "--every", "31d", "--at", w.p("elsewhere")}
	w.keep(0, args...)
	w.keep(0, "put", "far", "--nothing")
	w.rewrite("cfg/sources.yaml", "far: "+w.p("elsewhere")+"\n", "")
	out, _ := w.keep(1, "check")
	w.has(out, "far: it is not in the list")
	out, _ = w.keep(0, args...) // back on the list, with the words of before: no failure
	w.has(out, "far: "+w.p("elsewhere")+" is on the list of this computer")
	w.keep(0, "check")
	w.rewrite("cfg/sources.yaml", "far: "+w.p("elsewhere")+"\n", "")
	args[3] = "z"
	_, e := w.keep(1, args...) // back too, and says which of the words were not used
	w.has(e, "this was not used: --what")
	w.keep(0, "check")
}

func TestIDCorrectedLater(t *testing.T) { // 12
	w := newWorld(t)
	w.keep(0, "declare", "chat", "--what", "m", "--who", "p", "--kind", "rows", "--every", "1d", "--quiet", "30h", "--id", "id", "--time", "ts")
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, at, "A")))
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, at, "B")))
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-26T09:00:00Z", "other"))) // the id was used again
	count := func(want int) {
		t.Helper()
		if out, _ := w.keep(0, "latest", "chat", "a"); strings.Count(out, "\n") != want {
			t.Fatalf("want %d rows:\n%s", want, out)
		}
	}
	count(1)
	w.rewrite("root/chat/source.yaml", "id: [id]", "id: [id, ts]")
	w.edit("chat", "changed:\n  - {what: id, from: id, to: \"id,ts\", on: 2026-12-26, why: ids are used again}\n")
	w.keep(0, "check")
	count(2) // corrected for old rows too
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, at, "B")))
	count(2)
}

func TestNewFieldDoesNotUndoOldRows(t *testing.T) { // 12
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-20T01:00:00Z", "A")+msg(2, "2026-12-26T01:00:00Z", "B")))
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-20T01:00:00Z", "A2")))
	w.rewrite("root/chat/source.yaml", "id: [id, ts]", "id: [uuid]")
	w.rewrite("root/chat/source.yaml", "time: ts", "time: when")
	w.edit("chat", "changed:\n  - {what: id, from: \"id,ts\", to: uuid, on: 2026-12-26, why: x}\n  - {what: time, from: ts, to: when, on: 2026-12-26, why: x}\n")
	out, _ := w.keep(0, "latest", "chat", "a")
	if strings.Count(out, "\n") != 2 {
		t.Fatalf("got:\n%s", out)
	}
	out, _ = w.keep(1, "check")
	w.has(out, "silent from 2026-12-19") // the hole is still there
}

func TestOneIDTwoSpellings(t *testing.T) { // 13
	w := newWorld(t)
	w.chat()
	for _, pair := range [][2]string{{`"\u00e9"`, `"é"`}, {`"a/b"`, `"a\/b"`}, {`7`, `7.0`}, {`70`, `7e1`}} {
		w.keep(0, "put", "chat", w.write("in/a.jsonl", `{"id":`+pair[0]+`,"ts":1798246800,"v":1}`+"\n"))
		out, _ := w.keep(0, "put", "chat", w.write("in/a.jsonl", `{"id":`+pair[1]+`,"ts":1798246800,"v":2}`+"\n"))
		w.has(out, "1 are new versions")
	}
	big := `{"id":9007199254740993,"ts":1798246800}` + "\n" + `{"id":9007199254740992,"ts":1798246800}` + "\n"
	out, _ := w.keep(0, "put", "chat", w.write("in/b.jsonl", big))
	w.has(out, "2 new rows, 0")
}

func TestEmptyTaken(t *testing.T) { // 14
	w := newWorld(t)
	w.chat()
	w.keep(2, "put", "chat", w.write("in/a.jsonl", msg(1, at, "x")), "--taken", "")
	w.keep(2, "put", "chat", w.p("in/a.jsonl"), "--failed", "")
}

func TestGoodCopyOfADamagedFile(t *testing.T) { // 15
	w := newWorld(t)
	w.set("31d")
	f := w.write("in/jan.pdf", "jan")
	w.keep(0, "put", "bank", "--covers", "none", f)
	w.rewrite("root/bank/arrivals/000001/files/jan.pdf", "jan", "bad")
	out, _ := w.keep(0, "put", "bank", "--covers", "none", f)
	w.has(out, "1 new files")
	if out, _ = w.keep(0, "latest", "bank", "jan.pdf"); out != "jan" {
		t.Fatalf("got %q", out)
	}
	out, _ = w.keep(1, "check")
	w.has(out, "arrival 1: files changed: 1")
}

func TestFolderCameBackNearlyEmpty(t *testing.T) { // 17
	w := newWorld(t)
	w.set("31d")
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		w.write("in/st/"+n, n)
	}
	w.keep(0, "put", "bank", "--covers", "none", w.p("in/st"))
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/alone.pdf", "x")) // one more file is not a smaller folder
	for _, n := range []string{"b", "c", "d", "e"} {
		_ = os.Remove(w.p("in/st/" + n))
	}
	_, e := w.keep(3, "put", "bank", "--covers", "none", w.p("in/st"))
	w.has(e, "less than half their files: 1")
	out, _ := w.keep(0, "latest", "bank")
	if strings.Count(out, "\n") != 6 {
		t.Fatalf("kept files went missing:\n%s", out)
	}
	w.keep(1, "check")
}

func TestVoidedPeriodCanBeGivenAgain(t *testing.T) { // 18
	w := newWorld(t)
	w.set("400d")
	w.keep(0, "put", "bank", w.write("in/jan.pdf", "jan"), "--covers", "2026-01")
	f := w.write("in/feb.pdf", "feb")
	w.keep(0, "put", "bank", f, "--covers", "2026-03")
	out, _ := w.keep(1, "check")
	w.has(out, "no data from 2026-02-01 to 2026-02-28")
	w.edit("bank", "void:\n  - {arrival: 2, why: wrong month}\n")
	w.keep(0, "put", "bank", f, "--covers", "2026-02")
	w.keep(0, "check")
}

func TestSmallOnes(t *testing.T) {
	w := newWorld(t)
	w.set("31d")
	w.keep(2, "put", "bank", "--covers", "none", w.write("in/.DS_Store", "x"))
	w.keep(0, "put", "bank", "--nothing")
	w.edit("bank", "from: 2062-01-01\n")
	out, _ := w.keep(1, "check")
	w.has(out, "from is later than the last look")
	w.edit("bank", "---\nvoid: []\n")
	out, _ = w.keep(4, "check")
	w.has(out, "after a --- line")
}

func TestLastGone(t *testing.T) { // INV-5: without .last a lost newest arrival would not show, and the next put repairs it
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, at, "x")))
	w.remove("root/chat/.last")
	out, _ := w.keep(1, "check")
	w.has(out, ".last is gone or behind")
	w.keep(0, "latest", "chat", "a")
	w.keep(0, "put", "chat", "--nothing")
	w.keep(0, "check")
}

// What somebody who connected a daily script to keep ran into, the same day.

func TestEmptyHandOver(t *testing.T) { // what a broken collector hands over is not a look
	w := newWorld(t)
	w.chat()
	w.set("31d")
	_, e := w.keep(2, "put", "chat", w.write("in/a.jsonl", "\n"))
	w.has(e, "--nothing")
	w.keep(2, "put", "bank", w.write("in/jan.pdf", ""), "--covers", "2026-01")
	if got, _ := filepath.Glob(w.p("root/*/arrivals/*")); len(got) != 0 {
		t.Fatalf("stored: %v", got)
	}
	w.write("in/st/lock", "") // an empty file next to a full one is ordinary
	w.write("in/st/data", "x")
	w.keep(0, "put", "bank", w.p("in/st"), "--covers", "2026-01")
}

func TestOnlyAFailedPart(t *testing.T) {
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", "--failed", "555-0103")
	out, e := w.keep(1, "check")
	w.has(out, "parts not read: 1")
	w.has(e, "arrivals/000001/record.json") // where to look; the name itself is not printed
	if strings.Contains(out+e, "555-0103") {
		t.Fatal("the name of a part was printed")
	}
}

func TestLoosenedHintCanBePasted(t *testing.T) {
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, at, "x")))
	w.rewrite("root/chat/source.yaml", "quiet: 30h", "quiet: none")
	w.rewrite("root/chat/source.yaml", "every: 1d", "every: none")
	_, e := w.keep(1, "check")
	add := "changed:\n"
	for _, l := range strings.Split(e, "\n") {
		if _, line, ok := strings.Cut(l, "source.yaml:"); ok {
			add += strings.Replace(line, "...", "it ended", 1) + "\n"
		}
	}
	w.edit("chat", add)
	w.keep(0, "check") // a source that has ended
}
