package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// original gives the one stored file of that name in the .keep of a project.
func (w *world) original(project, name string) string {
	w.Helper()
	found, _ := filepath.Glob(w.p(project + "/.keep/arrivals/*/files/W-1/" + name))
	if len(found) != 1 {
		w.Fatalf("%s: %q", name, found)
	}
	return found[0]
}

func TestOriginalsThatGitHasAlready(t *testing.T) { // INV-17
	w := newWorld(t)
	w.checkout("trips")
	w.git(w.p("trips"), "add", "-f", ".keep")
	w.git(w.p("trips"), "commit", "-qm", "all of it")
	w.git(w.dir, "clone", "-q", w.p("trips"), w.p("clone"))
	for _, at := range []string{"trips", "trips/a", "."} { // the line works from where it was asked for
		w.git(w.p("trips"), "add", "-f", ".keep")
		w.Chdir(w.p(at))
		out, e := w.keep(1, "check", "trips")
		w.has(out, "git would hold its files in plain text")
		if strings.Contains(e, ".gitignore was changed") || strings.Contains(e, ".gitignore is gone") {
			t.Fatal(e)
		}
		line := hinted(t, e, "copy them first. ")
		if !strings.Contains(line, "rm -r -f -q --cached") {
			t.Fatal(e)
		}
		if out, err := exec.Command("sh", "-c", line).CombinedOutput(); err != nil {
			t.Fatal(line, err, string(out))
		}
		there(t, true, w.original("trips", "x"))
		w.keep(0, "check", "trips")
	}
	w.onlyLists("trips")
	// rules that were added and then edited, a .gitignore that lets all in, and one that git has not to be told is gone
	w.git(w.p("trips"), "add", "-f", ".keep")
	w.rule("trips", "# one")
	w.git(w.p("trips"), "add", ".keep/config.yaml")
	w.rule("trips", "# two")
	w.write("trips/.keep/arrivals/.gitignore", "!*\n!**\n")
	_, e := w.keep(1, "put", w.write("in/b.txt", "b\n"), "--under", "trips:W-2")
	w.has(e, "Nothing was stored. ")
	shell(t, hinted(t, e, "copy them first. "))
	w.onlyLists("trips")
	_, e = w.keep(1, "check", "trips")
	w.has(e, "arrivals/.gitignore lets them into git, and keep did not put it there: delete it")
	os.Remove(w.p("trips/.keep/arrivals/.gitignore"))
	w.keep(0, "check", "trips")
	// what the message warns of
	w.git(w.p("trips"), "commit", "-qm", "out")
	there(t, true, w.original("trips", "x"))
	at := w.original("clone", "x")
	w.git(w.p("clone"), "pull", "-q")
	there(t, false, at)
	// rules that were changed are still said to be
	w.write("trips/.keep/.gitignore", "")
	_, e = w.keep(1, "check", "trips")
	w.has(e, ".gitignore was changed")
}

// onlyLists says that git has the hashes and the rules of a .keep, and nothing else of it.
func (w *world) onlyLists(project string) {
	w.Helper()
	held := w.gitSays(w.p(project), "ls-files", ".keep")
	w.says(held, "SHA256SUMS", "config.yaml", "README.md")
	for _, l := range strings.Fields(held) {
		if b := filepath.Base(l); strings.Contains(l, "/files/") || b != "SHA256SUMS" && b != "config.yaml" && b != "README.md" && l != ".keep/.gitignore" {
			w.Error("git has", l)
		}
	}
}

// Where git would encrypt, a lost .gitignore is no problem, and the line that adds the lists adds no original all the same.
func TestTheLineThatAddsTheListsAddsNoOriginal(t *testing.T) { // INV-18
	for _, state := range []string{"whole", "gone", "lets all in", "one below"} {
		w := newWorld(t)
		w.write("a [b] c/trips/x", "x")
		p := w.p("a [b] c/trips")
		w.git(p, "init", "-q")
		w.Chdir(p)
		w.write("a [b] c/trips/.gitattributes", "** filter=git-crypt\n")
		w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
		w.git(p, "add", ".")
		w.git(p, "commit", "-qm", "x")
		for _, n := range []string{"a", "SHA256SUMS"} {
			w.keep(0, "put", w.write("in/"+n, n+"\n"), "--under", "trips:W-1")
		}
		switch state {
		case "gone":
			os.Remove(p + "/.keep/.gitignore")
		case "lets all in":
			w.write("a [b] c/trips/.keep/.gitignore", "!*\n")
		case "one below":
			w.write("a [b] c/trips/.keep/arrivals/.gitignore", "!*\n!**\n")
		}
		lists, _ := filepath.Glob(w.p("a \\[b] c/trips/.keep/arrivals/*/SHA256SUMS"))
		if len(lists) != 2 {
			t.Fatal(lists)
		}
		old := time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)
		for _, l := range lists {
			os.Chtimes(l, old, old)
		}
		_, e := w.keep(map[bool]int{true: 1}[state == "one below"], "check") // which keep did not put there
		shell(t, hinted(t, e, "To add them: "))
		w.onlyLists("a [b] c/trips")
		if staged := w.gitSays(p, "diff", "--cached", "--name-status"); strings.Count(staged, "A\t") != 2 || strings.Contains(staged, "D\t") {
			t.Error(state, staged)
		}
	}
}

