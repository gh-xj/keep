package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// stored gives where the last arrival of a source put its files and its script.
func (w *world) stored(source, arrival string) string {
	w.Helper()
	r := w.record(source, arrival)
	var at []string
	for _, m := range r.Set {
		at = append(at, m.Path)
	}
	if r.Run.Script != nil {
		at = append(at, r.Run.Script.Path)
	}
	return strings.Join(at, " ")
}

func TestEverythingOfAFailedCommandGoesToFailed(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	w.Chdir(w.dir)
	w.write("s.sh", "echo half; echo why >&2; exit 4\n")
	add := func(args ...string) {
		t.Helper()
		w.keep(exitMarked, append([]string{"add", "--source", "work"}, args...)...)
	}
	add("W-1", "--name", "a.txt", "--", "sh", "s.sh")
	w.want(w.stored("work", "000001"), "failed/W-1/a.txt failed/W-1/a.txt.stderr failed/W-1/a.txt.script/s.sh")
	add("W-1", "--name", "b.txt", "--timeout", "100ms", "--", "sleep", "5")
	w.want(w.stored("work", "000002"), "failed/W-1/b.txt")
	add("W-1", "--name", "c.txt", "--", "sh", "-c", "kill $$")
	w.want(w.stored("work", "000003"), "failed/W-1/c.txt")
	add("W-1", "--name", "d.txt", "--", "sh", "-c", "echo no >&2")
	w.want(w.stored("work", "000004"), "failed/W-1/d.txt failed/W-1/d.txt.stderr")
	add("W-1", "--name", "e.txt", "--must-say", "total", "--", "echo", "x")
	w.want(w.stored("work", "000005"), "failed/W-1/e.txt")
	for i, under := range []string{"failed/W-1", "failed", "."} { // once, however it is said
		name := []string{"f.txt", "f.txt", "failed/f.txt"}[i]
		add(under, "--name", name, "--", "false")
		w.want(w.stored("work", fmt.Sprintf("%06d", 6+i)), []string{"failed/W-1/f.txt", "failed/f.txt", "failed/f.txt"}[i])
	}
	add(".", "--name", "g.txt", "--", "false")
	w.want(w.stored("work", "000009"), "failed/g.txt")
	w.keep(0, "check")
}

func TestTheFailedNameIsCheckedBeforeTheCommandRuns(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.repository("root")
	w.write("root/.gitattributes", "work/** filter=git-crypt\nwork/arrivals/*/files/failed/** -filter\n")
	w.write("cwd/x", "")
	w.Chdir(w.p("cwd"))
	_, e := w.keep(1, "add", "--source", "work", "W-1", "--name", "a.txt", "--", "touch", w.p("ran"))
	w.has(e, "Nothing was run")
	if _, err := os.Stat(w.p("ran")); err == nil {
		t.Fatal("the command ran")
	}
	w.write("root/.gitattributes", "work/** filter=git-crypt\n")
	w.keep(0, "add", "--source", "work", "W-1", "--name", "a.txt", "--", "touch", w.p("ran"))
}

// A record as keep 0.6.2 wrote it: the output of a failed command under its own name. It stays where it is, and is still
// known to have failed.
func TestAFailedRunOfAnOlderKeep(t *testing.T) {
	w := newWorld(t)
	w.papers()
	const sum = "e2884174460d9f7726ac769c753754511a19bf51915a086bdd0d723860154276"
	sums := sum + "  files/W-1/page.txt\n"
	record := fmt.Sprintf(`{
 "arrival": 1,
 "source": "work",
 "put": "2026-12-26T20:00:00Z",
 "taken": "2026-12-26T20:00:00Z",
 "declared": {"kind": "files", "every": "none", "zone": "America/Los_Angeles"},
 "partial": true,
 "handed": 1,
 "kept": 1,
 "set": [{"path": "W-1/page.txt", "modified": "2026-12-26T20:00:00Z", "at": "000001/files/W-1/page.txt", "sha256": "%s", "bytes": 12}],
 "run": {"command": ["sh", "-c", "echo half a page; exit 4"], "cwd": "/", "exit": 4, "start": "2026-12-26T20:00:00Z", "end": "2026-12-26T20:00:00Z"},
 "sums": "%x",
 "format": 1,
 "program": "keep 0.6.2"
}
`, sum, sha256.Sum256([]byte(sums)))
	w.write("root/work/arrivals/000001/files/W-1/page.txt", "half a page\n")
	w.write("root/work/arrivals/000001/SHA256SUMS", sums)
	w.write("root/work/arrivals/000001/record.json", record)
	w.write("root/work/.last", fmt.Sprintf("000001 %x\n", sha256.Sum256([]byte(record))))
	w.keep(0, "check")
	for _, asked := range [][]string{{"keep:work/W-1/page.txt sha256:" + sum[:16]}, {"work", "W-1/page.txt"}} {
		out, e := w.keep(0, append([]string{"latest"}, asked...)...)
		w.want(out, "half a page\n")
		w.has(e+"by a command that failed", "by a command that failed")
	}
	_, e := w.keep(0, "latest", "work", "W-1/page.txt")
	w.has(e, "printed by a command that failed (exit 4): W-1/page.txt")
	// a good one takes its place, and a failure after that does not
	w.Chdir(w.dir)
	w.keep(0, "add", "--source", "work", "W-1", "--name", "page.txt", "--", "echo", "whole")
	_, e = w.keep(exitMarked, "add", "--source", "work", "W-1", "--name", "page.txt", "--", "false")
	w.has(e, "keep latest work 'W-1/page.txt'")
	out, _ := w.keep(0, "latest", "work", "W-1/page.txt")
	w.want(out, "whole\n")
}

