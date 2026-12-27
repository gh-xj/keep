package cli

// The second round, by somebody else, after the first eighteen were fixed.

import (
	"os"
	"strings"
	"testing"
)

func (w *world) latest(source, object, want string) {
	w.Helper()
	if out, _ := w.keep(0, "latest", source, object); out != want {
		w.Fatalf("latest gave %q, want %q", out, want)
	}
}

func TestTakenIsADay(t *testing.T) { // 1
	w := newWorld(t)
	w.set("31d")
	w.clock("2026-06-10T15:00:00Z")
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/f", "old"))
	w.clock("2026-06-11T01:00:00Z") // still 10 June in Los Angeles
	w.keep(0, "put", "bank", "--covers", "none", "--taken", "2026-06-10", w.write("in/f", "new"))
	w.latest("bank", "f", "new")
	w.keep(0, "put", "bank", "--covers", "none", "--taken", "2026-06-09", w.write("in/f", "older"))
	w.latest("bank", "f", "new")
}

func TestClockWasAhead(t *testing.T) { // 2
	w := newWorld(t)
	w.set("31d")
	for _, x := range [][2]string{{"2026-06-10", "v1"}, {"2028-06-10", "v2"}, {"2026-06-11", "v3"}} {
		w.clock(x[0] + "T20:00:00Z")
		w.keep(0, "put", "bank", "--covers", "none", w.write("in/f", x[1]))
	}
	w.latest("bank", "f", "v3")
	out, _ := w.keep(1, "check")
	w.has(out, "arrival 2 is marked: it was stored later than now")
	w.edit("bank", "explained:\n  - {arrival: 2, why: the clock was wrong}\n")
	w.keep(0, "check")
	w.clock("2027-12-01T20:00:00Z")
	out, _ = w.keep(1, "check")
	w.has(out, "nobody looked since 2026-06-11")
}

func TestFolderCameBackEmpty(t *testing.T) { // 3
	w := newWorld(t)
	w.set("31d")
	fill := func(dir string) {
		for _, n := range []string{"a", "b", "c", "d", "e", "f"} {
			w.write(dir+"/"+n, dir+n)
		}
	}
	fill("in/docs")
	fill("in/home/photos")
	fill("in/home/music")
	both := []string{"put", "bank", "--covers", "none", w.p("in/docs"), w.p("in/home")}
	w.keep(0, both...)
	_ = os.RemoveAll(w.p("in/home/photos"))
	_, e := w.keep(3, both...)
	w.has(e, "less than half their files: 1")
	_ = os.RemoveAll(w.p("in/docs"))
	_ = os.Mkdir(w.p("in/docs"), 0o755)
	_, e = w.keep(3, both...)
	w.has(e, "less than half their files: 1")
	w.keep(0, both...) // no smaller than last time
	w.edit("bank", "explained:\n  - {arrival: 2, why: moved}\n  - {arrival: 3, why: moved}\n")
	w.keep(0, "check")
}

func TestExplainedOnceIsNotForever(t *testing.T) { // 4
	w := newWorld(t)
	w.set("31d")
	other := w.write("in/other", "x")
	put := func(want int, body string) {
		w.keep(want, "put", "bank", "--covers", "none", other, w.write("in/log", body))
	}
	put(0, strings.Repeat("line\n", 100))
	put(3, "")
	put(3, "") // the same event
	w.edit("bank", "explained:\n  - {arrival: 2, why: rotated that day}\n")
	w.keep(0, "check")
	w.latest("bank", "log", "")
	big := strings.Repeat("line\n", 900)
	put(0, big)
	put(3, "")
	out, _ := w.keep(1, "check")
	w.has(out, "arrival 5 is marked")
	w.latest("bank", "log", big)
}

func TestFailedPartOfAnOldExport(t *testing.T) { // 5
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, at, "x")))
	w.keep(3, "put", "chat", "--taken", "2026-12-25T20:00Z", "--failed", "bob", w.write("in/a.jsonl", msg(2, "2026-12-25T10:00:00Z", "y")))
	w.keep(0, "put", "chat", "--nothing")
	out, _ := w.keep(1, "check")
	w.has(out, "arrival 2 is marked: parts of an old export that could not be read: 1")
}

