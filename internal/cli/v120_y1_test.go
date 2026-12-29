package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// unread makes a project trips and a source work that keeps private to itself and is away, and stores these files, each by
// itself. back brings the source back.
func (w *world) unread(files ...string) (back func()) {
	w.Helper()
	w.papers()
	w.project("trips", "", "main", "a")
	w.keep(0, "put", "work", w.write("in/secret.txt", private))
	w.edit("work", "stays: here\n")
	w.move("root/work", "off")
	for i, text := range files {
		w.keep(3, "put", w.write("in/"+string(rune('a'+i))+".txt", text), "--under", "trips:W-1")
	}
	return func() { w.Helper(); w.move("off", "root/work") }
}

func (w *world) move(from, to string) {
	w.Helper()
	if err := os.Rename(w.p(from), w.p(to)); err != nil {
		w.Fatal(err)
	}
}

// records gives the records of trips, oldest first, and the folders they are in.
func (w *world) records() (out []map[string]any, dirs []string) {
	w.Helper()
	found, _ := filepath.Glob(w.p("trips/.keep/arrivals/*/record.json"))
	for _, f := range found {
		b, err := os.ReadFile(f)
		r := map[string]any{}
		if err != nil || json.Unmarshal(b, &r) != nil {
			w.Fatal(f, err)
		}
		out, dirs = append(out, r), append(dirs, filepath.Dir(f))
	}
	return out, dirs
}

func TestWhatWasNotComparedIsOnRecord(t *testing.T) { // INV-36
	w := newWorld(t)
	back := w.unread("one\n")
	w.keep(3, "add", "trips:W-1", "--", "echo", "two")
	n := len(tree(t, w.p("trips/.keep")))
	w.keep(3, "put", w.write("in/c.txt", "three\n"), "--under", "trips:W-1", "--dry-run")
	if len(tree(t, w.p("trips/.keep"))) != n {
		t.Error("a dry run wrote something")
	}
	all, dirs := w.records()
	if len(all) != 2 {
		t.Fatal(len(all))
	}
	for i, r := range all {
		x, _ := r["not_compared_with"].([]any)
		if len(x) != 1 || x[0].(map[string]any)["source"] != "work" || !strings.Contains(x[0].(map[string]any)["why"].(string), "gone") {
			t.Errorf("%v", r["not_compared_with"])
		}
		if b, _ := os.ReadFile(dirs[i] + "/SHA256SUMS"); strings.Contains(string(b), "work") || strings.Count(string(b), "\n") != 1 {
			t.Errorf("SHA256SUMS: %s", b)
		}
	}
	// one line, whatever the number of arrivals, and it is no problem
	o := w.said(0)
	if strings.Count(o, "without being compared with work") != 1 {
		t.Error(o)
	}
	for _, d := range dirs {
		w.has(o, filepath.Base(d))
	}
	w.has(first(w.keep(0, "check", "trips", "--json")), "without being compared with work")
	w.has(first(w.keep(0, "ls", "trips", "--json")), "without being compared with work")
	// it can be read again, and has none of it: nothing to say, in ls too, and later arrivals say nothing either
	back()
	w.keep(0, "put", w.write("in/d.txt", "four\n"), "--under", "trips:W-1")
	w.hasNot(first(w.keep(0, "ls", "trips", "--json")), "compared")
	o = w.said(0)
	w.hasNot(o, "compared")
	if all, _ := w.records(); all[0]["not_compared_with"] == nil || all[2]["not_compared_with"] != nil {
		t.Error("a record was written again, or says what is not so")
	}
}

