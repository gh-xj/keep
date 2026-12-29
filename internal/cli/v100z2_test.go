package cli

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (w *world) real(p string) string {
	w.Helper()
	r, err := filepath.EvalSymlinks(w.p(p))
	if err != nil {
		w.Fatal(err)
	}
	return r
}

func (w *world) hasNot(text, not string) {
	w.Helper()
	if strings.Contains(text, not) {
		w.Fatalf("%q in:\n%s", not, text)
	}
}

func TestWhatIsNotOfKeepIsToldWhereToGo(t *testing.T) { // INV-5
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", "a\n"))
	w.project("house", "", "main", "a")
	w.write("house/.keep/.DS_Store", "x")
	w.keep(0, "check", "house")
	w.write("house/.keep/maint/note.txt", "x")
	out, e := w.keep(1, "check", "house")
	w.want(out, "house: something in its folder was not put there by keep\n") // the line that was there before
	w.has(e, "/.keep/maint. Move it out of .keep")
	w.has(e, "README.md")
	w.hasNot(e, "two computers")
	w.write("house/.keep/config (conflicted copy).yaml", "x")
	out, e = w.keep(1, "check", "house")
	w.has(out, "not put there by keep: 2\n") // the second does not come in unseen
	w.has(e, "conflicted copy).yaml. Most likely a second copy of config.yaml")
	// what the answer promises of README.md
	w.write("house/.keep/README.md", "my notes\n")
	w.Chdir(w.p("house"))
	w.keep(0, "declare", "--here")
	if b, _ := os.ReadFile(w.p("house/.keep/README.md")); string(b) != "my notes\n" {
		t.Error(string(b))
	}
	// a source that is no project: the folder is said, not the name
	w.write("root/work/ann.txt", "x")
	out, e = w.keep(1, "check", "work")
	w.has(e, "root/work keep has only source.yaml")
	w.hasNot(out+e, "ann")
	if err := os.Remove(w.p("root/work/ann.txt")); err != nil {
		t.Fatal(err)
	}
	w.write("root/work/arrivals/ann.txt", "x")
	w.write("root/work/arrivals/bob.txt", "x")
	w.write("root/work/arrivals/000001/cy.txt", "x")
	out, e = w.keep(1, "check", "work")
	w.want(out, "work: something in arrivals/ was not put there by keep: 2\nwork: arrival 1: files not put there by keep: 1\n")
	w.has(e, "root/work/arrivals belong only folders")
	w.has(e, "root/work/arrivals/000001 belong only record.json")
	w.hasNot(out+e, "ann")
}

func TestTheProjectHereIsNotToBlame(t *testing.T) {
	const says = "note: house, the project here, has no problem"
	w := newWorld(t)
	w.papers()
	w.project("house", "", "main", "a")
	_, e := w.keep(0, "check")
	w.hasNot(e, says)
	w.set("1d") // nobody has looked yet
	out, e := w.keep(1, "check")
	w.has(out, "bank: nobody has looked yet")
	w.has(e, says+"; those above are of other sources. This one alone: keep check house\n")
	for _, args := range [][]string{{"check", "--json"}, {"check", "bank"}} {
		_, e = w.keep(1, args...)
		w.hasNot(e, "project here")
	}
	w.write("house/.keep/x", "x") // now it has one
	_, e = w.keep(1, "check")
	w.hasNot(e, "project here")
	w.Chdir(w.dir) // where a daily run stands
	_, e = w.keep(1, "check")
	w.hasNot(e, "project here")
}

func TestOffTheListIsSaidEverywhere(t *testing.T) { // INV-35
	w := newWorld(t)
	w.papers()
	w.project("house", "", "main", "a")
	w.keep(0, "add", "house:W-1", w.write("in/a.txt", "a\n"))
	house, work := w.real("house"), w.real("root/work")
	line := "cd " + house + " && keep declare --here"
	w.write("cfg/sources.yaml", "{}\n") // the link under the root is left
	for _, args := range [][]string{{"check"}, {"check", "house"}} {
		out, e := w.keep(map[int]int{1: 1, 2: 0}[len(args)], args...)
		w.has(out, "house: ok")
		w.has(e, "house: note: it is not on the list of this computer")
		w.has(e, line)
	}
	out, _ := w.keep(0, "check", "house", "--json")
	w.has(out, "is not on the list of this computer")
	w.Chdir(w.dir)
	for _, args := range [][]string{{"check", "house"}, {"ls", "house"}, {"latest", "house"}, {"latest", "house", "W-1/a.txt"}, {"diff", "house", "W-1/a.txt"}} {
		_, e := w.keep(4, args...)
		w.has(e, line)
		args[1] = "work"
		_, e = w.keep(4, args...)
		w.has(e, "add this line to "+w.p("cfg/sources.yaml")+", inside its braces: work: "+work)
	}
	_, e := w.keep(1, "check")
	w.has(e, line)
	// the line does what it says
	w.write("cfg/sources.yaml", "{work: "+work+"}\n")
	w.Chdir(house)
	w.keep(0, "declare", "--here")
	_, e = w.keep(0, "check")
	w.hasNot(e, "not on the list")
}