func TestVoidIsStillLookedAfter(t *testing.T) { // 6
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, at, "x")))
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(2, at, "y")))
	w.edit("chat", "void:\n  - {arrival: 1, why: wrong chat}\n")
	w.rewrite("root/chat/arrivals/000001/files/a.jsonl", `"x"`, `"z"`)
	_, e := w.keep(0, "check")
	w.has(e, "arrival 1 is void, and its files are no longer what was stored")
	w.remove("root/chat/arrivals/000001")
	_, e = w.keep(0, "check")
	w.has(e, "arrival 1 is void and no longer there")
}

func TestLastIsWrittenFirst(t *testing.T) { // 7
	w := newWorld(t)
	w.chat()
	for i, s := range []string{"a", "b"} {
		w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(i, at, s)))
	}
	// killed after .last and before the arrival was in place
	if err := os.MkdirAll(w.p("root/chat/.incoming"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(w.p("root/chat/arrivals/000002"), w.p("root/chat/.incoming/000002")); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "check")
	out, _ := w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(5, at, "c")))
	w.has(out, "arrival 2: 1 new rows")
	w.keep(0, "check")
	// the same state without what was left behind is a loss
	w.remove("root/chat/arrivals/000002")
	out, _ = w.keep(1, "check")
	w.has(out, "arrival 2 is missing")
	// .last that cannot be written: nothing is stored
	v := newWorld(t)
	v.chat()
	v.keep(0, "put", "chat", v.write("in/a.jsonl", msg(1, at, "x")))
	v.remove("root/chat/.last")
	_ = os.MkdirAll(v.p("root/chat/.last/x"), 0o700)
	_, e := v.keep(1, "put", "chat", v.write("in/a.jsonl", msg(2, at, "y")))
	v.has(e, "Nothing was stored")
	if _, err := os.Stat(v.p("root/chat/arrivals/000002")); err == nil {
		t.Fatal("stored after all")
	}
}

func TestIDThatDoesNotNameARow(t *testing.T) { // 8
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, at, "hi")+msg(2, at, "hi")+msg(3, at, "yo")))
	w.rewrite("root/chat/source.yaml", "id: [id, ts]", "id: [text]")
	w.edit("chat", "changed:\n  - {what: id, from: \"id,ts\", to: text, on: 2026-12-26, why: x}\n")
	out, _ := w.keep(1, "check")
	w.has(out, "different rows share one: 1")
}

func TestChangedLineSaysFromWhatAndFromWhen(t *testing.T) { // 9
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-20T01:00:00Z", "x")+msg(2, at, "y")))
	w.rewrite("root/chat/source.yaml", "quiet: 30h", "quiet: 300h")
	line := func(from, on string) {
		w.edit("chat", "changed:\n  - {what: quiet, from: "+from+", to: 300h, on: "+on+", why: x}\n")
	}
	line("5h", "2026-12-01")
	out, _ := w.keep(1, "check")
	w.has(out, "quiet went from 30h to 300h")
	w.rewrite("root/chat/source.yaml", "from: 5h", "from: 30h")
	w.keep(0, "check") // since the first of December, so the silence of the 20th was normal
	w.rewrite("root/chat/source.yaml", "on: 2026-12-01", "on: 2026-12-26")
	out, _ = w.keep(1, "check")
	w.has(out, "silent from 2026-12-19") // allowing more from today on does not erase it
	w.has(out, "(quiet 30h)")
	w.rewrite("root/chat/source.yaml", "on: 2026-12-26", "on: 2027-02-01")
	out, _ = w.keep(1, "check")
	w.has(out, "quiet went from 30h to 300h")
}

func TestPartialRowsFillNothing(t *testing.T) { // 10
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-22T01:00:00Z", "x")+msg(2, at, "y")))
	part := w.write("in/a.jsonl", msg(3, "2026-12-23T01:00:00Z", "p")+msg(4, "2026-12-24T01:00:00Z", "q")+msg(5, "2026-12-25T01:00:00Z", "r"))
	w.keep(0, "put", "chat", "--partial", part)
	out, _ := w.keep(1, "check")
	w.has(out, "silent from 2026-12-21")
	w.keep(0, "put", "chat", part) // now as a whole look
	w.keep(0, "check")
}

func TestReaderIsToldAboutALoss(t *testing.T) { // 12
	w := newWorld(t)
	w.chat()
	for i, s := range []string{"a", "b", "c"} {
		w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(i, at, s)))
	}
	w.remove("root/chat/arrivals/000002")
	_, e := w.keep(1, "latest", "chat", "a")
	w.has(e, "arrival 2 is missing, so what is current is not known")
	_, e = w.keep(1, "check")
	w.has(e, "back from a copy")
	w.edit("chat", "void:\n  - {arrival: 2, why: lost for good}\n")
	w.keep(0, "latest", "chat", "a")
	w.remove("root/chat/arrivals/000001/SHA256SUMS")
	w.keep(1, "latest", "chat", "a")
}