func TestWhatIsVoidIsNamedWithItsReason(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.mail()
	w.project("house", "", "main", "a")
	f := w.write("in/a.txt", "one")
	refs := map[string]string{
		"mail":  first(w.keep(0, "put", "mail", "--refs", w.write("ann.jsonl", `{"id":"a","n":1`+stamp))),
		"work":  first(w.keep(0, "put", "work", "--refs", f)),
		"house": first(w.keep(0, "put", f, "--under", "house:W-1", "--refs")),
	}
	w.edit("mail", "void:\n  - {arrival: 1, why: wrong page}\n")
	w.edit("work", "void:\n  - {arrival: 1, why: wrong page}\n")
	a := w.arrivalOf(".", 1)
	w.rule("house", "void:\n  - {arrival: "+a+", why: wrong page}")
	// another row of that object, seen twice since, says nothing for this one
	other := w.write("in/ann.jsonl", `{"id":"b","n":2`+stamp)
	w.keep(0, "put", "mail", other)
	w.keep(0, "put", "mail", other)
	for source, want := range map[string]string{
		"mail":  "only in arrival 1 of mail, which source.yaml calls void: wrong page",
		"work":  "only in arrival 1 of work, which source.yaml calls void: wrong page",
		"house": "only in arrival " + a + " of house, which config.yaml calls void: wrong page",
	} {
		ref := strings.TrimSpace(refs[source])
		text := w.write("r.md", ref)
		out, _ := w.keep(1, "check", "--refs-in", text)
		w.has(out, want)
		out, _ = w.keep(1, "check", "--refs-in", text, "--json")
		var j textJSON
		if err := json.Unmarshal([]byte(out), &j); err != nil || len(j.Refs) != 1 || j.Refs[0].Void != "wrong page" || j.Refs[0].OK {
			t.Error(err, out)
		}
		w.has(out, want)
		_, e := w.keep(0, "latest", ref)
		w.has(e, want)
		out, e = w.keep(1, "latest", ref, "--json")
		w.has(out, want)
		if strings.Contains(out+e, "not as a file") {
			t.Error(out, e)
		}
	}
}

func TestWhyItWasVoidWhereItWasIsInTheJSON(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	old := first(w.keep(0, "put", "work", f, "--under", "house/W-1", "--refs"))
	w.project("house", "was: [work/house]", "main", "a")
	w.keep(0, "put", f, "--under", "house:W-1")
	w.edit("work", "void:\n  - {arrival: 1, why: moved}\n")
	out, _ := w.keep(0, "check", "--refs-in", w.write("n.md", old), "--json")
	w.says(out, `"ok":true`, `"found_in":"house"`, `"void":"moved"`)
}