func TestASourceThatMovedSaysWhereTo(t *testing.T) { // INV-33
	const went = "work/lab has moved to the project house: keep "
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	line, _ := w.keep(0, "put", "work", f, "--under", "lab/W-1", "--refs")
	text := w.write("r.md", line)
	w.project("house", "was: [work/lab]", "main", "a")
	w.keep(0, "add", "house:W-1", f)
	w.Chdir(w.dir)
	_, e := w.keep(0, "check", "work") // it is whole, and that is what was asked
	w.hasNot(e, "moved")
	_, e = w.keep(4, "check", "work/lab")
	w.has(e, went+"check house")
	gone := func() {
		t.Helper()
		for _, verb := range []string{"check", "ls"} {
			_, e := w.keep(4, verb, "work")
			w.has(e, went+"check house")
		}
		_, e := w.keep(4, "latest", "work")
		w.has(e, went+"latest house")
		_, e = w.keep(4, "latest", "work", "lab/W-1/a.txt")
		w.has(e, "keep latest house W-1/a.txt")
		w.keep(0, "check", "--refs-in", text)
	}
	if err := os.Rename(w.p("root/work"), w.p("old")); err != nil { // the line is still on the list
		t.Fatal(err)
	}
	gone()
	w.write("cfg/sources.yaml", "house: "+w.p("house/.keep")+"\n")
	gone()
	_, e = w.keep(4, "ls", "work", "--arrivals")
	w.has(e, went+"ls house")
}

func TestVoidByMistake(t *testing.T) { // INV-10
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", "a\n"), "--under", "lab")
	was := first(w.keep(0, "latest", "work"))
	b, _ := os.ReadFile(w.p("root/work/source.yaml"))
	w.edit("work", "void:\n  - {arrival: 1, why: wrong day}\n")
	for _, name := range []string{"lab/a.txt", "lab/"} {
		_, e := w.keep(4, "latest", "work", name)
		w.has(e, "; arrival 1 has it, which source.yaml calls void: wrong day")
	}
	_, e := w.keep(4, "latest", "work", "lab/b.txt")
	w.hasNot(e, "void")
	w.write("root/work/source.yaml", string(b))
	w.want(first(w.keep(0, "latest", "work")), was)
	w.chat()
	row := msg(1, "2026-12-26T10:00:00Z", "x")
	w.keep(0, "put", "chat", w.write("in/ann.jsonl", row))
	w.keep(0, "put", "chat", w.p("in/ann.jsonl"))
	w.edit("chat", "void:\n  - {arrival: 1, why: wrong day}\n")
	// it was handed over again since, so it counts: INV-9
	w.want(first(w.keep(0, "latest", "chat")), "ann\n")
	w.want(first(w.keep(0, "latest", "chat", "ann")), row)
	w.has(first(w.keep(0, "latest", "chat", "ann", "--refs")), "keep:chat/ann#")
	w.want(first(w.keep(0, "latest", "chat", "--since", "1")), "ann\n")
	w.has(first(w.keep(0, "latest", "chat", "--to", w.p("out"))), "1 files")
	w.edit("chat", "  - {arrival: 2, why: wrong day}\n")
	w.want(first(w.keep(0, "latest", "chat")), "")
	_, e = w.keep(4, "latest", "chat", "ann")
	w.has(e, "calls void: wrong day")
	w.hasNot(e, "there is: ann")
}

func TestNoNewDeclarationForWhatMoved(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	w.keep(0, "put", "work", f, "--under", "lab/W-1")
	w.project("house", "was: [work/lab]", "main", "a")
	w.write("cfg/sources.yaml", "house: "+w.p("house/.keep")+"\n")
	w.Chdir(w.dir)
	for _, args := range [][]string{{"put", "work", f, "--under", "lab/W-1"}, {"add", "lab/W-1", f, "--source", "work"}} {
		_, e := w.keep(4, args...)
		w.has(e, "work/lab has moved to the project house: keep add house:TASK FILE...")
		w.hasNot(e, "keep declare")
	}
}

func TestTheDeclarationOfAnotherSourceIsNotOffered(t *testing.T) {
	w := newWorld(t)
	w.project("house", "", "main", "a")
	w.keep(0, "add", "house:W-1", w.write("in/a.txt", "a\n"))
	all, _ := filepath.Glob(w.p("house/.keep/arrivals/*"))
	if len(all) != 1 {
		t.Fatal(all)
	}
	moved := w.p("house/.keep/arrivals/1000000001")
	if err := os.Rename(all[0], moved); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(moved + "/record.json")
	if err != nil {
		t.Fatal(err)
	}
	was := strings.TrimPrefix(filepath.Base(all[0]), "0")
	if err := os.Remove(moved + "/record.json"); err != nil {
		t.Fatal(err)
	}
	w.write("house/.keep/arrivals/1000000001/record.json", strings.ReplaceAll(string(b), was, "1000000001"))
	if err := os.Remove(w.p("house/.keep/config.yaml")); err != nil {
		t.Fatal(err)
	}
	w.Chdir(w.dir)
	o, e := w.keep(4, "check", "house")
	w.has(o+e, "take config.yaml from git or a copy")
	w.hasNot(o+e, "jq -r .declaration")
}

func TestNobodyIsToldToTakeAnOriginalAway(t *testing.T) {
	for _, damage := range []func(w *world, a string) error{
		func(w *world, a string) error { // the list is empty
			return errors.Join(os.Remove(a+"/SHA256SUMS"), os.WriteFile(a+"/SHA256SUMS", nil, 0o600))
		},
		func(w *world, a string) error { return os.Remove(a + "/record.json") },
		func(w *world, a string) error { return os.Rename(a+"/files/a.txt", a+"/files/a 2.txt") },
	} {
		w := newWorld(t)
		w.papers()
		w.keep(0, "put", "work", w.write("in/a.txt", "a\n"))
		if err := damage(w, w.p("root/work/arrivals/000001")); err != nil {
			t.Fatal(err)
		}
		o, e := w.keep(1, "check", "work")
		w.hasNot(o+e, "ove the rest out")
	}
}
