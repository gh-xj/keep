package cli

import (
	"os"
	"strings"
	"testing"
)

// git submodule deinit empties the folder of a submodule, with the originals that git ignores.
func TestNoNewProjectInASubmodule(t *testing.T) { // INV-33
	w := newWorld(t)
	w.write("lib/x", "x\n")
	w.write("house/y", "y\n")
	for _, r := range []string{"lib", "house"} {
		w.gitSays(w.dir, "init", "-q", w.p(r))
		w.gitSays(w.p(r), "add", "-A")
		w.gitSays(w.p(r), "commit", "-qm", "x")
	}
	w.gitSays(w.p("house"), "-c", "protocol.file.allow=always", "submodule", "add", "-q", w.p("lib"), "parts/lib")
	w.write("house/parts/lib/deep/x", "")
	for _, at := range []string{"house/parts/lib", "house/parts/lib/deep"} {
		w.Chdir(w.p(at))
		_, e := w.keep(1, "declare", "lib", "--here", "--what", "x", "--who", "me")
		w.says(e, "submodule", "deinit", w.p("house"), "Nothing was declared")
		there(t, false, w.p(at+"/.keep"))
	}
	// one whose repository lies in the submodule itself, as an older git left it
	w.write("house/parts/old/x", "")
	w.gitSays(w.dir, "init", "-q", w.p("house/parts/old"))
	w.write("house/.gitmodules", "[submodule \"old\"]\n\tpath = parts/old\n\turl = ../old\n")
	w.Chdir(w.p("house/parts/old"))
	w.keep(1, "declare", "old", "--here", "--what", "x", "--who", "me")
	// a repository that only lies in another one is no submodule
	w.write("house/other/x", "")
	w.gitSays(w.dir, "init", "-q", w.p("house/other"))
	w.Chdir(w.p("house/other"))
	w.keep(0, "declare", "other", "--here", "--what", "x", "--who", "me")
	if _, e := w.keep(0, "check", "other"); strings.Contains(e, "submodule") {
		t.Error(e)
	}
	// and the project around the submodule is the place
	w.Chdir(w.p("house"))
	w.keep(0, "declare", "house", "--here", "--what", "x", "--who", "me")
	w.Chdir(w.p("house/parts/lib"))
	w.keep(0, "put", w.write("in/a.txt", "a\n"), "--under", "house:W-1")
}

func TestAProjectThatIsInASubmoduleAlready(t *testing.T) { // INV-33
	w := newWorld(t)
	w.write("lib/x", "x\n")
	w.write("house/y", "y\n")
	w.gitSays(w.dir, "init", "-q", w.p("lib"))
	w.Chdir(w.p("lib"))
	w.keep(0, "declare", "lib", "--here", "--what", "x", "--who", "me")
	os.Remove(w.p("cfg/sources.yaml"))
	w.gitSays(w.dir, "init", "-q", w.p("house"))
	for _, r := range []string{"lib", "house"} {
		w.gitSays(w.p(r), "add", "-A")
		w.gitSays(w.p(r), "commit", "-qm", "x")
	}
	w.gitSays(w.p("house"), "-c", "protocol.file.allow=always", "submodule", "add", "-q", w.p("lib"), "lib")
	w.Chdir(w.p("house/lib"))
	w.keep(0, "declare", "--here")
	w.keep(0, "put", w.write("in/a.txt", "a\n"), "--under", "lib:W-1")
	out, e := w.keep(0, "check", "lib")
	w.has(out, "lib: ok")
	w.says(e, "submodule", "deinit")
}

func TestDeclareNamesTheProjectsNearby(t *testing.T) { // INV-35
	declare := func(w *world, name string) string {
		w.Helper()
		_, e := w.keep(0, "declare", name, "--what", "x", "--who", "me", "--kind", "files", "--every", "none")
		return e
	}
	w := newWorld(t)
	if e := declare(w, "one"); strings.Contains(e, ".keep") {
		t.Error("no project here", e)
	}
	w.project("trips", "", "main", "a")
	w.write("trips/inner/a/x", "")
	w.Chdir(w.p("trips/inner"))
	w.keep(0, "declare", "inner", "--here", "--what", "x", "--who", "me")
	// a computer that has no list yet: from inside, both are found
	list := w.p("cfg/sources.yaml")
	os.Remove(list)
	w.Chdir(w.p("trips/inner/a"))
	e := declare(w, "evidence")
	w.says(e, "note: ", "inner", "trips", "keep add PROJECT:TASK", "keep declare --here")
	// from elsewhere, by look-in
	os.Remove(list)
	w.Chdir(w.p("."))
	w.write("cfg/sources.yaml", "look-in: ["+w.dir+"]\n")
	w.says(declare(w, "evidence2"), "inner", "trips")
	// it is stored all the same, and --json stays one object
	w.keep(0, "put", "evidence2", w.write("in/a.txt", "a\n"))
	out, _ := w.keep(0, "declare", "evidence3", "--what", "x", "--who", "me", "--kind", "files", "--every", "none", "--json")
	if strings.Count(out, "\n") != 1 {
		t.Error(out)
	}
	// a project itself is what should be declared
	w.write("new/x", "")
	w.Chdir(w.p("new"))
	if _, e := w.keep(0, "declare", "new", "--here", "--what", "x", "--who", "me"); strings.Contains(e, "PROJECT:TASK") {
		t.Error(e)
	}
}