func TestTheRulesAreToBeCommittedAtOnce(t *testing.T) { // INV-34
	w := newWorld(t)
	clean := func(at string) {
		t.Helper()
		w.git(w.p(at), "clean", "-fdq")
	}
	begin := func(at string) string {
		t.Helper()
		w.write(at+"/x", "x\n")
		w.git(w.p(at), "init", "-q")
		w.git(w.p(at), "add", "x")
		w.git(w.p(at), "commit", "-qm", "x")
		w.Chdir(w.p(at))
		_, e := w.keep(0, "declare", at, "--here", "--what", "x", "--who", "me")
		w.has(e, "git clean -fd")
		w.keep(0, "put", w.write("in/a.txt", at), "--under", at+":W-1")
		return e
	}
	begin("lost")
	at := w.original("lost", "a.txt")
	clean("lost")
	there(t, true, at)
	clean("lost")
	there(t, false, at) // which is why
	line := w.commit(begin("safe"))
	w.has(line, " add -- .keep/config.yaml .keep/.gitignore .keep/README.md")
	clean("safe")
	clean("safe")
	there(t, true, w.original("safe", "a.txt"))
	w.git(w.p("safe"), "commit", "-qm", "rules")
	if _, e := w.keep(0, "declare", "--here"); strings.Contains(e, "to commit") {
		t.Error("nothing is left to commit", e)
	}
	w.rule("safe", "# edited") // git has the .gitignore, so git clean lets it be
	_, e := w.keep(0, "declare", "--here")
	w.has(e, " add -- .keep/config.yaml\n")
	if strings.Contains(e, "git clean") {
		t.Error(e)
	}
	// JSON has it too; without git there is nothing to say
	w.write("other/x", "x")
	w.git(w.p("other"), "init", "-q")
	w.Chdir(w.p("other"))
	out, _ := w.keep(0, "declare", "other", "--here", "--what", "x", "--who", "me", "--json")
	w.has(out, ` add -- .keep/config.yaml`)
	w.write("bare/x", "x")
	w.Chdir(w.p("bare"))
	if _, e := w.keep(0, "declare", "bare", "--here", "--what", "x", "--who", "me"); strings.Contains(e, "git") {
		t.Error(e)
	}
}

func TestLsSaysWhyAndWhere(t *testing.T) { // INV-35
	w := newWorld(t)
	w.papers()
	w.project("solo", "", "main", "a")
	w.Chdir(w.dir)
	_, e := w.keep(4, "ls", "nosuch")
	w.has(e, "\nnosuch: no source is called that\n")
	// the line is lost from the list; its link under the root is still there, and look-in finds it too
	w.write("cfg/sources.yaml", "work: "+w.p("root/work")+"\nlook-in: ["+w.p("")+"]\n")
	for _, verb := range []string{"ls", "check", "latest"} {
		out, e := w.keep(4, verb, "solo")
		w.has(out+e, "no source is called")
		solo, err := filepath.EvalSymlinks(w.p("solo"))
		if err != nil {
			t.Fatal(err)
		}
		w.has(e, solo+"/.keep, which is not on the list. To put it there: cd "+solo+" && keep declare --here")
	}
	out, _ := w.keep(0, "ls")
	if n := strings.Count(out, "solo"); n != 1 {
		t.Error(n, out)
	}
	out, e = w.keep(1, "check")
	if n := strings.Count(out, "solo: "); n != 1 {
		t.Error(n, out)
	}
	w.has(e, "keep declare --here")
	// without look-in the link alone still tells
	w.write("cfg/sources.yaml", "work: "+w.p("root/work")+"\n")
	out, _ = w.keep(1, "check")
	w.has(out, "solo: it is not in the list")
	if err := os.Remove(w.p("root/solo")); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "check")
}

func TestAnswersEndAsSentences(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.project("trips", "", "main", "a")
	_, e := w.keep(2, "add", ".", "--name", "W-1/z.txt", "--", "touch", w.p("ran"))
	w.has(e, "Nothing was stored. Nothing was run\n")
	w.Chdir(w.dir)
	_, e = w.keep(2, "add", ".", "--", "touch", w.p("ran"))
	w.has(e, "--source NAME. Nothing was stored or run")
	there(t, false, w.p("ran"))
}

func TestTheFirstHelpNamesBothSwitches(t *testing.T) {
	w := newWorld(t)
	out, _ := w.keep(0, "--help")
	w.says(strings.Join(strings.Fields(out), " "), "--here", "--refs-in")
}

// Somebody who meets a .keep in a repository, a citation or a was: line has only this to go by.
func TestTheFirstHelpSaysWhatAKeepFolderIs(t *testing.T) {
	w := newWorld(t)
	out, _ := w.keep(0, "--help")
	w.says(strings.Join(strings.Fields(out), " "), "its folder .keep", "keep declare NAME --here", "keep add PROJECT:TASK FILE", "keep put --under PROJECT:TASK FILE", "keep latest PROJECT TASK/", "was: in")
	out, _ = w.keep(0, "put", "--help")
	if text := strings.Join(strings.Fields(out), " "); strings.Contains(text, "branch") { // INV-33: nothing is worked out from it
		t.Error("put works no folder out of a branch: ", text)
	}
}
