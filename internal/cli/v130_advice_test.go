package cli

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

// A line that keep prints for the reader to run is code. Each test here brings the situation about, takes the line from what keep
// printed, runs it as it stands, and compares the whole made-up world before and after.

// asPrinted runs a line as it stands, in a shell that finds keep on its path: the test binary, in its place.
func (w *world) asPrinted(line string) (said string, code int) {
	w.Helper()
	bin := w.p("bin-of-the-test")
	if _, err := os.Stat(bin); err != nil {
		w.write("bin-of-the-test/keep", "#!/bin/sh\nKEEP_AS_PROGRAM=1 exec "+store.ShellWord(os.Args[0])+" \"$@\"\n")
		if err := os.Chmod(bin+"/keep", 0o755); err != nil {
			w.Fatal(err)
		}
	}
	c := exec.Command("sh", "-c", line)
	c.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	out, err := c.CombinedOutput()
	if err != nil && c.ProcessState == nil {
		w.Fatal(line, err)
	}
	return string(out), c.ProcessState.ExitCode()
}

// runs is asPrinted for a line that has to work.
func (w *world) runs(line string) string {
	w.Helper()
	said, code := w.asPrinted(line)
	if code != 0 {
		w.Fatalf("%s\nexit %d: %s", line, code, said)
	}
	return said
}

// after gives what follows a word in an answer, up to the end of its line.
func (w *world) after(said, word string) string {
	w.Helper()
	_, line, ok := strings.Cut(said, word)
	if !ok {
		w.Fatalf("no %q in:\n%s", word, said)
	}
	line, _, _ = strings.Cut(line, "\n")
	return line
}

// state gives every file, link and folder of the made-up world as it is: a file by its mode and its hash, a link by where it leads.
// What keep remembers between two calls, its locks, and what the test itself puts there to run a line are left out.
func (w *world) state() map[string]string {
	w.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(w.dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(w.dir, p)
		switch {
		case d.IsDir() && (d.Name() == "state" && filepath.Base(filepath.Dir(p)) == "cfg" || rel == "bin-of-the-test" || rel == "tmp"):
			return fs.SkipDir
		case strings.HasSuffix(rel, ".lock") || rel == "localtime" || rel == ".":
			return nil
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			out[rel] = "folder"
		case i.Mode()&fs.ModeSymlink != 0:
			to, _ := os.Readlink(p)
			out[rel] = "link to " + to
		default:
			b, err := os.ReadFile(p)
			if err != nil && i.Mode().Perm()&0o400 != 0 {
				return err
			}
			sum := sha256.Sum256(b)
			out[rel] = fmt.Sprint(i.Mode(), " ", hex.EncodeToString(sum[:8]))
		}
		return nil
	})
	if err != nil {
		w.Fatal(err)
	}
	return out
}

