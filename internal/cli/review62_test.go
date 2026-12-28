package cli

import (
	"os"
	"strings"
	"testing"
)

// What the review of 0.6.2 found.

func TestTheOrderOfArgumentsDecidesNothing(t *testing.T) { // INV-38
	for _, turned := range []bool{false, true} {
		w := newWorld(t)
		w.papers()
		w.keep(0, "put", "work", w.dated("v2/t.txt", "V2\n", "2026-11-01"), "--taken", "file")
		a, b := w.dated("a/t.txt", "V1\n", "2026-10-01"), w.dated("b/t.txt", "V1\n", "2026-12-01")
		if turned {
			a, b = b, a
		}
		_, e := w.keep(0, "put", "work", a, b, "--taken", "file")
		w.says(e, "are kept once: t.txt", "2026-10-01", "2026-12-01")
		w.want(first(w.keep(0, "latest", "work", "t.txt")), "V1\n")
	}
}

func TestDotsAndBlanksDoNotHideWhoseItIs(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.project("health", "", "main", "a")
	w.project("trips", "", "main", "a")
	f := w.write("in/f.txt", "f\n")
	w.Chdir(w.p("trips"))
	for _, under := range []string{"health:lab/../x", "health:W-1/..", "health: ..", "health/lab/../x", "W-0001/../x", "lab/../../x", "..", "x/.."} {
		for _, args := range [][]string{{"put", f, "--under", under}, {"add", under, f}, {"put", "work", f, "--under", under}} {
			_, e := w.keep(2, args...)
			w.has(e, "othing was stored")
		}
	}
	for _, under := range []string{"W-0001 ", " W-0001", "W-0001 /x", "failed/ W-0001", "W-0001\u00a0"} {
		for _, args := range [][]string{{"put", f, "--under", under}, {"add", under, f}, {"add", ".", "--name", under + "/f.txt", "--", "cat", f}} {
			_, e := w.keep(2, args...)
			w.has(e, "whose is W-0001")
		}
	}
	for _, under := range []string{"health:.", "health:", "health: / "} {
		_, e := w.keep(2, "put", f, "--under", under)
		w.has(e, "which folder of health?")
	}
	for under, want := range map[string]string{"failed/health:W-2": "health/failed/W-2", "health:./lab": "health/lab", "health : lab / x ": "health/lab/x", " my notes ": "trips/my notes"} {
		out, _ := w.keep(0, "put", f, "--under", under, "--refs")
		w.has(out, "keep:"+want+"/f.txt sha256:")
	}
	there(t, false, w.p("trips/.keep/arrivals/x"))
}

func TestEachFileIsComparedWithItself(t *testing.T) { // INV-7
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("one/big.txt", strings.Repeat("0123456789\n", 2000)), "--taken", "2026-10-01")
	w.keep(0, "put", "work", w.write("one/other.txt", "other\n"), "--taken", "2026-12-20")
	out, e := w.keep(3, "put", "work", w.write("two/big.txt", "tiny\n"), "--taken", "2026-11-01")
	w.has(out+e, "less than half their size")
	w.keep(1, "check")
	// an older state may well be smaller
	w.keep(0, "put", "work", w.write("three/other.txt", "o\n"), "--taken", "2026-01-01")
}

func TestWhatIsNotTheNewestIsSaid(t *testing.T) { // INV-38
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("one/a.txt", "newer\n"), "--taken", "2026-12-20")
	for _, args := range [][]string{
		{"put", "work", w.dated("two/a.txt", "older\n", "2026-11-01"), "--taken", "file"},
		{"put", "work", w.write("three/a.txt", "oldest\n"), "--taken", "2026-10-01"},
		{"add", ".", w.write("four/a.txt", "oldest of all\n"), "--source", "work", "--taken", "2026-09-01"},
	} {
		_, e := w.keep(0, args...)
		w.says(e, "not the newest", "a.txt")
	}
	_, e := w.keep(0, "put", "work", w.write("five/a.txt", "newest\n"))
	if strings.Contains(e, "not the newest") {
		t.Error(e)
	}
}

func TestATimeThatIsStillToCome(t *testing.T) { // INV-38
	w := newWorld(t)
	w.papers()
	out, e := w.keep(0, "put", "work", w.dated("in/a.txt", "a\n", "2027-03-01"), "--taken", "file")
	w.says(e, "in the future", "2026-12-2")
	if strings.Contains(e, "taken: 2027") {
		t.Error(out, e)
	}
	b, err := os.ReadFile(w.p("root/work/arrivals/000001/record.json"))
	if err != nil || strings.Contains(string(b), `"taken": "2027`) {
		t.Error(err, string(b))
	}
}