func TestWhatShouldHaveStayedIsFoundLater(t *testing.T) { // INV-36
	for _, script := range []bool{false, true} {
		w := newWorld(t)
		back := w.unread("one\n")
		if script {
			w.keep(3, "add", "trips:W-1", "--", "sh", w.write("in/run.sh", ": '"+private+"'\necho hello\n"))
			w.move("off", "root/work")
			w.keep(0, "put", "work", w.p("in/run.sh"))
			w.move("root/work", "off")
		} else {
			w.keep(3, "put", w.write("in/b.txt", private), "--under", "trips:W-1")
		}
		w.keep(0, "check", "trips")
		back()
		_, dirs := w.records()
		n := filepath.Base(dirs[1])
		o := w.said(1)
		w.has(o, "arrival "+n+" has files of work, which stays on this computer")
		w.has(o, map[bool]string{false: "W-1/b.txt", true: "run.sh"}[script])
		w.hasNot(o, "arrival "+filepath.Base(dirs[0]))
		w.has(first(w.keep(1, "check", "trips", "--json")), `"code":"marked"`)
		line := regexp.MustCompile(`- \{arrival: ` + n + `, why: "\.\.\."\}`).FindString(o)
		if line == "" {
			t.Fatalf("no line to add in:\n%s", o)
		}
		was, _ := os.ReadFile(w.p("trips/.keep/config.yaml"))
		for _, how := range []string{"explained", "void"} { // the line as it is printed; it stays known
			w.write("trips/.keep/config.yaml", string(was)+how+":\n  "+strings.Replace(line, "...", "asked", 1)+"\n")
			o = w.said(0)
			w.has(o, "note: arrival "+n+" has files of work")
		}
		if err := os.RemoveAll(dirs[1] + "/files"); err != nil { // void, and somebody took the bytes away
			t.Fatal(err)
		}
		o = w.said(0)
		w.hasNot(o, "of work")
	}
}

// The note ends when somebody has spoken of the arrival, and not because the source has gone for good.
func TestWhenNobodyCanCompareAnyMore(t *testing.T) { // INV-36
	w := newWorld(t)
	w.unread("one\n", "two\n", "three\n", "four\n")
	_, dirs := w.records()
	n := func(i int) string { return filepath.Base(dirs[i]) }
	list, _ := os.ReadFile(w.p("cfg/sources.yaml"))
	w.write("cfg/sources.yaml", regexp.MustCompile(`(?m)^work:.*\n`).ReplaceAllString(string(list), ""))
	o := w.said(0)
	w.has(o, "not in the list of sources any more: arrivals "+n(0)+" to "+n(3)+")")
	w.rule("trips", "void:\n  - {arrival: "+n(1)+", why: x}\nexplained:\n  - {arrival: "+n(2)+", why: asked}")
	o = w.said(0)
	w.has(o, "any more: arrivals "+n(0)+", "+n(3)+")")
	w.rule("trips", "  - {arrival: "+n(0)+", why: asked}\n  - {arrival: "+n(3)+", why: asked}")
	o = w.said(0)
	w.hasNot(o, "compared")
}

// A declaration that cannot be read does not say whether the file may be here: that is still open, and no problem yet.
func TestAMatchWithASourceThatSaysNothing(t *testing.T) { // INV-36
	w := newWorld(t)
	back := w.unread(private)
	back()
	good, _ := os.ReadFile(w.p("root/work/source.yaml"))
	w.edit("work", "stay: x\n")
	o := w.said(0)
	w.has(o, "without being compared with work")
	w.write("root/work/source.yaml", strings.Replace(string(good), "stays: here\n", "", 1)) // nothing has to stay
	o = w.said(0)
	w.hasNot(o, "work")
	w.write("root/work/source.yaml", string(good))
	w.keep(1, "check", "trips")
}

// Hashes of files say nothing about rows, so what may be rows stays open, and nothing else does.
func TestRowsAreNotComparedLater(t *testing.T) { // INV-36
	row := msg(1, "2026-12-26T10:00:00Z", "hi") + "\n"
	for text, open := range map[string]bool{"{}x\nno row\n": false, "text\n" + row: true} {
		w := newWorld(t)
		w.chat()
		w.project("trips", "", "main", "a")
		w.keep(0, "put", "chat", w.write("in/ann.jsonl", row))
		w.edit("chat", "stays: here\n")
		w.move("root/chat", "off")
		f := w.write("in/a.txt", text)
		w.keep(3, "put", f, "--under", "trips:W-1")
		w.move("off", "root/chat")
		o := w.said(0)
		if strings.Contains(o, "without being compared with chat") != open {
			t.Errorf("%q: %s", text, o)
		}
		if open {
			w.has(o, "--dry-run")
			w.keep(1, "put", f, "--under", "trips:W-1", "--dry-run")
		}
	}
}