// only fails unless exactly these differ from an earlier state: "gone NAME", "new NAME", "other NAME". A name that ends in / stands
// for all that is new below it.
func (w *world) only(before map[string]string, want ...string) {
	w.Helper()
	now, got := w.state(), []string{}
	below := func(name string) bool {
		return slices.ContainsFunc(want, func(x string) bool { return strings.HasSuffix(x, "/") && strings.HasPrefix("new "+name+"/", x) })
	}
	for name, was := range before {
		if is, ok := now[name]; !ok {
			got = append(got, "gone "+name)
		} else if is != was {
			got = append(got, "other "+name)
		}
	}
	for name := range now {
		if _, ok := before[name]; !ok && !below(name) {
			got = append(got, "new "+name)
		}
	}
	want = slices.DeleteFunc(slices.Clone(want), func(x string) bool { return strings.HasSuffix(x, "/") })
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		w.Fatalf("what differs in the world:\n  %s\nand it should be:\n  %s", strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// largeAt is a project whose large files go to a folder, with one arrival: a large file and, beside it, a small one of its own
// whose name is that of the large one and .new.
func (w *world) largeAt(at string) (arrival string) {
	w.Helper()
	w.computer("one")
	w.write(at+"/x", "")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	b, err := os.ReadFile(w.p("one/trips/.keep/config.yaml"))
	if err != nil {
		w.Fatal(err)
	}
	w.write("one/trips/.keep/config.yaml", string(b)+"large: {over: 1MB, at: "+w.p(at)+"}\n")
	w.keep(0, "put", w.write("one/in/film.mov", strings.Repeat("0123456789", 100_001)), w.write("one/in/film.mov.new", "an original of its own, made up\n"), "--under", "trips:W-1")
	return w.arrivalOf("one", 1)
}

// To make a link to a large file again, keep built it as NAME.new beside it and removed first what was called so: an original, when
// the large file NAME had one called NAME.new next to it. The same for .gitignore and README.md of a .keep and a note of
// somebody called .gitignore.new, for the number of the computer, and for what keep remembers of large files.
func TestMakingALinkAgainRemovesNoOriginal(t *testing.T) { // INV-2
	w := newWorld(t)
	n := w.largeAt("disk/at")
	link := "one/trips/.keep/arrivals/" + n + "/files/W-1/film.mov"
	if err := os.Rename(w.p("disk/at"), w.p("disk/at2")); err != nil { // the disk has another name now
		t.Fatal(err)
	}
	w.rewrite("one/trips/.keep/config.yaml", w.p("disk/at")+"}", w.p("disk/at2")+"}")
	out, notes := w.keep(0, "check", "trips")
	line := w.after(notes, "links to large files that lead elsewhere than the rules say: 1; this makes them again: ")
	before := w.state()
	w.runs(line)
	w.only(before, "other "+link)
	if to, _ := os.Readlink(w.p(link)); to != w.p("disk/at2/arrivals/"+n+"/files/W-1/film.mov") {
		t.Fatal(to)
	}
	if out, notes = w.keep(0, "check", "trips"); strings.Contains(out+notes, "links") {
		t.Fatal(out, notes)
	}
	out, _ = w.keep(0, "latest", "trips", "W-1/film.mov.new")
	w.want(out, "an original of its own, made up\n")
}

func TestWritingTheRulesForGitAgainRemovesNoNote(t *testing.T) { // INV-2
	w := newWorld(t)
	w.checkout("trips")
	mine := []string{"trips/.keep/.gitignore.new", "trips/.keep/README.md.new"}
	for _, name := range mine {
		w.write(name, "a note of somebody, made up: "+name+"\n")
	}
	w.remove("trips/.keep/.gitignore")
	w.remove("trips/.keep/README.md")
	_, said := w.keep(1, "put", w.write("in/b.txt", "b\n"), "--under", "trips:W-2")
	line := w.after(said, ".keep/.gitignore is gone; this writes it again: ")
	before := w.state()
	w.runs(line)
	w.only(before, "new trips/.keep/.gitignore", "new trips/.keep/README.md")
	out, _ := w.keep(1, "check", "trips") // the two notes are no part of a .keep, and check goes on saying so
	w.has(out, "something in its folder was not put there by keep: 2")
	w.keep(0, "put", w.p("in/b.txt"), "--under", "trips:W-2")
	w.only(before, "new trips/.keep/.gitignore", "new trips/.keep/README.md", "new trips/.keep/arrivals/", "other trips/.keep/.last-"+w.arrivalOf("", 1)[:4])
}

// The line that makes links again, and the one that puts a project back on the list, are declare --here, and that wrote the rules for
// git anew whenever they were not keep's own, byte for byte: a line that somebody had added was gone, and nothing said so. Now git
// is asked: rules that keep the originals out stay as they are, whatever was added to them.
func TestLinesAddedToTheRulesForGitStay(t *testing.T) { // INV-2
	const mine = "# my own note, made up\n!/INDEX.md\n"
	w := newWorld(t)
	n := w.largeAt("disk/at") // in no repository
	own, err := os.ReadFile(w.p("one/trips/.keep/.gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	w.write("one/trips/.keep/.gitignore", string(own)+mine)
	if err := os.Rename(w.p("disk/at"), w.p("disk/at2")); err != nil {
		t.Fatal(err)
	}
	w.rewrite("one/trips/.keep/config.yaml", w.p("disk/at")+"}", w.p("disk/at2")+"}")
	_, said := w.keep(0, "check", "trips")
	line := w.after(said, "this makes them again: ")
	before := w.state()
	w.hasNot(w.runs(line), "note:")
	w.only(before, "other one/trips/.keep/arrivals/"+n+"/files/W-1/film.mov")

	for _, rules := range []string{string(own) + mine, mine + string(own), strings.ReplaceAll(string(own)+mine, "\n", "\r\n"), string(own) + "!*.md\n*.tmp\n", "*\n"} {
		w := newWorld(t)
		w.checkout("trips")
		w.write("trips/.keep/.gitignore", rules)
		w.write("cfg/sources.yaml", "look-in: ["+w.p("")+"]\n")
		_, said := w.keep(1, "check")
		line := w.after(said, "to put it there: ")
		before := w.state()
		w.hasNot(w.runs(line), "note: "+w.p(""))
		w.only(before, "other cfg/sources.yaml")
		w.keep(0, "put", w.write("in/b.txt", "b\n"), "--under", "trips:W-2")
		w.keep(0, "check", "trips")
	}

	// git has originals already: not the rules are to blame, and the line that takes them out leaves these as they are
	w = newWorld(t)
	w.checkout("trips")
	w.write("trips/.keep/.gitignore", string(own)+mine)
	w.git(w.p("trips"), "add", "-f", ".keep")
	_, said = w.keep(1, "check", "trips")
	w.hasNot(said, "was changed")
	before = w.state()
	w.runs(w.after(said, "copy them first. "))
	w.onlyLists("trips")
	w.keep(0, "check", "trips")
	if now, _ := os.ReadFile(w.p("trips/.keep/.gitignore")); string(now) != string(own)+mine {
		t.Fatalf("the rules for git are now:\n%s", now)
	}
}

// Rules that let originals in are written anew, as put and check say when they send there, and the answer names every line that is gone.
func TestRulesForGitThatLetOriginalsInAreWrittenAnew(t *testing.T) { // INV-2, INV-15
	w := newWorld(t)
	w.checkout("trips")
	const rules = "trips/.keep/.gitignore"
	own, err := os.ReadFile(w.p(rules))
	if err != nil {
		t.Fatal(err)
	}
	const none = "No line that was added by hand is gone with it"
	again := func(gone string) {
		t.Helper()
		f := w.write("in/b.txt", fmt.Sprint(gone, len(w.state()), "\n"))
		_, said := w.keep(1, "put", f, "--under", "trips:W-2")
		line := w.after(said, "is gone then, so copy that first: ")
		before := w.state()
		said = w.runs(line)
		w.has(said, "trips: note: "+w.p(rules)+" did not keep the originals out of git, or git could not say so here. It was written anew, as keep has it. "+gone+"\n")
		w.only(before, "other "+rules)
		if now, _ := os.ReadFile(w.p(rules)); string(now) != string(own) {
			t.Fatalf("the rules for git are now:\n%s", now)
		}
		w.keep(0, "put", f, "--under", "trips:W-2")
		w.keep(0, "check", "trips")
	}
	for text, gone := range map[string]string{
		"": none,
		strings.Replace(string(own), "*\n", "", 1):            none, // the line that leaves all out
		string(own) + "# mine\r\n\n!/arrivals/**\n!/INDEX.md": `What was added to it by hand is gone: "# mine", "!/arrivals/**", "!/INDEX.md"`,
		string(own) + "!record.json\n":                        `What was added to it by hand is gone: "!record.json"`,
	} {
		w.write(rules, text)
		again(gone)
	}
	w.write(rules, string(own)+"!*/\n!*.mov\n") // the folder files is let in, and of what is in it only one kind
	w.has(w.runs("cd "+store.ShellWord(w.p("trips"))+" && keep declare --here"), `is gone: "!*/", "!*.mov"`)
	if os.Geteuid() != 0 {
		w.write(rules, string(own))
		if err := os.Chmod(w.p(rules), 0); err != nil {
			t.Fatal(err)
		}
		again("What stood in it could not be read")
	}

	// a line that lets in one arrival, or a list of names, is named, and nothing is written over
	w.write(rules, string(own)+"!/arrivals/"+w.arrivalOf("", 1)+"/**\n!saw.txt\n")
	before := w.state()
	_, said := w.keep(1, "check", "trips")
	w.has(said, "a line that was added to "+w.p(rules)+" by hand lets them into git: take it out")
	_, said = w.keep(1, "put", "trips", "--nothing", "--saw", w.write("in/names", "W-1/x\nW-9/y\n"))
	w.has(said, "a line that was added to "+w.p(rules)+" by hand lets them into git: take it out")
	w.Chdir(w.p("trips"))
	_, said = w.keep(0, "declare", "--here")
	w.hasNot(said, "note: "+w.p(""))
	w.only(before, "new in/names")

	// a first put writes them anew too, where there is no repository yet that could refuse it
	w = newWorld(t)
	w.largeAt("disk/at")
	w.write("one/trips/.keep/.gitignore", "!*\n")
	w.write("one/cfg/sources.yaml", "{}\n")
	_, said = w.keep(0, "put", w.write("in/b.txt", "b\n"), "--under", "trips:W-2")
	w.has(said, `What was added to it by hand is gone: "!*"`)

	// where git cannot be asked, only keep's own rules count for a put, and so they do for declare
	w = newWorld(t)
	w.apart()
	w.away(true)
	w.write(rules, string(own)+"!/INDEX.md\n")
	_, said = w.keep(1, "add", "trips:W-2", "--name", "c.txt", "--", "echo", "c")
	w.has(said, " keep the originals out of git. Nothing was run. "+w.p(rules)+" was changed. ")
	if !strings.HasSuffix(said, " && keep declare --here\n") {
		t.Fatal(said)
	}
	again(`What was added to it by hand is gone: "!/INDEX.md"`)
	w.remove(rules)
	if err := os.Symlink(w.write("in/rules", string(own)), w.p(rules)); err != nil { // git follows no link there
		t.Fatal(err)
	}
	again(none)
	if b, _ := os.ReadFile(w.p("in/rules")); string(b) != string(own) {
		t.Fatalf("what the link led to is now:\n%s", b)
	}
	if left, _ := os.ReadDir(w.p("tmp")); len(left) > 0 {
		t.Fatal("left in the folder for temporary files:", left)
	}
}

// What stands under the name README.md is left as it is, also when it cannot be read: it is written once.
func TestAReadmeThatIsThereIsNotWrittenAgain(t *testing.T) { // INV-2
	if os.Geteuid() == 0 {
		t.Skip("whoever runs this may read every file")
	}
	w := newWorld(t)
	w.checkout("trips")
	w.write("trips/.keep/README.md", "what somebody wrote about this folder, made up\n")
	if err := os.Chmod(w.p("trips/.keep/README.md"), 0); err != nil {
		t.Fatal(err)
	}
	before := w.state()
	w.keep(0, "declare", "--here")
	w.only(before)
	if err := os.Chmod(w.p("trips/.keep/README.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(w.p("trips/.keep/README.md")); string(b) != "what somebody wrote about this folder, made up\n" {
		t.Fatalf("%q", b)
	}
}

// builtAs is a name under which keep builds what it then moves into place.
var builtAs = regexp.MustCompile(`(^for-|\.)[0-9a-f]{16}$`)

// Beside the list of sources and in the folder of what keep remembers, FILE.new can be somebody's too.
func TestKeepsOwnFilesAreWrittenAgainWithoutRemovingAnother(t *testing.T) { // INV-2
	w := film(t)
	mine := []string{"cfg/computer.new", "cfg/sources.yaml.new", "cfg/state/read-bank.new"}
	for _, name := range mine {
		w.write(name, "of somebody, made up: "+name+"\n")
	}
	w.keep(0, "check")
	w.write("house/x", "")
	w.Chdir(w.p("house"))
	w.keep(0, "declare", "house", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("in/b.txt", "b\n"), "--under", "house:W-1")
	for _, name := range mine {
		if b, _ := os.ReadFile(w.p(name)); string(b) != "of somebody, made up: "+name+"\n" {
			t.Errorf("%s: %q", name, b)
		}
	}
	for _, folder := range []string{"cfg", "cfg/state", "house/.keep"} { // and nothing that was built is left beside them
		left, err := os.ReadDir(w.p(folder))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range left {
			if builtAs.MatchString(e.Name()) {
				t.Errorf("%s is left in %s", e.Name(), folder)
			}
		}
	}
}

// For a second copy of config.yaml in a .keep, check said to put what it says into config.yaml and to delete it. What an editor
// leaves as config.yaml~ is the text before the last change: whoever did as told had the older rules, and a void line was gone.
func TestACopyOfTheRulesIsNotPutInTheirPlace(t *testing.T) { // INV-14
	w := newWorld(t)
	w.checkout("trips")
	rules, err := os.ReadFile(w.p("trips/.keep/config.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	w.write("trips/.keep/config.yaml~", string(rules)) // as an editor leaves it: the text before
	w.rule("trips", "void:\n  - {arrival: "+w.arrivalOf("", 1)+", why: made up}")
	w.keep(4, "latest", "trips", "W-1/x")
	_, hints := w.keep(1, "check", "trips")
	said := w.after(hints, "not put there by keep: "+w.p("trips/.keep/config.yaml~")+". ")
	for _, no := range []string{"put what it says into", "delete", "> ", "cp ", "mv "} {
		if strings.Contains(said, no) {
			t.Fatalf("%q in: %s", no, said)
		}
	}
	line := w.after(said, "What differs: ")
	before := w.state()
	out, code := w.asPrinted(line)
	if code != 1 || !strings.Contains(out, "void:") { // diff says that they differ, and by what
		t.Fatal(code, out)
	}
	w.only(before)
	// as it says: there is nothing that only the copy has, and the copy goes out of .keep
	if err := os.Rename(w.p("trips/.keep/config.yaml~"), w.p("config.yaml~")); err != nil {
		t.Fatal(err)
	}
	w.keep(0, "check", "trips")
	w.keep(4, "latest", "trips", "W-1/x") // still void
}

// For a note in a .keep, check said to move it out, for example into the folder around it. A project often has a file of that very
// name there, such as TODO.md, and mv wrote over it.
func TestMovingANoteOutOfAProjectWritesOverNothing(t *testing.T) { // INV-14
	w := newWorld(t)
	w.checkout("trips")
	w.write("trips/TODO.md", "what the project has to do, made up\n")
	w.write("trips/.keep/TODO.md", "a note about the .keep, made up\n")
	w.write("trips/.keep/notes of mine.txt", "more notes, made up\n")
	w.write("trips/.keep/late.txt", "a third note, made up\n")
	_, hints := w.keep(1, "check", "trips")
	said := w.after(hints, "not put there by keep: "+w.p("trips/.keep/TODO.md")+". ")
	w.has(said, "Not into the folder around it as it is called: "+w.p("trips/TODO.md")+" is there, and mv would write over it")
	if strings.Contains(said, "mv -n") {
		t.Fatal(said)
	}
	before := w.state()
	w.runs(w.after(w.after(hints, "not put there by keep: "+w.p("trips/.keep/notes of mine.txt")+". "), "where nothing is called so: "))
	w.only(before, "gone trips/.keep/notes of mine.txt", "new trips/notes of mine.txt")
	// somebody takes the name between the answer and the line: nothing is written over then either
	line := w.after(w.after(hints, "not put there by keep: "+w.p("trips/.keep/late.txt")+". "), "where nothing is called so: ")
	w.write("trips/late.txt", "of the project, made up\n")
	before = w.state()
	w.asPrinted(line)
	w.only(before)
	out, _ := w.keep(1, "check", "trips")
	w.has(out, "something in its folder was not put there by keep: 2")
}

// For arrivals in the .keep of a linked work tree, check said to store their files again into the project and then to delete the
// folder. What is stored again has a record of now: when the file was read and where it is from stood only in the one that was
// deleted. Now it says to move the folder to a place that stays, and prints no line that removes anything.
func TestArrivalsOfAWorkTreeAreNotSaidToBeDeleted(t *testing.T) { // INV-35
	w := newWorld(t)
	w.checkout("trips")
	w.git(w.p("trips"), "add", ".")
	w.git(w.p("trips"), "commit", "-qm", "y")
	w.git(w.p("trips"), "worktree", "add", "-qb", "W-2", w.p("wt"))
	n := w.arrivalOf("", 2)
	last, err := os.ReadFile(w.p("trips/.keep/.last-" + n[:4]))
	if err != nil {
		t.Fatal(err)
	}
	w.keep(0, "put", w.write("in/page.txt", "a page, made up\n"), "--under", "trips:W-3", "--note", "from=https://example.org/made-up-page", "--taken", "2026-12-01T10:00:00Z")
	if err := os.MkdirAll(w.p("wt/.keep/arrivals"), 0o700); err != nil { // as an earlier keep stored there
		t.Fatal(err)
	}
	if err := os.Rename(w.p("trips/.keep/arrivals/"+n), w.p("wt/.keep/arrivals/"+n)); err != nil {
		t.Fatal(err)
	}
	w.write("trips/.keep/.last-"+n[:4], string(last)) // the project never had it
	w.write("cfg/sources.yaml", "trips: "+w.p("trips/.keep")+"\nlook-in: ["+w.p("")+"]\n")
	out, hints := w.keep(1, "check")
	w.has(out, "wt/.keep is in a linked git work tree and holds arrivals, which nobody checks and git worktree remove deletes: 1")
	said := w.after(hints, "before that work tree is removed, ")
	w.has(said, "/wt/.keep/arrivals to a place outside of it that stays, and keep it: ")
	for _, no := range []string{"delete", "rm ", "keep put ", "keep add "} {
		if strings.Contains(said, no) {
			t.Fatalf("%q in: %s", no, said)
		}
	}
	// as it says
	before := w.state()
	if err := os.Rename(w.p("wt/.keep/arrivals"), w.p("stays")); err != nil {
		t.Fatal(err)
	}
	w.git(w.p("trips"), "worktree", "remove", "--force", w.p("wt"))
	record, err := os.ReadFile(w.p("stays/" + n + "/record.json"))
	if err != nil {
		t.Fatal(err)
	}
	w.says(string(record), `"taken": "2026-12-01T10:00:00Z"`, `"from": "https://example.org/made-up-page"`)
	for name, was := range before {
		if at, ok := strings.CutPrefix(name, "wt/.keep/arrivals/"); ok && w.state()["stays/"+at] != was {
			t.Errorf("%s is not as it was", name)
		}
	}
	w.keep(0, "check")
}

// A rules file in which every line has a # before it holds no rule, and it is not empty: somebody wrote it, and a line drafted in it
// stands nowhere else. No command says of it what it says of an empty one, and none prints a line that writes over it: not check,
// not put, not add, not latest, not declare; for the source.yaml of a source as for the config.yaml of a project.
func TestARulesFileOfCommentsIsNotWrittenOver(t *testing.T) { // INV-14
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	w.keep(0, "put", "work", f)
	w.checkout("trips")
	for file, c := range map[string]struct {
		name  string
		calls [][]string // what is asked, and the exit code of each
		codes []int
	}{
		"root/work/source.yaml": {"work", [][]string{{"put", "work", f}, {"add", "W-1", "--source", "work", f}, {"latest", "work"}, {"check", "work"}, {"check"},
			{"declare", "work", "--kind", "files", "--what", "x", "--who", "me", "--every", "none"}}, []int{4, 4, 4, 4, 4, 1}},
		"trips/.keep/config.yaml": {"trips", [][]string{{"put", f, "--under", "trips:W-2"}, {"add", "trips:W-2", f}, {"latest", "trips"}, {"check", "trips"}, {"check"},
			{"declare", "--here"}, {"declare", "trips", "--here", "--what", "x", "--who", "me"}}, []int{4, 4, 4, 4, 4, 1, 1}},
	} {
		was, err := os.ReadFile(w.p(file))
		if err != nil {
			t.Fatal(err)
		}
		off := "# " + strings.ReplaceAll(strings.TrimSuffix(string(was), "\n"), "\n", "\n# ") + "\n# void:\n#   - {arrival: 1, why: drafted by hand, made up}\n"
		w.write(file, off)
		for _, at := range []string{"in", "trips"} {
			w.Chdir(w.p(at))
			before := w.state()
			for i, args := range c.calls {
				if slices.Contains(args, "--here") && at == "in" { // there it would be another project
					continue
				}
				out, said := w.keep(c.codes[i], args...)
				if all := out + said; !strings.Contains(all, " is declared already. Nothing was changed. Its declaration is edited by hand") { // of a source
					w.has(all, filepath.Base(file)+" has nothing in it but comments ("+fmt.Sprint(len(off))+" bytes)")
				}
				for _, line := range printed(out + said) {
					t.Errorf("keep %s prints a line: %s", strings.Join(args, " "), line)
					w.asPrinted(line)
				}
				for _, writes := range []string{"jq ", "checkout", " > ", "from a copy"} {
					w.hasNot(out+said, writes)
				}
			}
			w.only(before)
		}
		w.write(file, string(was))
		w.Chdir(w.p("in"))
		w.keep(0, "check", c.name)
	}
}

// commitAt commits what has changed in a project at a time that is given: the clock of git is the real one otherwise.
func (w *world) commitAt(name, when string) {
	w.Helper()
	c := exec.Command("git", "-C", w.p(name), "-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false", "commit", "-qam", "at "+when)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_COMMITTER_DATE="+when, "GIT_AUTHOR_DATE="+when)
	if out, err := c.CombinedOutput(); err != nil {
		w.Fatal(err, string(out))
	}
}

// When git and a record both have the text of rules that are gone, the newer comes first and the other is "only if that does not
// work". Which is newer was asked by the minute: a commit and a put of one minute, the common case, had the commit first whatever
// the order, and whoever ran the first line had lost the void line that was written between the two.
func TestOfTwoTextsOfOneMinuteTheLaterComesFirst(t *testing.T) { // INV-5
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq")
	}
	w := newWorld(t)
	w.checkout("trips")
	config := "trips/.keep/config.yaml"
	n := w.arrivalOf("", 1)
	for i, c := range []struct{ commit, put, first string }{
		{"2026-12-26T20:00:10Z", "2026-12-26T20:00:40Z", "jq -j "},  // committed, a line written, stored: the record has the line
		{"2026-12-26T20:01:40Z", "2026-12-26T20:01:10Z", "git -C "}, // stored, a line written, committed: git has it
		{"2026-12-26T20:02:30Z", "2026-12-26T20:02:30Z", "jq -j "},  // in one second nobody can say: the record, which is of keep
	} {
		line := fmt.Sprintf("void:\n  - {arrival: %s, why: made up %d}\n", n, i)
		first, second := func() { w.commitAt("trips", c.commit) }, func() {
			w.clock(c.put)
			w.keep(0, "add", "trips:W-1", w.write(fmt.Sprintf("in/%d.txt", i), c.put))
		}
		if c.put < c.commit {
			first, second = second, first
		}
		w.rewrite(config, "who: me", "who: me "+fmt.Sprint(i)) // each of the two gets a text of its own
		first()
		was, err := os.ReadFile(w.p(config))
		if err != nil {
			t.Fatal(err)
		}
		newest := string(was) + line
		w.write(config, newest) // written by hand between the two
		second()
		w.remove(config)
		out, said := w.keep(4, "check", "trips")
		_, lines, _ := strings.Cut(out+said, "trips: to have ")
		one, two, found := strings.Cut(lines, "trips: or, only if that does not work, to have ")
		if !found || !strings.Contains(one, ": "+c.first) || strings.Contains(two, ": "+c.first) {
			t.Fatalf("commit %s, put %s:\n%s%s", c.commit, c.put, out, said)
		}
		before := w.state()
		w.runs(c.first + w.after(one, ": "+c.first))
		if c.first == "git -C " {
			w.only(before, "new "+config, "other trips/.git/index") // git notes what it checked out
		} else {
			w.only(before, "new "+config)
		}
		if now, _ := os.ReadFile(w.p(config)); string(now) != newest && c.commit != c.put {
			t.Fatalf("commit %s, put %s: the first line gives\n%s\nand the newest text was\n%s", c.commit, c.put, now, newest)
		}
		w.write(config, strings.Replace(string(was), "who: me "+fmt.Sprint(i), "who: me", 1)) // the next round begins without the line
		w.keep(0, "check", "trips")
	}
}

// A put into a folder for large files that belongs to another source says to give the project a folder of its own. It said nothing
// of the large files that the project has in the old one; with at: changed, check said that they are missing and gave the line that
// makes the links again, and that line pointed the one link that still led to the file at a place where nothing is.
func TestALinkIsNotPointedAtAPlaceWhereNothingIs(t *testing.T) { // INV-2
	w := newWorld(t)
	n := w.largeAt("disk/shared")
	file := "arrivals/" + n + "/files/W-1/film.mov"
	w.write("disk/shared/source", "other\n") // the folder turns out to be of another source
	_, said := w.keep(1, "put", w.write("one/in/film2.mov", strings.Repeat("9876543210", 100_001)), "--under", "trips:W-2")
	w.has(said, w.p("disk/shared")+" belongs to the source other; give trips a folder of its own: at, under large:, in "+w.p("one/trips/.keep/config.yaml")+
		". trips has large files below "+w.p("disk/shared/arrivals")+": 1. Copy each to the same place below the arrivals/ of the new folder, file by file and not a folder as a whole")
	// the first half of what it says, and not yet the second
	w.write("disk/own/x", "")
	w.rewrite("one/trips/.keep/config.yaml", w.p("disk/shared")+"}", w.p("disk/own")+"}")
	out, hints := w.keep(1, "check", "trips")
	w.has(out, "trips: arrival "+n+": files missing: 1")
	w.hasNot(out+hints, "this makes them again")
	w.has(hints, "large files that are not below "+w.p("disk/own")+", where at: says, and are still below "+w.p("disk/shared")+", where their links lead: 1. Copy each to the same place below "+
		w.p("disk/own/arrivals")+", or write the at: of before back into "+w.p("one/trips/.keep/config.yaml"))
	before := w.state()
	w.runs("cd " + store.ShellWord(w.p("one/trips")) + " && keep declare --here") // the line that check gave here before
	w.only(before)
	if to, _ := os.Readlink(w.p("one/trips/.keep/" + file)); to != w.p("disk/shared/"+file) {
		t.Fatalf("the link leads to %s", to)
	}
	// the second half: each file to the same place below the new folder
	b, err := os.ReadFile(w.p("disk/shared/" + file))
	if err != nil {
		t.Fatal(err)
	}
	w.write("disk/own/"+file, string(b))
	_, notes := w.keep(0, "check", "trips")
	line := w.after(notes, "links to large files that lead elsewhere than the rules say: 1; this makes them again: ")
	before = w.state()
	w.runs(line)
	w.only(before, "other one/trips/.keep/"+file)
	if to, _ := os.Readlink(w.p("one/trips/.keep/" + file)); to != w.p("disk/own/"+file) {
		t.Fatalf("the link leads to %s", to)
	}
	out, notes = w.keep(0, "check", "trips")
	w.hasNot(out+notes, "links")
	w.keep(0, "put", w.p("one/in/film2.mov"), "--under", "trips:W-2") // and the put that was refused
	if b, _ := os.ReadFile(w.p("disk/own/source")); string(b) != "trips\n" {
		t.Fatalf("%q", b)
	}
}

// For large files of which no rule says where they are, check said: on a computer that does not have them, say large: none in the
// list of sources. Written into the list as said, that declares a source called large. It gives the whole line now, and the line
// that it takes the place of.
func TestTheLineForAComputerWithoutTheLargeFilesIsWhole(t *testing.T) { // INV-14
	for _, folder := range []string{"one", "one's: # [disk] {a, b}"} { // the second has to be quoted in a list
		t.Run(folder, func(t *testing.T) {
			w := newWorld(t)
			w.computer(folder)
			w.write("disk/at/x", "")
			w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
			config, list := folder+"/trips/.keep/config.yaml", folder+"/cfg/sources.yaml"
			rules, err := os.ReadFile(w.p(config))
			if err != nil {
				t.Fatal(err)
			}
			w.write(config, string(rules)+"large: {over: 1MB, at: "+w.p("disk/at")+"}\n")
			w.keep(0, "put", w.write("in/film.mov", strings.Repeat("0123456789", 100_001)), "--under", "trips:W-1")
			w.write(config, string(rules)) // this computer does not have the disk: the line is taken out here
			out, hints := w.keep(1, "check", "trips")
			w.has(out, "files were stored outside of the project: 1, and there is no large: line in config.yaml that says where")
			line := w.after(hints, "on a computer that does not have them, write this in "+w.p(list)+" in place of the line trips:   ")
			had, err := os.ReadFile(w.p(list))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(had), "\n")
			at := slices.IndexFunc(lines, func(l string) bool { return strings.HasPrefix(l, "trips:") })
			if at < 0 {
				t.Fatalf("no line trips: in\n%s", had)
			}
			lines[at] = line
			before := w.state()
			w.write(list, strings.Join(lines, "\n"))
			w.only(before, "other "+list)
			out, _ = w.keep(0, "check")
			w.has(out, "trips: not read: 1 files (on a disk of another computer); the rest is ok")
			out, _ = w.keep(0, "ls")
			if strings.Contains(out, "large") || strings.Count(out, "\n") != 2 { // the heading, and trips
				t.Fatalf("the sources are now:\n%s", out)
			}
		})
	}
}

// filled gives a printed line with what is to be handed over in the place of FILE, and fails when the sentence goes on right
// behind a word of the line: whoever copies up to the next blank would take the full stop or the comma along.
func (w *world) filled(said, begins, file string) string {
	w.Helper()
	line := begins + w.after(said, begins)
	line, rest, ok := strings.Cut(line, " FILE")
	if !ok || rest != "" && !strings.HasPrefix(rest, ". ") && rest != "." {
		w.Fatalf("no FILE at the end of the line in:\n%s", said)
	}
	for _, word := range strings.Fields(line) {
		if word != "." && (strings.HasSuffix(word, ".") || strings.HasSuffix(word, ",")) { // --under . is the top
			w.Fatalf("%q in the line: %s", word, line)
		}
	}
	return line + " " + store.ShellWord(file)
}

// Where the name of a kept file was given as a folder, the answer ended a sentence with the flag for the name: "with --name a.txt.
// If it has". Copied up to the next blank, that stored a second file, a.txt., beside the one it was to be a new version of. The
// same where a folder of a source has moved into a project: "say --under trips:W-1 --name c.txt. Nothing was stored."
func TestTheNameInALineToCopyHasNoFullStopBehindIt(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.write("in/lab/W-1/c.txt", "c\n")
	w.write("in/top.txt", "top\n")
	w.keep(0, "put", "work", w.p("in/lab"), w.p("in/top.txt"))
	w.checkout("trips")
	w.rule("trips", "was: [work/lab]")
	w.Chdir(w.p("."))
	w.keep(0, "add", "trips:T-1", w.write("in/a.txt", "a\n"))
	newer := w.write("in/newer.txt", "newer\n")
	n := 2 // arrivals of trips so far
	for _, c := range []struct {
		code   int
		args   []string // what is asked, with the name of a file where a folder goes
		begins string
		has    string // what there is a new version of then
		source string
	}{
		{2, []string{"add", "trips:T-1/a.txt", newer}, "keep add trips:T-1 --name a.txt", "T-1/a.txt", "trips"},
		{2, []string{"put", newer, "--under", "trips:T-1/a.txt"}, "keep put --under trips:T-1 --name a.txt", "T-1/a.txt", "trips"},
		{2, []string{"put", "work", newer, "--under", "top.txt"}, "keep put work --name top.txt", "top.txt", "work"},
		{2, []string{"add", "top.txt", newer, "--source", "work"}, "keep add . --source work --name top.txt", "top.txt", "work"},
		{1, []string{"put", "work", newer, "--name", "lab/W-1/c.txt"}, "keep put --under trips:W-1 --name c.txt", "W-1/c.txt", "trips"},
		{1, []string{"add", "lab/w-1", newer, "--source", "work", "--name", "c.txt"}, "keep add trips:W-1 --name c.txt", "W-1/c.txt", "trips"}, // a task in other capitals
	} {
		w.write("in/newer.txt", fmt.Sprintln("newer", c.args))
		before := w.state()
		_, said := w.keep(c.code, c.args...)
		w.has(said, "Nothing was stored")
		w.only(before)
		out := w.runs(w.filled(said, c.begins, newer))
		w.has(out, "keep:"+c.source+"/"+c.has+" sha256:")
		if c.source == "trips" {
			n++
			w.only(before, "new trips/.keep/arrivals/"+w.arrivalOf("", n)+"/", "other trips/.keep/.last-"+w.arrivalOf("", n)[:4]) // one arrival
		}
		list := []string{"latest", c.source}
		if path.Dir(c.has) != "." {
			list = append(list, path.Dir(c.has)+"/")
		}
		listed, _ := w.keep(0, list...)
		for _, l := range strings.Split(strings.TrimSpace(listed), "\n") { // no second file beside it
			if strings.Contains(l, path.Base(c.has)) && !strings.Contains(l, c.has+" ") && !strings.HasSuffix(l, c.has) {
				t.Errorf("%v: %s has\n%s", c.args, c.source, listed)
			}
		}
		if text, _ := w.keep(0, "latest", c.source, c.has); text != fmt.Sprintln("newer", c.args) {
			t.Errorf("%v: the newest %s is %q", c.args, c.has, text)
		}
	}
}

// The same behind a command that ended its sentence: "Mend that first: keep check bank. Nothing was stored.", and for a source whose
// declaration is gone "What to do: keep check bank. Nothing was stored." Nothing stands behind it now, also where a command had run and
// the lines for its output come after it.
func TestTheLineThatIsToBeDoneFirstEndsTheAnswer(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	text := w.write("in/a.txt", strings.Repeat("made up\n", 200))
	w.keep(0, "put", "work", text)
	w.edit("work", "void:\n  - {arrival: 1, why: a, b: c}\n") // rules that nobody can read
	w.checkout("trips")

	_, said := w.keep(4, "put", text, "--under", "trips:W-1")
	line := w.after(said, "which cannot be read, so nobody can say whether it may leave this computer: ")
	_, line, _ = strings.Cut(line, ". Nothing was stored. Mend that first: ")
	if line != "keep check work" || !strings.HasSuffix(said, line+"\n") {
		t.Fatal(said)
	}
	out, code := w.asPrinted(line)
	if w.has(out, "work: source.yaml: "); code != 4 {
		t.Fatalf("exit %d: %s", code, out)
	}

	_, said = w.keep(4, "add", "trips:W-1", "--name", "b.txt", "--", "cat", text)
	if ran, _, _ := strings.Cut(said, "\n  Mend that first: keep check work\n  when that is mended: "); strings.Count(ran, "Nothing was stored. What it printed is set aside in ") != 1 || len(ran) == len(said) {
		t.Fatal(said)
	}
	w.rewrite("root/work/source.yaml", "why: a, b: c", `why: "a, b: c"`)
	w.runs(strings.TrimSpace(w.after(said, "when that is mended: ")))
	w.runs(strings.TrimSpace(w.after(said, "and in the end: ")))
	if left, _ := os.ReadDir(w.p("tmp")); len(left) > 0 {
		t.Fatal("something is left:", left)
	}

	w.remove("root/work/source.yaml")
	for _, args := range [][]string{{"put", "work", text}, {"add", ".", text, "--source", "work"}} {
		if _, said = w.keep(4, args...); !strings.HasSuffix(said, "work: its folder or its declaration is gone. Nothing was stored. What to do: keep check work\n") {
			t.Fatal(said)
		}
	}
}

// SECURITY.md says how a login that was stored is taken out by hand: a void line, then delete the folder files of the arrival. In
// a project with large files that deleted a link, the login stayed below at, check said ok, and its note gave the line that made
// the link to it again. The steps name both places now, and no link of a void arrival is offered or made.
func TestTakingALoginOutOfAProjectWithLargeFiles(t *testing.T) { // INV-17
	steps, err := os.ReadFile("../../SECURITY.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, says := range []string{"which for a project is its `.keep/config.yaml`", "In a project with a `large:` line, delete the folder `files` in\n   `AT/arrivals/NUMBER` as well",
		"let the scanner read the folder `at` of that line too", "`keep declare --here` makes no link to it again"} {
		if !strings.Contains(string(steps), says) {
			t.Errorf("SECURITY.md does not say: %s", says)
		}
	}
	const login = "token=made-up-example-login-0000\n"
	holds := func(w *world) (where []string) { // every file of the world that has the login in it
		for name := range w.state() {
			if b, err := os.ReadFile(w.p(name)); err == nil && strings.Contains(string(b), login) && !strings.HasPrefix(name, "one/in/") {
				if i, err := os.Lstat(w.p(name)); err == nil && i.Mode().IsRegular() {
					where = append(where, name)
				}
			}
		}
		return where
	}
	for _, whole := range []bool{false, true} { // step 4 as it was written before, and as it is now
		w := newWorld(t)
		w.computer("one")
		w.write("disk/at/x", "")
		w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
		w.rule("one/trips", "large: {over: 1MB, at: "+w.p("disk/at")+"}")
		w.keep(0, "put", w.write("one/in/dump.txt", login+strings.Repeat("0123456789", 100_001)), "--under", "trips:W-1")
		n := w.arrivalOf("one", 1)
		if at := holds(w); len(at) != 1 || at[0] != "disk/at/arrivals/"+n+"/files/W-1/dump.txt" {
			t.Fatal(at)
		}
		w.rule("one/trips", "void:\n  - {arrival: "+n+", why: held a login}") // step 3
		w.remove("one/trips/.keep/arrivals/" + n + "/files")                  // step 4, in the project
		if whole {
			w.remove("disk/at/arrivals/" + n + "/files") // and below at
		}
		before := w.state()
		out, notes := w.keep(0, "check", "trips") // step 5
		w.hasNot(out+notes, "makes them again")
		w.hasNot(out+notes, "links")
		if len(printed(out+notes)) > 0 {
			t.Fatal(out, notes)
		}
		w.runs("cd " + store.ShellWord(w.p("one/trips")) + " && keep declare --here") // the line that the note gave before
		w.only(before)
		if at := holds(w); whole != (len(at) == 0) {
			t.Fatalf("with both folders deleted: %v; the login is in %v", whole, at)
		}
		if whole {
			w.has(notes, "arrival "+n+" is void, and its files are no longer what was stored")
		}
	}
}

// Stored under a task that the tracker does not have, add says: void the arrival, and store it again under the right one. What a
// command printed cannot be stored again: run a second time, it prints another answer. The note gives the line that stores the
// bytes that are kept, with when they were read and the notes of then; the same for what came by standard input.
func TestWhatACommandPrintedIsStoredAgainFromWhatIsKept(t *testing.T) { // INV-33
	w := newWorld(t)
	w.checkout("trips")
	w.write("trips/.work/items/T-1.yaml", "status: active\n")
	w.write("counter", "1\n")
	w.Chdir(w.p("."))
	const first = "made-up ticket 1\n"
	w.clock("2026-12-20T08:00:00Z")
	out, said := w.keep(0, "add", "trips:T-9", "--name", "n.txt", "--from", "https://example.org/made-up's page", "--by", "me", "--note", "why=it's a test",
		"--", "sh", "-c", `n=$(cat counter); echo "made-up ticket $n"; echo $((n+1)) > counter`)
	w.has(out, "keep:trips/T-9/n.txt sha256:")
	wrong := w.arrivalOf("", 2)
	w.has(said, "trips has no T-9 in .work. If another task is meant: void arrival "+wrong+" in ")
	w.clock("2026-12-26T20:00:00Z") // days later
	for i, c := range []struct{ line, name string }{
		{w.after(said, "From what is kept, and nothing runs again, with the task in the place of TASK: "), "n.txt"},
		{"", "p.txt"}, // what came by standard input
	} {
		if c.line == "" {
			_, said = w.piped(0, "piped, made up\n", "add", "trips:T-9", "--name", c.name, "-")
			c.line = w.after(said, "From what is kept, and nothing runs again, with the task in the place of TASK: ")
			wrong = w.arrivalOf("", 4)
		}
		if strings.Count(c.line, "trips:TASK") != 1 || !strings.HasSuffix(c.line, " -") {
			t.Fatal(c.line)
		}
		was, _ := w.keep(0, "latest", "trips", "T-9/"+c.name)
		before := w.state()
		w.runs(strings.Replace(c.line, "trips:TASK", "trips:T-1", 1))
		n := w.arrivalOf("", 3+2*i)
		w.only(before, "new trips/.keep/arrivals/"+n+"/", "other trips/.keep/.last-"+n[:4]) // one arrival, and the counter is as it was
		if now, _ := w.keep(0, "latest", "trips", "T-1/"+c.name); now != was || i == 0 && now != first {
			t.Fatalf("stored under the right task: %q, and it was %q", now, was)
		}
		var old, moved struct {
			Taken string
			By    string
			Notes map[string]string
		}
		for file, to := range map[string]any{wrong: &old, n: &moved} {
			b, err := os.ReadFile(w.p("trips/.keep/arrivals/" + file + "/record.json"))
			if err != nil || json.Unmarshal(b, to) != nil {
				t.Fatal(err, string(b))
			}
		}
		if moved.Taken != old.Taken || moved.By != old.By || !maps.Equal(moved.Notes, old.Notes) {
			t.Errorf("the record says %+v, and the one before %+v", moved, old)
		}
		// and then the void line, as it says
		w.rule("trips", "void:\n  - {arrival: "+wrong+", why: wrong task}")
		w.keep(0, "check", "trips")
		if now, _ := w.keep(0, "latest", "trips", "T-1/"+c.name); now != was {
			t.Fatalf("after the void line: %q", now)
		}
		w.keep(4, "latest", "trips", "T-9/"+c.name)
		rules, _ := os.ReadFile(w.p("trips/.keep/config.yaml"))
		w.write("trips/.keep/config.yaml", strings.Replace(string(rules), "void:\n  - {arrival: "+wrong+", why: wrong task}\n", "", 1)) // one void: for the next
	}
	if b, _ := os.ReadFile(w.p("counter")); string(b) != "2\n" {
		t.Fatalf("the command ran again: counter is %q", b)
	}
	// a command that failed is to be run again, and a file is there to be handed over again: no line for those
	for _, args := range [][]string{{"add", "trips:T-9", "--name", "f.txt", "--", "sh", "-c", "echo x; exit 4"}, {"add", "trips:T-9", w.write("in/file.txt", "a file\n")}} {
		code := 0
		if args[len(args)-1] == "echo x; exit 4" {
			code = exitMarked
		}
		_, said = w.keep(code, args...)
		w.has(said, ", and store it again under the right one\n")
		w.hasNot(said, "From what is kept")
		w.hasNot(said, " | keep add ")
	}
}

// The line that stores the same bytes under the right task named only the end of their name: two answers from two folders below the
// wrong task, jan/page.txt and feb/page.txt, became two versions of one page.txt, and latest gave the second for both.
func TestTheLineForTheRightTaskKeepsTheWholeName(t *testing.T) { // INV-3, INV-33
	w := newWorld(t)
	w.checkout("trips")
	w.write("trips/.work/items/T-1.yaml", "status: active\n")
	w.Chdir(w.p("."))
	want := map[string]string{}
	for _, c := range []struct{ to, name, right string }{
		{"trips:T-9", "jan/page.txt", "T-1/jan/page.txt"},
		{"trips:T-9", "feb/page.txt", "T-1/feb/page.txt"},
		{"trips:T-9/sub", "page.txt", "T-1/sub/page.txt"},
		{"trips:T-9-what-it-was-called", "two words/it's.txt", "T-1/two words/it's.txt"},
		{"trips:T-9", "-", "T-1/-"},
	} {
		answer := "the made-up answer of " + c.right + "\n"
		_, said := w.keep(0, "add", c.to, "--name="+c.name, "--", "echo", strings.TrimSpace(answer))
		w.hasNot(w.runs(strings.Replace(w.after(said, "with the task in the place of TASK: "), "trips:TASK", "trips:T-1", 1)), "new versions")
		want[c.right] = answer
	}
	// what somebody kept as the output of a failed command stays that, and is no answer under the right task either
	_, said := w.piped(0, "made up, and no answer\n", "add", "trips:failed/T-9", "--name", "log/page.txt", "-")
	w.runs(strings.Replace(w.after(said, "with the task in the place of TASK: "), "/TASK", "/T-1", 1))
	want["failed/T-1/log/page.txt"] = "made up, and no answer\n"

	for name, answer := range want {
		if now, _ := w.keep(0, "latest", "trips", name); now != answer {
			t.Errorf("%s holds %q", name, now)
		}
	}
	w.keep(4, "latest", "trips", "T-1/log/page.txt")
	w.keep(4, "latest", "trips", "T-1/page.txt")
}

// After a command that failed, add says how to read what it printed: keep latest and the citation in quotes. A name with a ' in
// it ended the quotes early, and the shell waited for more.
func TestTheLineThatReadsAFailedOutputTakesAQuoteInItsName(t *testing.T) { // INV-33
	w := newWorld(t)
	w.checkout("trips")
	w.Chdir(w.p("."))
	for _, name := range []string{"it's.txt", "plain.txt", "two words.txt"} {
		_, said := w.keep(exitMarked, "add", "trips:W-1", "--name", name, "--", "sh", "-c", "echo made-up answer of "+store.ShellWord(name)+"; exit 2")
		line := "keep latest " + w.after(said, "Read it: keep latest ")
		before := w.state()
		out := w.runs(line) // as it stands, with the full stop that ends the sentence
		w.has(out, "made-up answer of "+name+"\n")
		w.only(before)
	}
}

// reason is one in plain words, with what a sentence has: a comma, a colon, an apostrophe.
const reason = "the export was cut, the bank said so: it's shrunk"

// The lines for void:, explained: and changed: that check prints had the reason as three dots without quotes. With a reason in
// plain words in their place, one that has a comma or a colon, the rules could not be read any more: every put and check of the
// source ended with exit 4, and a put into another project of the same bytes was refused.
func TestTheLineForAReasonTakesASentence(t *testing.T) { // INV-14
	code, err := os.Getwd() // of this package
	if err != nil {
		t.Fatal(err)
	}
	w := newWorld(t)
	w.papers()
	big := w.write("in/big.txt", strings.Repeat("q", 1000))
	w.keep(0, "put", "work", big)
	w.write("in/big.txt", strings.Repeat("q", 100))
	w.keep(exitMarked, "put", "work", big, w.write("in/only.txt", "only\n")) // less than half of what it was
	rules := "root/work/source.yaml"
	was, err := os.ReadFile(w.p(rules))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"explained", "void"} {
		_, hints := w.keep(1, "check", "work")
		line := "- {arrival: 2, why: " + w.after(hints, "add under explained: in "+w.p(rules)+":  - {arrival: 2, why: ")
		line, _, _ = strings.Cut(line, "}")
		if !strings.HasSuffix(line, `why: "..."`) {
			t.Fatal(line)
		}
		before := w.state()
		w.write(rules, string(was)+key+":\n  "+strings.Replace(line, "...", reason, 1)+"}\n")
		w.only(before, "other "+rules)
		out, _ := w.keep(0, "check", "work")
		w.want(out, "work: ok\n")
		w.keep(0, "put", "work", w.write("in/more-"+key+".txt", key))
		if key == "void" {
			_, said := w.keep(4, "latest", "work", "only.txt") // the reason is read whole
			w.has(said, "arrival 2 has it, which source.yaml calls void: "+reason)
		}
		w.write(rules, string(was)) // the next key begins without the line
	}
	// and none of the lines that keep can print has a reason without quotes
	for _, dir := range []string{"../store", "."} {
		files, err := filepath.Glob(filepath.Join(code, dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatal(err, files)
		}
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for n, l := range strings.Split(string(b), "\n") {
				if at := strings.Index(l, "why: ."); at >= 0 && !strings.HasSuffix(f, "_test.go") {
					t.Errorf("%s:%d prints a line for a reason without quotes: %s", f, n+1, strings.TrimSpace(l[at:min(len(l), at+40)]))
				}
			}
		}
	}
}

// Between the quotes of a reason a double quote ends it, and a backslash makes another character of what follows, or rules that
// cannot be read. docs/format.md and the skill say how the two are written, and a reason written so is read back as it was meant.
func TestAReasonWithAQuoteOrABackslashIsWrittenAsTheDocumentsSay(t *testing.T) { // INV-14
	reasons := map[string]string{ // what is meant, and how it is written
		`the bank said "cut", see C:\new`: `the bank said \"cut\", see C:\\new`, // the example of docs/format.md
		`"`:                               `\"`,
		`see C:\temp\q4`:                  `see C:\\temp\\q4`,
		`it ends with one \`:              `it ends with one \\`,
	}
	code := func(text string) string { return "`" + text + "`" }
	both := []string{code(`\"`) + " for a " + code(`"`), code(`\\`) + " for a " + code(`\`)}
	for file, says := range map[string][]string{
		"../../docs/format.md":       append(both, code(`why: "`+reasons[`the bank said "cut", see C:\new`]+`"`)),
		"../../skills/keep/SKILL.md": both,
	} {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, words := range says {
			if !strings.Contains(string(b), words) {
				t.Errorf("%s does not say %s", file, words)
			}
		}
	}

	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", "a\n"))
	w.keep(0, "put", "work", w.write("in/b.txt", "b\n"))
	rules, err := os.ReadFile(w.p("root/work/source.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	with := func(why string) (said string) { // what keep reads as the reason, or why it cannot
		w.write("root/work/source.yaml", string(rules)+"void:\n  - {arrival: 2, why: \""+why+"\"}\n")
		_, said = w.keep(4, "latest", "work", "b.txt")
		return said
	}
	for meant, written := range reasons {
		is := "arrival 2 has it, which source.yaml calls void: " + meant + ". What it holds: "
		w.has(with(written), is)
		out, _ := w.keep(0, "check", "work")
		w.want(out, "work: ok\n")
		w.hasNot(with(meant), is) // as it is, it is another reason, or the rules cannot be read
	}
}

// For a source that is not declared, put and add give the two lines that declare it. They gave them for any name: Bank, which
// declare refuses, my bank, which the shell takes for two words, look-in, which means something else. And after an add they said
// "then put again".
func TestTheLinesThatDeclareASourceAreOnesThatDeclareTakes(t *testing.T) { // INV-14
	w := newWorld(t)
	w.papers()
	f := w.write("in/s1.txt", "a statement, made up\n")
	for _, name := range []string{"Bank", "my bank", "look-in", "failed", "bank's", "-bank"} {
		for _, args := range [][]string{{"add", "T-1", "--source=" + name, f}, {"put", name, f}} {
			if strings.HasPrefix(name, "-") && args[0] == "put" {
				continue // that is a flag
			}
			before := w.state()
			var o, e strings.Builder
			if code := Execute(args, &o, &e); code == 0 {
				t.Fatalf("%v: stored\n%s%s", args, &o, &e)
			}
			said := o.String() + e.String()
			w.hasNot(said, "keep declare ")
			if !strings.Contains(said, "And there is no file") { // put took the name for a file that was meant
				w.has(said, "no source is called")
				w.has(said, "None can be declared under that name either: ")
			}
			w.only(before)
		}
	}
	for _, args := range [][]string{{"add", "T-1", "--source", "bank", f}, {"put", "bank", f}} {
		_, said := w.keep(4, args...)
		w.has(said, "Declare it once, with your own words for the capitals, then store again:\n")
		w.hasNot(said, "then put again")
		for kind, line := range map[string]string{"files": w.after(said, "\n  keep declare bank --kind files "), "rows": w.after(said, "\n  keep declare bank --kind rows ")} {
			line = "keep declare bank --kind " + kind + " " + line
			for capitals, words := range map[string]string{"WHAT-IT-IS": "'statements, made up'", "WHO-FETCHES-IT": "me", "HOW-OFTEN": "none", "LONGEST-NORMAL-SILENCE": "30h", "FIELDS": "id", "--time FIELD": "--time ts"} {
				line = strings.Replace(line, capitals, words, 1)
			}
			if strings.ToLower(strings.ReplaceAll(line, "'statements, made up'", "")) != strings.ReplaceAll(line, "'statements, made up'", "") {
				t.Fatalf("capitals are left in: %s", line)
			}
			before := w.state()
			w.runs(line)
			w.only(before, "new root/bank/", "other cfg/sources.yaml")
			if kind == "files" {
				w.keep(0, args...) // and then store again
			}
			w.remove("root/bank")
			list, _ := os.ReadFile(w.p("cfg/sources.yaml"))
			w.write("cfg/sources.yaml", strings.Join(slices.DeleteFunc(strings.Split(string(list), "\n"), func(l string) bool { return strings.HasPrefix(l, "bank:") }), "\n"))
		}
	}
}

// For a file that somebody saved into the folder of a source, check said: move it out, or hand it over with keep put if it is to
// be kept. put refuses a file that lies in that folder. It says now: out first, and handed over from where it was moved to.
func TestAFileInTheFolderOfASourceIsHandedOverFromOutside(t *testing.T) { // INV-5
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/s1.txt", "a statement, made up\n"))
	w.write("root/work/december.txt", "saved by hand into the folder, made up\n")
	out, hints := w.keep(1, "check", "work")
	w.has(out, "work: something in its folder was not put there by keep\n")
	w.hasNot(hints, "or hand it over")
	said := w.after(hints, "move the rest out of it. What of it is to be kept is handed over after that, from where it was moved to: ")
	before := w.state()
	_, refused := w.keep(1, "put", "work", w.p("root/work/december.txt")) // from inside, as it was read before
	w.has(refused, "that is where keep stores this source. Nothing was stored.")
	w.only(before)
	if err := os.Rename(w.p("root/work/december.txt"), w.p("in/december.txt")); err != nil { // as it says: out first
		t.Fatal(err)
	}
	w.runs(w.filled(said, "keep put work", w.p("in/december.txt")))
	w.only(before, "gone root/work/december.txt", "new in/december.txt", "new root/work/arrivals/000002/", "other root/work/.last")
	w.keep(0, "check", "work")
	text, _ := w.keep(0, "latest", "work", "december.txt")
	w.want(text, "saved by hand into the folder, made up\n")
}

// For a .keep below look-in that is not listed, check gives the line that lists it. For a copy of a listed project, which has
// its name, that line was refused: "app is declared already", with the rules of the other one named as the place to edit.
func TestACopyOfAListedProjectIsNotSentToDeclare(t *testing.T) { // INV-14
	w := newWorld(t)
	w.checkout("trips")
	w.keep(0, "add", "trips:W-1", w.write("in/page.txt", "a page, made up\n"))
	if err := os.CopyFS(w.p("copies/trips-copy"), os.DirFS(w.p("trips"))); err != nil {
		t.Fatal(err)
	}
	list, err := os.ReadFile(w.p("cfg/sources.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	w.write("cfg/sources.yaml", string(list)+"look-in: ["+w.p("copies")+"]\n")
	w.Chdir(w.p("."))
	out, hints := w.keep(1, "check")
	w.has(out, "/copies/trips-copy/.keep is not in the list of sources, so nobody checks it")
	w.hasNot(hints, "to put it there: cd ")
	said := w.after(hints, "it is called trips, and the list has a source of that name already, in ")
	w.has(said, ". Each of the two has arrivals of its own. If this one is a copy or a second checkout of that one, move it to where look-in does not look. ")
	rules, line, _ := strings.Cut(w.after(said, "If it is a project of its own, give it a name of its own first (name: in "), "), then: ")
	if !strings.HasSuffix(rules, "/copies/trips-copy/.keep/config.yaml") || !strings.HasSuffix(line, "&& keep declare --here") {
		t.Fatalf("%q\n%q", rules, line)
	}
	// run before the name is given, as the old line was: refused, and nothing changes
	before := w.state()
	if refused, code := w.asPrinted(line); code != 1 || !strings.Contains(refused, "trips is declared already. Nothing was changed.") {
		t.Fatal(code, refused)
	}
	w.only(before)
	// as it says: a name of its own first, then the line
	b, err := os.ReadFile(rules)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rules, []byte(strings.Replace(string(b), "name: trips\n", "name: trips-copy\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	before = w.state()
	w.runs(line)
	w.only(before, "other cfg/sources.yaml", "new root/trips-copy") // the list, and the link that every source has below the root
	out, _ = w.keep(0, "check")
	w.has(out, "trips: ok\n")
	w.has(out, "trips-copy: ok\n")
	text, _ := w.keep(0, "latest", "trips-copy", "W-1/page.txt")
	w.want(text, "a page, made up\n")
}

// The rules of such a copy name the folder for large files of the first one. The hint did not speak of it, and a large file for the
// copy was answered with the line of a project that got another name: write trips-copy into source in its place. Then the folder was
// that of the copy, and the next large file of the first project was refused.
func TestACopyOfAProjectWithLargeFilesNeedsAFolderOfItsOwn(t *testing.T) { // INV-14, INV-39
	w := newWorld(t)
	n := w.largeAt("disk/at")
	w.write("copies/x", "")
	if out, err := exec.Command("cp", "-Rp", w.p("one/trips"), w.p("copies/trips-copy")).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	list, err := os.ReadFile(w.p("one/cfg/sources.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	w.write("one/cfg/sources.yaml", string(list)+"look-in: ["+w.p("copies")+"]\n")
	_, hints := w.keep(1, "check")
	line := w.after(hints, "/copies/trips-copy/.keep/config.yaml) and a folder of its own for large files (at, under large:, in the same file), with copies of those that it has, then: ")

	// only the name is given: the folder stays that of the first project, whatever put says
	rules := "copies/trips-copy/.keep/config.yaml"
	w.rewrite(rules, "name: trips\n", "name: trips-copy\n")
	w.runs(line)
	b := w.big("b.mov", "bbbbbbbbbc")
	before := w.state()
	_, said := w.keep(1, "put", b, "--under", "trips-copy:W-1")
	w.has(said, w.p("disk/at")+" belongs to the source trips; give trips-copy a folder of its own: at, under large:, in ")
	w.hasNot(said, "in its place")
	w.only(before)

	// and as the hint says
	w.rewrite(rules, w.p("disk/at")+"}", w.p("disk/own")+"}")
	film := "arrivals/" + n + "/files/W-1/film.mov"
	text, err := os.ReadFile(w.p("disk/at/" + film))
	if err != nil {
		t.Fatal(err)
	}
	w.write("disk/own/"+film, string(text))
	w.runs(line)
	for _, to := range []string{"trips-copy", "trips"} {
		w.keep(0, "put", b, "--under", to+":W-1")
	}
	out, notes := w.keep(0, "check")
	w.says(out, "trips: ok", "trips-copy: ok")
	w.hasNot(notes, "note: links")
	for at, name := range map[string]string{"disk/at": "trips", "disk/own": "trips-copy"} {
		if b, _ := os.ReadFile(w.p(at + "/source")); string(b) != name+"\n" {
			t.Fatalf("%s is that of %q", at, b)
		}
	}
}

// Where a source holds nothing under a name, latest, diff and check said "keep latest pj lists what there is". Copied up to the
// end of what looks like a command, that asks for something called "lists". The line stands at the end of the answer now.
func TestTheLineThatListsWhatASourceHoldsStandsLast(t *testing.T) { // INV-33
	w := newWorld(t)
	w.checkout("trips")
	w.keep(0, "add", "trips:W-1", w.write("in/one.txt", "one\n"))
	w.chat()
	w.keep(0, "put", "chat", w.write("in/ann.jsonl", `{"id":1,"ts":"2026-12-01T10:00:00Z","text":"made up"}`+"\n"))
	w.rule("trips", "void:\n  - {arrival: "+w.arrivalOf("", 2)+", why: made up}")
	w.Chdir(w.p("."))
	for _, c := range []struct {
		code int
		args []string
		has  string
	}{
		{4, []string{"latest", "trips", "W-9/none.txt"}, "W-1/x"},
		{4, []string{"latest", "trips", "W-1/one.txt"}, "W-1/x"}, // only a void arrival has it: more is said, and the line is still last
		{4, []string{"diff", "trips", "W-9/none.txt"}, "W-1/x"},
		{4, []string{"latest", "trips", "W-1/X"}, "W-1/x"}, // and where it names what is spelt alike
		{4, []string{"latest", "chat", "bob#1"}, "ann"},
		{4, []string{"check", "--citing", "keep:trips/W-9/none.txt", "--refs-in", w.p("in")}, "W-1/x"},
	} {
		out, said := w.keep(c.code, c.args...)
		said = out + said
		w.hasNot(said, "lists what there is")
		source := c.args[1]
		if c.args[0] == "check" {
			source = "trips"
		}
		line := w.after(said, "What it holds: ")
		if line != "keep latest "+source { // nothing behind it
			t.Fatalf("%v:\n%s", c.args, said)
		}
		before := w.state()
		w.has(w.runs(line), c.has)
		w.only(before)
	}
}

// In a project whose config.yaml is empty, put and add said: What to do: keep declare --here, in FOLDER. declare refused, exit 1,
// and gave the lines that bring the text back. They come at once now, and the line to copy ends the answer.
func TestAnEmptyRulesFileGetsItsLinesAtOnce(t *testing.T) { // INV-14
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip("no jq")
	}
	for _, listed := range []bool{true, false} {
		w := newWorld(t)
		w.checkout("trips")
		rules, err := os.ReadFile(w.p("trips/.keep/config.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		w.git(w.p("trips"), "rm", "-q", "--cached", ".keep/config.yaml") // so that only the record has the text
		w.git(w.p("trips"), "commit", "-qm", "without the rules")
		if !listed {
			w.write("cfg/sources.yaml", "{}\n")
		}
		w.write("trips/.keep/config.yaml", "")
		for _, args := range [][]string{{"add", "trips:W-1", w.write("in/b.txt", "b\n")}, {"put", w.p("in/b.txt"), "--under", "trips:W-1"}} {
			_, said := w.keep(4, args...)
			w.hasNot(said, "keep declare --here")
			line := w.after(said, "config.yaml has nothing in it (0 bytes). Nothing was stored. What to do: ")
			_, line, found := strings.Cut(line, "add them again at once: ")
			if !found || !strings.HasPrefix(line, "jq -j .declaration ") || !strings.HasSuffix(strings.TrimSpace(said), line) {
				t.Fatalf("the line is not the end of:\n%s", said)
			}
			before := w.state()
			w.runs(line)
			w.only(before, "other trips/.keep/config.yaml")
			if now, _ := os.ReadFile(w.p("trips/.keep/config.yaml")); string(now) != string(rules) {
				t.Fatalf("the rules are now:\n%s", now)
			}
			w.write("trips/.keep/config.yaml", "")
		}
		// check says it for a project that the list does not have, under "here"; for one that it has, under its name
		out, hints := w.keep(4, "check")
		w.has(out, "here: ")
		w.has(out, "config.yaml has nothing in it (0 bytes)\n") // and no more on that line
		name := map[bool]string{true: "trips: ", false: "here: "}[listed]
		_, line, _ := strings.Cut(w.after(hints, name+"to have config.yaml as it was when arrival "+w.arrivalOf("", 1)+" was stored"), "add them again at once: ")
		if strings.Count(hints, "jq -j .declaration ") != 1 {
			t.Fatalf("the line is given more than once, or not at all:\n%s", hints)
		}
		w.runs(line)
		w.keep(0, "add", "trips:W-1", w.p("in/b.txt"))
	}
}

// A source that is written like a project, notes:trips, got the line with --source. Where that folder has moved into a project,
// the line was refused in its turn, and only that second answer had the line that stores. The first answer has it now.
func TestTheLineForASourceWrittenAsAProjectIsNotRefusedInItsTurn(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.write("in/lab/W-1/a.txt", "a\n")
	w.keep(0, "put", "work", w.p("in/lab"))
	w.checkout("trips")
	w.rule("trips", "was: [work/lab]")
	w.Chdir(w.p("."))
	newer := w.write("in/newer.txt", "newer\n")
	stored := 1 // arrivals of trips
	for i, c := range []struct {
		code   int
		args   []string
		begins string
		cited  string
	}{
		{1, []string{"add", "work:lab", newer}, "keep add trips:TASK", "keep:trips/W-7/newer.txt "},
		{1, []string{"put", newer, "--under", "work:lab"}, "keep put --under trips:TASK", "keep:trips/W-7/newer.txt "},
		{1, []string{"add", "work:lab/W-1", newer}, "keep add trips:W-1", "keep:trips/W-1/newer.txt "},
		{1, []string{"add", "work:lab", newer, "--name", "b.txt"}, "keep add trips:TASK --name b.txt", "keep:trips/W-7/b.txt "},
		{2, []string{"add", "work:other", newer}, "keep add other --source work", "keep:work/other/newer.txt "}, // a folder that has not moved
		{2, []string{"put", newer, "--under", "work:other"}, "keep put work --under other", "keep:work/other/newer.txt "},
	} {
		w.write("in/newer.txt", fmt.Sprintln("newer", i))
		before := w.state()
		_, said := w.keep(c.code, c.args...)
		w.has(said, "Nothing was stored")
		w.only(before)
		line := strings.Replace(w.filled(said, c.begins, newer), "trips:TASK", "trips:W-7", 1)
		if c.args[0] == "put" {
			line += " --refs"
		}
		out := w.runs(line) // not refused in its turn
		w.has(out, c.cited)
		if strings.HasPrefix(c.cited, "keep:trips/") {
			stored++
			n := w.arrivalOf("", stored)
			w.only(before, "new trips/.keep/arrivals/"+n+"/", "other trips/.keep/.last-"+n[:4])
		}
	}
}

// check says of a source that dropped off the list: declare it again to put it back. Declared again, a plain source was back, and
// keep exited 1, as if it had failed. It exits 0 now when what was given is what holds, and says which words were not used.
func TestDeclaringASourceAgainThatIsBackIsNoFailure(t *testing.T) { // INV-3
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", "--under", "trip", w.write("in/a.txt", "a\n"))
	list, err := os.ReadFile(w.p("cfg/sources.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	again := []string{"declare", "work", "--what", "what the work items rest on", "--who", "whoever works on it", "--kind", "files", "--every", "none"}
	gone := func() string {
		w.Helper()
		w.write("cfg/sources.yaml", "")
		out, hints := w.keep(1, "check")
		w.has(out, "work: it is not in the list of sources, so nobody checks it; declare it again to put it back")
		return w.after(hints, "work: to put it back, add this line to "+w.p("cfg/sources.yaml")+": ")
	}
	back := func(before map[string]string, list string) {
		w.Helper()
		w.only(before, "other cfg/sources.yaml")
		if now, _ := os.ReadFile(w.p("cfg/sources.yaml")); string(now) != list {
			t.Fatalf("the list is now:\n%s", now)
		}
		out, _ := w.keep(0, "check")
		w.has(out, "work: ok")
		w.keep(0, "latest", "work", "trip/a.txt")
	}

	gone()
	before := w.state()
	out, said := w.keep(0, again...) // as check says, with the words of before: no failure
	w.has(out, "work: "+w.p("root/work")+" is on the list of this computer")
	w.hasNot(said, "not used")
	back(before, string(list))

	gone()
	other := slices.Clone(again)
	other[3], other[9] = "something else", "31d"
	out, said = w.keep(1, other...) // back too, and what was asked for beside it did not happen: that is said, and it is a failure
	w.has(out, "work: "+w.p("root/work")+" is on the list of this computer")
	w.has(said, "its rules were there before and are not changed, so this was not used: --what, --every. They are edited by hand: "+w.p("root/work/source.yaml"))
	back(before, string(list))

	line := gone() // the other way that check gives: the line for the list, as printed
	w.write("cfg/sources.yaml", line+"\n")
	back(before, line+"\n")

	w.keep(1, again...) // one that is on the list is not put back, and that is no success
	w.only(before, "other cfg/sources.yaml")
}

// "This writes it again: cd FOLDER && keep declare --here", say put and check of rules for git that are gone. Where the file could
// not be written, declare answered that the project is on the list, exit 0, as if it had been: git went on taking the originals. Then
// it answered with the name of a file that it had built elsewhere, and not that the project was on the list. Now it says how the
// project stands, which file is missing, by its own name, and what to do.
func TestDeclareHereSaysWhenTheRulesForGitCouldNotBeWritten(t *testing.T) { // INV-18
	if os.Geteuid() == 0 {
		t.Skip("root writes everywhere")
	}
	for _, listed := range []bool{true, false} {
		w := newWorld(t)
		w.checkout("trips")
		rules, err := os.ReadFile(w.p("trips/.keep/.gitignore"))
		if err != nil {
			t.Fatal(err)
		}
		w.remove("trips/.keep/.gitignore")
		_, said := w.keep(1, "add", "trips:W-1", w.write("in/b.txt", "b\n"))
		line := w.after(said, ".gitignore is gone; this writes it again: ")
		if !listed {
			w.write("cfg/sources.yaml", "{}\n")
		}
		if err := os.Chmod(w.p("trips/.keep"), 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(w.p("trips/.keep"), 0o700) })
		before := w.state()
		out, code := w.asPrinted(line)
		now := ""
		if !listed {
			now = " now"
		}
		w.has(out, "keep: "+w.p("trips/.keep")+" is on the list of this computer"+now+", but "+w.p("trips/.keep/.gitignore")+" could not be written: permission denied. Let yourself write there, and run this again: ")
		if w.hasNot(out, "/for-"); code != 1 {
			t.Fatalf("exit %d:\n%s", code, out)
		}
		if listed {
			w.only(before)
		} else {
			w.only(before, "other cfg/sources.yaml")
		}
		w.runs(w.after(out, "and run this again: "))
		before = w.state()
		w.has(w.runs(line), "is on the list of this computer") // and now it does what the sentence says
		w.only(before, "new trips/.keep/.gitignore")
		if now, _ := os.ReadFile(w.p("trips/.keep/.gitignore")); string(now) != string(rules) {
			t.Fatalf("the rules for git are now:\n%s", now)
		}
		w.keep(0, "add", "trips:W-1", w.p("in/b.txt"))
	}
}

// oneName is s with the folder of the test under one name: on a Mac the usual one lies behind a link (/var is /private/var), and keep says the name that was
// given or the real one.
func (w *world) oneName(s string) string {
	w.Helper()
	r, err := filepath.EvalSymlinks(w.dir)
	if err != nil {
		w.Fatal(err)
	}
	return strings.ReplaceAll(s, r, w.dir)
}

// How the project stands comes first also where it is not on the list, and a put that finds this names the file in the same way.
func TestDeclareHereSaysFirstHowTheProjectStands(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes everywhere")
	}
	w := newWorld(t)
	w.checkout("trips")
	closed := func(dir string) {
		t.Helper()
		if err := os.Chmod(w.p(dir), 0o500); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(w.p(dir), 0o700) })
	}
	file := w.p("trips/.keep/README.md") + " could not be written: permission denied."
	declared := "cd " + store.ShellWord(w.p("trips")) + " && keep declare --here"
	w.remove("trips/.keep/README.md")
	closed("trips/.keep")

	w.write("cfg/sources.yaml", "{} # nothing yet\n") // takes no line
	out, code := w.asPrinted(declared)
	first, rest, _ := strings.Cut(strings.TrimSuffix(out, "\n"), "\n"+file)
	if w.has(first, "is not on the list of this computer yet: "); code != 1 || !strings.HasSuffix(first, "Add this line to it by hand, inside its braces: trips: "+w.p("trips/.keep")) || !strings.HasPrefix(rest, " Let yourself write there") {
		t.Fatalf("exit %d:\n%s", code, out)
	}

	w.write("cfg/sources.yaml", "")
	closed("cfg") // the list cannot be written either
	out, code = w.asPrinted(declared)
	first, rest, _ = strings.Cut(strings.TrimSuffix(out, "\n"), "\n"+file)
	if w.has(first, "keep: "+w.p("trips/.keep")+" is not on the list of this computer: "); code != 1 || !strings.HasPrefix(rest, " Let yourself write there") {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	if err := os.Chmod(w.p("cfg"), 0o700); err != nil {
		t.Fatal(err)
	}

	_, said := w.keep(1, "put", w.write("in/b.txt", "b\n"), "--under", "trips:W-1")
	w.has(w.oneName(said), "keep: "+file+" Nothing was stored.\n")
	w.runs(w.after(rest, "and run this again: "))
	w.keep(0, "put", w.p("in/b.txt"), "--under", "trips:W-1")
	w.runs(declared)
	there(t, true, w.p("trips/.keep/README.md"))

	closed("cfg/state") // where it is built; and a project that is not declared yet
	w.write("house/a/x", "x\n")
	line := "cd " + store.ShellWord(w.p("house")) + " && keep declare house --here --what x --who me"
	out, code = w.asPrinted(line)
	w.has(out, "keep: nothing is declared in "+w.p("house/.keep")+" yet: "+w.p("house/.keep/.gitignore")+" could not be written: permission denied. ")
	if w.runs(w.after(out, "and run this again: ")); code != 1 {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	w.has(w.runs(line), "house: declared in ")
}

// The file source of a folder for large files was made and then written. A put that was killed between the two left it empty, and
// every put after that was refused until somebody wrote the name into it. Now a kill leaves what was being built, under a name of
// its own in .incoming/, and no source: the same put again finishes by itself. On a disk without hard links it is written as before.
func TestTheNameOfAFolderForLargeFilesIsThereWholeOrNotAtAll(t *testing.T) { // INV-39
	for _, kind := range []string{"", "MS-DOS FAT32", "ExFAT"} {
		t.Run(cmp.Or(kind, "this computer"), func(t *testing.T) {
			w := newWorld(t)
			at, _ := w.disk(kind)
			w.films("one", "one/trips", "trips", w.p(at))
			big := w.big("a.mov", "aaaaaaaaab")
			half := []string{w.write(at+"/.incoming/source-0123456789abcdef", ""), w.write(at+"/.incoming/source-fedcba9876543210", "trips\n")}
			w.keep(0, "put", big, "--under", "trips:W-1", "--dry-run") // which writes nothing
			if _, err := os.Lstat(w.p(at + "/source")); err == nil {
				t.Fatal("a dry run named the folder")
			}
			w.keep(0, "put", big, "--under", "trips:W-1")
			if b, err := os.ReadFile(w.p(at + "/source")); err != nil || string(b) != "trips\n" {
				t.Fatalf("the folder is named %q (%v)", b, err)
			}
			left, _ := filepath.Glob(w.p(at + "/.incoming/source-*")) // those may be of a put that is at it, and none is new
			if !slices.Equal(left, half) {
				t.Fatalf("in .incoming there is now: %s", left)
			}
			w.whole("one", big)
			w.keep(0, "put", w.big("b.mov", "bbbbbbbbbc"), "--under", "trips:W-1") // and the next one finds it named
			w.keep(0, "check")
		})
	}
}

// The same, with the kill: a put is killed at each moment at which a file is made that is source or is to become it, and has nothing in
// it yet. Whatever it leaves, source is not there without its name, and the same put again stores at once.
func TestAPutThatIsKilledWhileItNamesTheFolderLeavesNoEmptyName(t *testing.T) { // INV-4, INV-39
	for n := 1; ; n++ {
		w := newWorld(t)
		w.write("disk/x", "")
		w.films("one", "one/trips", "trips", w.p("disk"))
		big, at := w.big("a.mov", "aaaaaaaaab"), w.p("halted")
		c := program("put", big, "--under", "trips:W-1")
		c.Env = append(c.Env, "KEEP_HALT="+at, "KEEP_HALT_SOURCE="+fmt.Sprint(n))
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() { ended <- c.Wait() }()
		there := false
		for start := time.Now(); !there && len(ended) == 0; time.Sleep(time.Millisecond) {
			if _, err := os.Stat(at); err == nil {
				there = true
			} else if time.Since(start) > time.Minute {
				_ = c.Process.Kill()
			}
		}
		if !there {
			if err := <-ended; err != nil || n == 1 {
				t.Fatalf("no file was made that is to be source (%v)", err)
			}
			break // no other one was made: it went on to its end
		}
		if err := c.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		<-ended
		if b, err := os.ReadFile(w.p("disk/source")); err == nil && string(b) != "trips\n" {
			t.Fatalf("killed at the file number %d, it left source with %q in it", n, b)
		}
		w.keep(0, "put", big, "--under", "trips:W-1")
		w.whole("one", big)
	}
}

// What a put that was killed leaves in the folder for large files was said by the put that found it, once, and by nothing after that:
// check said ok, with a whole copy on the disk that no arrival speaks of. Now check names it and says where it is, each time. It does
// not say that it may be deleted: the files of another project of that name look the same from here, and may be all it has of them.
func TestCheckNamesWhatAKilledPutLeft(t *testing.T) { // INV-39
	for _, c := range []string{"moved aside", "a small arrival took the number", "never in place", "another project of that name"} {
		t.Run(c, func(t *testing.T) {
			w := newWorld(t)
			n, a, b := w.twins()
			w.at("one")
			notes := func() string {
				w.Helper()
				before := w.state()
				out, said := w.keep(0, "check") // a note is no problem
				w.has(out, "trips: ok")
				w.only(before)
				for _, word := range []string{"delete", "remove", "rm ", "take them away", "take it away"} {
					w.hasNot(said, word)
				}
				return said
			}
			there := func(said, from, upTo, in string) { // what the note names is where it says
				w.Helper()
				names, _, found := strings.Cut(w.after(said, from), upTo)
				if !found || names == "" {
					t.Fatalf("no %q behind %q in:\n%s", upTo, from, said)
				}
				for _, name := range strings.Split(names, ", ") {
					if _, err := os.Lstat(filepath.Join(w.p(in), name)); err != nil {
						t.Errorf("%s is named, and: %v", name, err)
					}
				}
			}
			building := "in " + w.p("disk/.incoming") + " there is what a put of trips wrote for an arrival that is not in place: "
			aside := "in " + w.p("disk") + " there is what a put that was killed had left, moved aside by a later one: "
			under := "below " + w.p("disk/arrivals") + " there are files that no arrival of trips speaks of: 1, under "
			w.hasNot(notes(), "note:") // where nothing was left, nothing is said
			small := w.write("in/other.txt", "o\n")
			next := n[:9] + "3"
			switch c {
			case "moved aside":
				w.killed(true, "put", a, "--under", "trips:W-1")
				said := notes()
				there(said, building, ". That put is at it just now, or was killed", "disk/.incoming")
				there(said, under, ". A put that was killed left them", "disk/arrivals")
				w.keep(0, "put", a, "--under", "trips:W-1") // which moves it aside, and says so once
				said = notes()
				there(said, aside, ". No arrival of trips speaks of it, and it is noted for as long as it stands in that folder.", "disk")
				w.has(said, aside+"left-"+n+"-")
				w.hasNot(said, building)
				w.hasNot(said, "no arrival of trips speaks of: ")
				w.has(notes(), aside) // and the next time too
				left, _ := filepath.Glob(w.p("disk/left-*"))
				if len(left) != 1 || os.Rename(left[0], w.p("kept-elsewhere")) != nil { // whoever keeps it elsewhere hears no more of it
					t.Fatalf("what was moved aside: %s", left)
				}
				w.hasNot(notes(), "note:")
			case "a small arrival took the number":
				w.killed(true, "put", a, "--under", "trips:W-1")
				w.keep(0, "put", small, "--under", "trips:W-1")
				w.keep(0, "put", a, "--under", "trips:W-1")
				said := notes()
				w.has(said, building+n+"-")
				there(said, building, ". That put is at it just now, or was killed", "disk/.incoming")
				w.has(said, under+n+". ")
				if _, err := os.Lstat(w.p("disk/arrivals/" + n + "/files/W-1/a.mov")); err != nil {
					t.Fatal(err)
				}
				w.hasNot(said, aside)
			case "never in place":
				w.killed(false, "put", a, "--under", "trips:W-1")
				w.keep(0, "put", small, "--under", "trips:W-1")
				said := notes()
				there(said, building, ". That put is at it just now, or was killed", "disk/.incoming")
				if names := w.after(said, building); strings.Count(names, n+"-") != 2 || !strings.Contains(names, ".of. ") {
					t.Fatalf("the folder and its note should be named:\n%s", said)
				}
				w.hasNot(said, "no arrival of trips speaks of: ")
			case "another project of that name": // its files stand there under another number, as a keep before 0.13.0 let them; nothing was killed
				w.keep(0, "put", a, "--under", "trips:W-1")
				w.at("two")
				w.keep(0, "put", small, "--under", "trips:W-1")
				w.write("disk2/x", "")
				w.rewrite("two/trips/.keep/config.yaml", w.p("disk")+"}", w.p("disk2")+"}")
				w.keep(0, "put", b, "--under", "trips:W-1")
				if err := os.Rename(w.p("disk2/arrivals/"+next), w.p("disk/arrivals/"+next)); err != nil {
					t.Fatal(err)
				}
				w.rewrite("two/trips/.keep/config.yaml", w.p("disk2")+"}", w.p("disk")+"}")
				w.keep(0, "declare", "--here") // the links lead there now
				said := notes()
				w.has(said, under+n+". ")
				w.has(said, "or they are those of another project of that name, and all that it has of them")
				w.at("one")
				w.has(notes(), under+next+". ")
				w.whole("one", a)
				w.whole("two", b)
			}
		})
	}
}

// One project on two computers, with one folder for its large files. What the other one stored was called what a killed put left,
// until git had brought its list: a finished original, and the only copy of it. The first digits of a number are its computer, so
// check passes by what is not of this one, and still names what a killed put of this one left.
func TestCheckPassesByTheLargeFilesOfAnotherComputer(t *testing.T) { // INV-39
	w := newWorld(t)
	w.write("disk/x", "")
	w.films("one", "one/trips", "trips", w.p("disk"))
	w.keep(0, "put", w.big("a.mov", "aaaaaaaaab"), "--under", "trips:W-1")
	byGit := func(p string) bool {
		return p == ".keep/config.yaml" || p == ".keep/.gitignore" || p == ".keep/README.md" || filepath.Base(p) == "SHA256SUMS"
	}
	w.sync("one", "two", byGit)
	w.at("two")
	w.keep(0, "declare", "--here")
	w.keep(0, "put", w.big("b.mov", "bbbbbbbbbc"), "--under", "trips:W-1") // finished, and nobody was killed
	n := w.arrivalOf("two", 1)
	if _, err := os.Lstat(w.p("disk/arrivals/" + n + "/files/W-1/b.mov")); err != nil || n[:4] == w.arrivalOf("one", 1)[:4] {
		t.Fatalf("it should be there under a number of the second computer: %s, %v", n, err)
	}
	w.at("one")
	out, said := w.keep(0, "check", "trips") // before git pull
	w.has(out, "trips: ok")
	w.hasNot(said, "note:")
	w.keep(0, "put", w.big("c.mov", "cccccccccd"), "--under", "trips:W-1")
	w.at("two") // and the other way round
	out, said = w.keep(0, "check", "trips")
	w.has(out, "trips: not here whole yet: 1 arrivals of another computer; the rest is ok")
	w.hasNot(said, "note:")

	w.killed(true, "put", w.big("d.mov", "dddddddddf"), "--under", "trips:W-1") // of this one
	_, said = w.keep(0, "check", "trips")
	w.has(said, "there are files that no arrival of trips speaks of: 1, under "+n[:9]+"2. A put that was killed left them")

	at := w.p("two/trips/.keep/arrivals/" + n)
	end := w.inCloud(at+"/record.json", at+"/SHA256SUMS") // an arrival of this one that nobody can read just now
	_, said = w.keep(4, "check", "trips")
	w.has(said, "of trips speaks of: 1, under "+n[:9]+"2. A put that was killed left them")
	end()

	w.sync("two", "one", byGit) // git pull
	w.at("one")
	out, said = w.keep(0, "check", "trips")
	w.has(out, "trips: not here whole yet: 1 arrivals of another computer; the rest is ok")
	w.hasNot(said, "note:")
}

// The list of sources is edited by hand too: look-in, large: none, a line taken out, as keep's own sentences say. declare wrote the
// whole list anew from what it had read of it, and a comment in it, which stands nowhere else, was gone. Now it adds its line
// behind what is written there, and that stays as it is, byte for byte.
func TestDeclareAddsItsLineAndLeavesTheListAsItWasWritten(t *testing.T) { // INV-3
	w := newWorld(t)
	list := w.p("cfg/sources.yaml")
	again := func(name string) []string {
		return []string{"declare", name, "--what", "made up", "--who", "me", "--kind", "files", "--every", "none"}
	}
	read := func() string {
		w.Helper()
		b, err := os.ReadFile(list)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	w.keep(0, again("a")...)
	a := strings.TrimSpace(read()) // a: FOLDER
	w.keep(0, again("zz")...)
	mine := "# the list of this computer, made up: the films are on the grey disk\n\n" + a + "   # statements\n" +
		"look-in:\n  - " + w.p("code") + "   # the checkouts\n\nzz: {folder: " + w.p("root/zz") + "}   # written by hand"
	w.write("cfg/sources.yaml", mine) // and no line end behind it

	w.keep(0, again("b")...)
	b := "b: " + w.p("root/b") + "\n"
	if now := read(); now != mine+"\n"+b {
		t.Fatalf("the list is now:\n%s", now)
	}
	w.checkout("trips") // a project, with declare --here
	after, found := strings.CutPrefix(read(), mine+"\n"+b)
	if !found || !strings.HasPrefix(after, "trips: ") || strings.Count(after, "\n") != 1 {
		t.Fatalf("the list is now:\n%s", read())
	}
	w.write("cfg/sources.yaml", mine+"\n"+after) // b dropped off the list, by hand
	w.keep(0, again("b")...)                     // and is put back
	if now := read(); now != mine+"\n"+after+b {
		t.Fatalf("the list is now:\n%s", now)
	}
	out, _ := w.keep(0, "ls")
	for _, name := range []string{"a ", "b ", "trips ", "zz "} {
		w.has(out, "\n"+name)
	}

	for was, want := range map[string]string{
		"{}\n":                         "c: " + w.p("root/c") + "\n", // how a list with nothing in it is written
		"# nothing yet, made up\n{}\n": "# nothing yet, made up\nc: " + w.p("root/c") + "\n",
		"":                             "c: " + w.p("root/c") + "\n",
		"{" + a + "}\n":                a + "\nc: " + w.p("root/c") + "\n", // nothing to lose but its layout
	} {
		w.remove("root/c")
		w.write("cfg/sources.yaml", was)
		w.keep(0, again("c")...)
		if now := read(); now != want {
			t.Fatalf("from %q the list is now:\n%s", was, now)
		}
	}

	// all of it between { and }, with a comment: no line can be added behind that, and it is not written anew
	w.remove("root/c")
	flow := "# made up, by hand\n{" + a + "}\n"
	w.write("cfg/sources.yaml", flow)
	_, said := w.keep(1, again("c")...)
	w.has(said, "c is declared, in "+w.p("root/c")+", and is not on the list of this computer yet: ")
	line := w.after(said, "Add this line to it by hand, inside its braces and behind a comma: ")
	if read() != flow || line != "c: "+w.p("root/c") {
		t.Fatalf("the list is now:\n%s\nand keep said:\n%s", read(), said)
	}
	out, hints := w.keep(1, "check") // and nothing is lost of it: check names it until the line is there
	w.has(out, "c: it is not in the list of sources")
	if again := w.after(hints, "c: to put it back, add this line to "+list+", inside its braces and behind a comma: "); w.oneName(again) != w.oneName(line) {
		t.Fatalf("check gives another line: %s", again)
	}
	w.write("cfg/sources.yaml", "# made up, by hand\n{"+a+", "+line+"}\n") // where the sentence says; behind the braces nothing is read
	out, _ = w.keep(1, "check")                                            // b and zz are not on this list
	w.has(out, "c: ok")
}

// Where the list takes no line, a put into a project that is not on it stores as before, and says what to write there by hand. It
// was refused: what a command had printed was set aside, and what came by standard input was gone.
func TestAPutIntoAProjectStoresWhereTheListTakesNoLine(t *testing.T) { // INV-4, INV-14
	for _, c := range []struct{ was, how string }{
		{"{a: %s}   # the sources of this computer, made up\n", ", inside its braces and behind a comma: "},
		{"# nothing yet, made up\n{}   # and it stands in braces\n", ", inside its braces: "},
	} {
		w := newWorld(t)
		w.keep(0, "declare", "a", "--what", "made up", "--who", "me", "--kind", "files", "--every", "none")
		folder := w.p("code/trips, {old}")
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		w.Chdir(folder)
		w.keep(0, "declare", "trips", "--here", "--what", "made up", "--who", "me")
		list := strings.Replace(c.was, "%s", w.p("root/a"), 1)
		w.write("cfg/sources.yaml", list)

		file, line := w.write("in/page.txt", "a page, made up\n"), ""
		for name, store := range map[string]func() (string, string){
			"put": func() (string, string) { return w.keep(0, "put", file, "--under", "trips:T-1", "--name", "put") },
			"add": func() (string, string) { return w.keep(0, "add", "trips:T-1", file, "--name", "add") },
			"add -- COMMAND": func() (string, string) {
				return w.keep(0, "add", "trips:T-1", "--name", "add -- COMMAND", "--", "echo", "a page, made up")
			},
			"add --json": func() (string, string) { return w.keep(0, "add", "trips:T-1", file, "--name", "add --json", "--json") },
			"add from a pipe -": func() (string, string) {
				return w.piped(0, "a page, made up\n", "add", "trips:T-1", "--name", "add from a pipe -", "-")
			},
		} {
			_, said := store()
			line = w.after(said, "trips: note: it is not on the list of this computer yet: "+w.p("cfg/sources.yaml")+" is written so that no line can be added behind what it has, and writing it anew would leave out its comments. Add this line to it by hand"+c.how)
			if got, _ := w.keep(0, "latest", "trips", "T-1/"+name); got != "a page, made up\n" {
				t.Errorf("%s: %q comes back", name, got)
			}
		}
		if b, _ := os.ReadFile(w.p("cfg/sources.yaml")); string(b) != list {
			t.Fatalf("the list is now:\n%s", b)
		}
		_, said := w.keep(1, "declare", "--here") // where check sends to
		if again := w.after(said, "Add this line to it by hand"+c.how); w.oneName(again) != w.oneName(line) {
			t.Fatalf("%s\nand:\n%s", line, again)
		}

		first, rest, _ := strings.Cut(list, "}") // where the sentence says
		if !strings.HasSuffix(first, "{") {
			first += ", "
		}
		w.write("cfg/sources.yaml", first+line+"}"+rest)
		w.Chdir(w.dir)
		_, said = w.keep(0, "put", file, "--under", "trips:T-2")
		w.hasNot(said, "on the list")
		out, _ := w.keep(0, "check", "trips")
		w.has(out, "trips: ok")
	}
}