func TestOnlyFailedOutputIsNamed(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	w.Chdir(w.dir)
	run := func(want int, script string) string {
		t.Helper()
		_, e := w.keep(want, "add", "--source", "work", "W-1", "--name", "page.txt", "--", "sh", "-c", script)
		return e
	}
	w.has(run(exitMarked, "echo one; exit 4"), "there is no good version of it yet")
	for _, args := range [][]string{{"W-1/page.txt"}, {"W-1/page.txt", "--refs"}} {
		out, e := w.keep(exitUnreached, append([]string{"latest", "work"}, args...)...)
		w.want(out, "")
		w.has(e, "a command for it failed (exit 4)")
		w.has(e, "keep latest work 'failed/W-1/page.txt'")
	}
	out, _ := w.keep(0, "latest", "work", "failed/W-1/page.txt")
	w.want(out, "one\n")

	w.clock("2026-12-26T21:00:00Z")
	run(0, "echo good")
	w.clock("2026-12-26T22:00:00Z")
	w.has(run(exitMarked, "echo two; exit 5"), "the good version from before is still there, and is what you get from: keep latest work 'W-1/page.txt'")
	out, e := w.keep(0, "latest", "work", "W-1/page.txt")
	w.want(out, "good\n")
	w.has(e, "a command for it has failed since (exit 5); what it printed is kept as failed/W-1/page.txt")
	out, e = w.keep(0, "latest", "work", "W-1/")
	w.has(out, "W-1/page.txt")
	if strings.Contains(out+e, "failed") {
		t.Fatal(out, e)
	}
	w.keep(0, "latest", "work", "W-1/", "--to", w.p("to"))
	if b, _ := os.ReadFile(w.p("to/W-1/page.txt")); string(b) != "good\n" {
		t.Fatalf("%q", b)
	}
	if _, err := os.Stat(w.p("to/failed")); err == nil {
		t.Fatal("failed output in a folder that was not asked for")
	}
	_, e = w.keep(exitUnreached, "diff", "work", "W-1/page.txt") // the failed runs are no versions of it
	w.has(e, "there is only one version")
}

// Under failed/ the newest is current, also after one that was handed over.
func TestTheNewestFailedOutputIsCurrent(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.Chdir(w.dir)
	w.keep(0, "put", "work", "--under", "failed/W-1", "--note", "failed-command=exit 1", "--partial", w.write("in/page.txt", "handed over\n"))
	w.clock("2026-12-26T21:00:00Z")
	w.keep(exitMarked, "add", "--source", "work", "W-1", "--name", "page.txt", "--", "sh", "-c", "echo ran; exit 4")
	out, _ := w.keep(0, "latest", "work", "failed/W-1/page.txt")
	w.want(out, "ran\n")
}

func TestAFailedRunInAProject(t *testing.T) { // INV-33
	w := newWorld(t)
	w.checkout("trips")
	w.write("trips/.work/items/W-0040.yaml", "status: active\n")
	out, e := w.keep(exitMarked, "add", "Trips:W-9999", "--name", "a.txt", "--json", "--", "false")
	w.has(e, "trips has no W-9999 in .work")
	w.has(e, "new folder")
	var j struct {
		ToCommit string `json:"to_commit"`
		NoTask   string `json:"no_task"`
	}
	if err := json.Unmarshal([]byte(out), &j); err != nil || j.NoTask != "W-9999" || j.ToCommit == "" {
		t.Fatal(err, out)
	}
	_, e = w.keep(exitMarked, "add", "trips:W-9999", "--name", "a.txt", "--", "false")
	if strings.Contains(e, "new folder") {
		t.Fatal(e)
	}
	_, e = w.keep(2, "put", "trips", w.write("in/f", "f"))
	w.has(e, "Used last: W-9999, W-1.")
}