// Another computer can have another source of that name, so it does not compare.
func TestAnotherComputerDoesNotCompare(t *testing.T) { // INV-34, INV-36
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.papers()
	w.keep(0, "put", "work", w.write("one/in/b.txt", "another page\n"))
	w.edit2("one", "stays: here\n")
	w.move("one/root/work", "off")
	w.keep(3, "put", w.write("one/in/a.txt", private), "--under", "trips:W-1")
	w.move("off", "one/root/work")
	w.sync("one", "two", nil)
	w.computer("two")
	w.keep(0, "declare", "--here")
	w.papers()
	w.edit2("two", "stays: here\n")
	w.keep(0, "put", "work", w.p("one/in/a.txt"))
	o := w.said(0)
	w.has(o, "stored on another computer, which alone can compare them: arrivals "+w.arrivalOf("one", 1))
	w.computer("one")
	o = w.said(0)
	w.hasNot(o, "compared")
}

func (w *world) edit2(computer, add string) {
	w.Helper()
	p := computer + "/root/work/source.yaml"
	b, err := os.ReadFile(w.p(p))
	if err != nil {
		w.Fatal(err)
	}
	w.write(p, string(b)+add)
}

// said is all that check says of trips.
func (w *world) said(want int) string {
	w.Helper()
	o, e := w.keep(want, "check", "trips")
	return o + e
}

// A source of that name that has nothing from before is not the one that was meant: nothing was compared, so the note stays.
func TestAnotherSourceOfThatNameEndsNoDoubt(t *testing.T) { // INV-36
	for _, stays := range []string{"", "stays: here\n"} {
		w := newWorld(t)
		w.unread(private)
		list, _ := os.ReadFile(w.p("cfg/sources.yaml"))
		w.write("cfg/sources.yaml", regexp.MustCompile(`(?m)^work:.*\n`).ReplaceAllString(string(list), ""))
		w.clock("2026-12-27T20:00:00Z")
		w.papers() // as check advises for one that is lost for good
		w.edit("work", stays)
		w.has(w.said(0), "work now has nothing from before these were stored")
		w.keep(0, "put", "work", w.write("in/other.txt", "another page\n"))
		w.has(w.said(0), "work now has nothing from before these were stored")
		if stays != "" { // a match says enough, whichever source it is
			w.keep(0, "put", "work", w.p("in/secret.txt"))
			w.has(w.said(1), "has files of work")
		}
	}
}

func TestTheNoteSaysThatTheBytesAreTheSame(t *testing.T) { // INV-36
	w := newWorld(t)
	back := w.unread("one\n", private)
	back()
	w.edit("work", "stay: x\n")
	_, dirs := w.records()
	o := w.said(0)
	w.has(o, "it has the same bytes")
	w.has(o, "arrivals "+filepath.Base(dirs[1])+")")
	w.hasNot(o, filepath.Base(dirs[0]))
}

func TestJSONSaysWhyItMayHaveMoved(t *testing.T) { // INV-26
	w := newWorld(t)
	w.papers()
	w.project("house", "", "main", "a")
	w.Chdir(w.p(""))
	f := w.write("in/a.txt", "a\n")
	w.hasNot(first(w.keep(0, "put", "work", f, "--under", "lab/W-1", "--json")), "may_have_moved")
	w.move("house", "off")
	for _, args := range [][]string{{"put", "work", f, "--under", "lab/W-1", "--json"}, {"put", "work", f, "--under", "lab/W-1", "--json", "--dry-run"},
		{"add", "lab/W-1", f, "--source", "work", "--json"}, {"add", "lab/W-1", "--source", "work", "--json", "--", "echo", "x"}} {
		w.has(first(w.keep(3, args...)), `"may_have_moved":"the project house cannot be read now`)
	}
}