func TestLastInTheFileIsCurrent(t *testing.T) { // 13
	w := newWorld(t)
	w.chat()
	old, changed := msg(1, at, "old"), msg(1, at, "new")
	w.keep(0, "put", "chat", w.write("in/a.jsonl", old))
	w.keep(3, "put", "chat", w.write("in/a.jsonl", old+changed))
	w.latest("chat", "a", changed)
	w.keep(0, "put", "chat", w.write("in/a.jsonl", old+changed+old))
	w.latest("chat", "a", old)
	w.keep(0, "put", "chat", w.write("in/a.jsonl", old+changed))
	w.latest("chat", "a", changed)
}

func TestOtherDisks(t *testing.T) { // 14: what ExFAT looks like
	w := newWorld(t)
	w.set("31d")
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/a", "x"))
	_ = os.Chmod(w.p("root/bank/arrivals/000001/files"), 0o700)
	for _, p := range []string{"._000001", "000001/._record.json", "000001/files/._a"} {
		w.write("root/bank/arrivals/"+p, "x")
	}
	w.write("root/bank/._source.yaml", "x")
	w.keep(0, "check")
	w.write("root/bank/arrivals/000001/files/b", "x")
	out, _ := w.keep(1, "check")
	w.has(out, "files not put there by keep: 1")
}

func TestOldSmallerExport(t *testing.T) { // 15
	w := newWorld(t)
	w.set("31d")
	big := strings.Repeat("line\n", 900)
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/log", big))
	w.keep(0, "put", "bank", "--covers", "none", "--taken", "2026-01-01", w.write("in/log", "line\n"))
	w.latest("bank", "log", big)
	w.keep(0, "check")
}

func TestFileThatBecameAFolder(t *testing.T) { // 16
	w := newWorld(t)
	w.set("31d")
	w.keep(0, "put", "bank", "--covers", "none", w.write("one/d/a", "x"), w.p("one/d"))
	w.write("two/d/a/b", "y")
	w.keep(0, "put", "bank", "--covers", "none", w.p("two/d"))
	_, e := w.keep(1, "latest", "bank", "--to", w.p("out"))
	w.has(e, "a file once and a folder later")
	w.latest("bank", "d/a/b", "y")
}

func TestKindRewritten(t *testing.T) { // 18
	w := newWorld(t)
	w.chat()
	f := w.write("in/a.jsonl", msg(1, at, "x"))
	w.keep(0, "put", "chat", f)
	w.rewrite("root/chat/source.yaml", "kind: rows", "kind: files")
	for _, l := range []string{"id: [id, ts]\n", "time: ts\n", "quiet: 30h\n"} {
		w.rewrite("root/chat/source.yaml", l, "")
	}
	_, e := w.keep(1, "put", "chat", "--covers", "none", f)
	w.has(e, "cannot change")
}

func TestEveryOtherDay(t *testing.T) { // D1
	w := newWorld(t)
	w.set("400d")
	for _, d := range []string{"01", "03", "04"} {
		w.keep(0, "put", "bank", "--covers", "2026-06-"+d, w.write("in/"+d+".csv", d))
	}
	out, _ := w.keep(1, "check")
	if strings.Count(out, "no data") != 1 {
		t.Fatalf("got:\n%s", out)
	}
	w.has(out, "no data from 2026-06-02 to 2026-06-02")
}

func TestOneNameForTwoMonths(t *testing.T) { // D2
	w := newWorld(t)
	w.set("400d")
	w.keep(0, "put", "bank", "--covers", "2026-04", w.write("in/activity.csv", "april"))
	may := w.write("in/activity.csv", "may")
	_, e := w.keep(3, "put", "bank", "--covers", "2026-05", may)
	w.has(e, "rename them")
	w.edit("bank", "void:\n  - {arrival: 2, why: name}\n")
	w.keep(0, "put", "bank", "--covers", "2026-05", w.write("in/activity-05.csv", "may"))
	w.keep(0, "check")
	w.latest("bank", "activity.csv", "april")
	w.latest("bank", "activity-05.csv", "may")
}
