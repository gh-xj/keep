package cli

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestOriginalsLeftInAWorkTree(t *testing.T) { // INV-35
	w := newWorld(t)
	w.checkout("trips")
	w.git(w.p("trips"), "add", ".")
	w.git(w.p("trips"), "commit", "-qm", "y")
	w.git(w.p("trips"), "worktree", "add", "-qb", "W-2", w.p("wt[1]"))
	w.write("cfg/sources.yaml", "trips: "+w.p("trips/.keep")+"\nlook-in: ["+w.p("")+"]\n")
	w.keep(0, "check") // the hashes are in git, so every work tree has those
	from := w.p("trips/.keep/arrivals/" + w.numberIn("") + "000001")
	if err := os.CopyFS(w.p("wt[1]/.keep/arrivals/2000000001"), os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		out, e := w.keep(1, "check")
		w.has(out, "wt[1]/.keep is in a linked git work tree and holds arrivals, which nobody checks and git worktree remove deletes: 1")
		w.has(e, "store the files in ")
		os.Remove(w.p("wt[1]/.keep/config.yaml")) // also without its rules
	}
	os.RemoveAll(w.p("wt[1]/.keep/arrivals"))
	w.keep(0, "check")
}

func TestAWorkTreeInAnotherProject(t *testing.T) { // INV-33
	w := newWorld(t)
	w.checkout("trips")
	f := w.write("in/page.txt", "one\n")
	w.write("plain/x", "x\n")
	w.git(w.p("plain"), "init", "-q", "-b", "main")
	w.git(w.p("plain"), "add", ".")
	w.git(w.p("plain"), "commit", "-qm", "x")
	w.write("house/x", "x\n")
	w.Chdir(w.p("house"))
	w.keep(0, "declare", "house", "--here", "--what", "x", "--who", "me")
	w.git(w.p("trips"), "worktree", "add", "-qb", "W-2", w.p("house/wt"))
	w.git(w.p("plain"), "worktree", "add", "-qb", "W-2", w.p("house/wt2"))
	os.RemoveAll(w.p("house/wt/.keep")) // as on a branch from before
	w.write("cfg/sources.yaml", "house: "+w.p("house/.keep")+"\n")
	w.Chdir(w.p("house/wt"))
	refused := func(says string) {
		t.Helper()
		_, e := w.keep(4, "put", f, "--under", "research")
		w.has(e, says)
		w.has(e, "Nothing was stored")
		there(t, false, w.p("house/.keep/arrivals"))
	}
	rules, _ := os.ReadFile(w.p("trips/.keep/config.yaml"))
	os.Remove(w.p("trips/.keep/config.yaml"))
	refused("its main checkout has no ")
	w.write("trips/.keep/config.yaml", string(rules))
	os.Rename(w.p("trips"), w.p("moved"))
	refused("git worktree repair")
	w.Chdir(w.p("house/wt2")) // here there is none in the main checkout either
	out, _ := w.keep(0, "put", f, "--under", "research", "--refs")
	w.has(out, "keep:house/research/page.txt ")
}

func TestARepositoryApartFromItsCheckout(t *testing.T) { // INV-33
	w := newWorld(t)
	f := w.write("in/page.txt", "one\n")
	w.write("house/x", "x\n")
	w.Chdir(w.p("house"))
	w.keep(0, "declare", "house", "--here", "--what", "x", "--who", "me")
	w.write("demo/x", "x\n")
	w.git(w.dir, "init", "-q", "-b", "main", "--separate-git-dir", w.p("gd"), w.p("demo"))
	w.git(w.p("demo"), "add", ".")
	w.git(w.p("demo"), "commit", "-qm", "x")
	w.git(w.p("demo"), "worktree", "add", "-qb", "W-0", w.p("house/before")) // it has no .keep
	w.Chdir(w.p("demo"))
	w.keep(0, "declare", "demo", "--here", "--what", "x", "--who", "me")
	w.git(w.p("demo"), "add", ".")
	w.git(w.p("demo"), "commit", "-qm", "y")
	w.git(w.p("demo"), "worktree", "add", "-qb", "W-1", w.p("wt"))
	w.Chdir(w.p("wt"))
	w.has(first(w.keep(0, "put", f, "--under", "demo:W-1", "--refs")), "keep:demo/W-1/page.txt ")
	there(t, true, w.p("demo/.keep/arrivals"))
	there(t, false, w.p("wt/.keep/arrivals"))
	w.keep(0, "check")
	w.write("cfg/sources.yaml", "house: "+w.p("house/.keep")+"\n")
	for _, at := range []string{"wt", "house/before"} { // the second one would go to house
		w.Chdir(w.p(at))
		_, e := w.keep(4, "put", f, "--under", "research")
		w.has(e, "lies apart and does not say where the main checkout is")
	}
	there(t, false, w.p("house/.keep/arrivals"))
	w.Chdir(w.p("demo"))
	w.keep(0, "declare", "--here")
	w.Chdir(w.p("wt"))
	w.keep(0, "put", f, "--under", "demo:W-2")
}

func TestWhatAnotherOneHadSeenIsMissing(t *testing.T) { // INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
	w.keep(0, "put", w.write("one/in/b.txt", "b\n"), "--under", "trips:W-1")
	w.sync("one", "two", nil)
	w.computer("two")
	w.keep(0, "put", w.write("two/in/c.txt", "c\n"), "--under", "trips:W-1")
	lost, n := w.arrivalOf("one", 2), w.arrivalOf("one", 1)[:4]
	os.RemoveAll(w.p("two/trips/.keep/arrivals/" + lost))
	os.Remove(w.p("two/trips/.keep/.last-" + n))
	w.age("two", time.Hour)
	out, _ := w.keep(0, "check")
	w.has(out, "not here whole yet: 1 arrivals")
	w.age("two", 48*time.Hour)
	out, _ = w.keep(1, "check")
	w.has(out, "arrival "+lost+" is missing")

	// it is gone on the computer that stored it too: its number is not given to anything else
	w.sync("two", "one", nil)
	os.RemoveAll(w.p("one/trips/.keep/arrivals/" + lost))
	os.Remove(w.p("one/trips/.keep/.last-" + n))
	w.computer("one")
	w.keep(1, "check")
	w.keep(0, "put", w.write("one/in/d.txt", "d\n"), "--under", "trips:W-1")
	there(t, false, w.p("one/trips/.keep/arrivals/"+lost))
	there(t, true, w.p("one/trips/.keep/arrivals/"+w.arrivalOf("one", 3)))
	out, _ = w.keep(1, "check")
	if !strings.Contains(out, lost+" is missing") {
		t.Error(out)
	}
}

// A work tree that was copied, or whose repository is on another disk, is no reason to refuse what has nothing to do with it.
func TestAWorkTreeWithoutItsRepository(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.write("copy/.git", "gitdir: "+w.p("far/.git/worktrees/copy")+"\n")
	f := w.write("copy/in/a.txt", "a\n")
	w.Chdir(w.p("copy/in"))
	w.keep(0, "put", "work", f)
	w.keep(0, "check")
	w.keep(0, "latest", "work", "a.txt")
	// with a project around it nobody knows which one is meant
	w.project("outer", "", "main", "a")
	w.write("outer/copy/.git", "gitdir: "+w.p("far/.git/worktrees/copy")+"\n")
	w.Chdir(w.p("outer/copy"))
	_, e := w.keep(4, "put", f, "--under", "notes")
	w.has(e, "cannot be read")
	w.has(e, "Nothing was stored")
}
