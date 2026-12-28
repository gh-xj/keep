package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gh-xj/keep/internal/store"
)

// machine gives the hash of the hardware that a computer wrote down.
func (w *world) machine(computer string) string {
	w.Helper()
	b, err := os.ReadFile(w.p(computer + "/cfg/computer"))
	if err != nil {
		w.Fatal(err)
	}
	return strings.Fields(string(b))[2]
}

func (w *world) git(at string, args ...string) {
	w.Helper()
	c := exec.Command("git", append([]string{"-C", at, "-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "protocol.file.allow=always", "-c", "commit.gpgsign=false"}, args...)...)
	c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
	if out, err := c.CombinedOutput(); err != nil {
		w.Fatal(args, err, string(out))
	}
}

// checkout makes a real repository with a .keep in it, committed.
func (w *world) checkout(name string) {
	w.Helper()
	w.write(name+"/a/x", "x\n")
	w.git(w.p(name), "init", "-q", "-b", "main")
	w.Chdir(w.p(name))
	w.keep(0, "declare", name, "--here", "--what", "x", "--who", "me")
	w.git(w.p(name), "add", ".")
	w.git(w.p(name), "commit", "-qm", "x")
	w.keep(0, "put", w.p(name+"/a/x"), "--under", "trips:W-1") // so that keep knows what a task looks like here
}

func there(t *testing.T, want bool, p string) {
	t.Helper()
	if _, err := os.Stat(p); (err == nil) != want {
		t.Error(p, "is there:", err == nil)
	}
}

func TestALinkedWorkTreeHoldsNoOriginal(t *testing.T) { // INV-33
	for _, relative := range []string{"false", "true"} {
		w := newWorld(t)
		w.checkout("trips")
		w.git(w.p("trips"), "-c", "worktree.useRelativePaths="+relative, "worktree", "add", "-qb", "xj/W-0040-doors", w.p("wt"))
		w.write("cfg/sources.yaml", "look-in: ["+w.p("")+"]\n") // the list does not have it yet
		w.Chdir(w.p("wt/a"))
		ref, _ := w.keep(0, "put", w.write("in/page.txt", "one\n"), "--under", "trips:W-0040", "--refs")
		w.has(ref, "keep:trips/W-0040/page.txt ")
		b, _ := os.ReadFile(w.p("cfg/sources.yaml"))
		w.has(string(b), "trips/.keep")
		if strings.Contains(string(b), "wt/") {
			t.Error(string(b))
		}
		there(t, false, w.p("wt/.keep/arrivals"))
		w.keep(0, "run", "--under", "trips:W-0040", "--", "echo", "x")
		w.Chdir(w.p("wt"))
		out, _ := w.keep(0, "declare", "--here")
		w.has(out, "trips/.keep is on the list")
		out, _ = w.keep(0, "check")
		if strings.Contains(out, "not in the list") {
			t.Error(out)
		}
		// a list that names the work tree means the main checkout
		w.write("cfg/sources.yaml", "trips: "+w.p("wt/.keep")+"\nlook-in: ["+w.p("")+"]\n")
		w.keep(0, "put", w.write("in/two.txt", "two\n"), "--under", "trips:W-2")
		w.keep(0, "check")
		there(t, false, w.p("wt/.keep/arrivals"))
		w.write("cfg/sources.yaml", "trips: "+w.p("trips/.keep")+"\n")
		w.Chdir(w.dir)
		w.git(w.p("trips"), "worktree", "remove", w.p("wt"))
		w.want(first(w.keep(0, "latest", strings.TrimSpace(ref))), "one\n")
		w.keep(0, "check")
	}
}

func TestAWorkTreeInTheProject(t *testing.T) { // INV-33
	w := newWorld(t)
	w.checkout("trips")
	w.git(w.p("trips"), "worktree", "add", "-qb", "W-0041", w.p("trips/a/wt"))
	w.Chdir(w.p("trips/a/wt/a"))
	w.has(first(w.keep(0, "put", w.write("in/page.txt", "one\n"), "--under", "trips:W-0041", "--refs")), "keep:trips/W-0041/page.txt ")
	there(t, false, w.p("trips/a/wt/.keep/arrivals"))
	// a .keep further down, which only the main checkout has
	w.Chdir(w.p("trips/a"))
	w.keep(0, "declare", "inner", "--here", "--what", "x", "--who", "me")
	w.Chdir(w.p("trips/a/wt/a"))
	w.has(first(w.keep(0, "put", w.p("in/page.txt"), "--under", "page", "--refs")), "keep:inner/page/page.txt ")
}

func TestNoMainCheckoutToStoreIn(t *testing.T) { // INV-33
	w := newWorld(t)
	f := w.write("in/page.txt", "one\n")
	refused := func(says string, args ...string) {
		t.Helper()
		code := 4
		if args[0] == "declare" {
			code = 1
		}
		_, e := w.keep(code, args...)
		w.has(e, says)
		w.has(e, "Nothing was ")
	}
	w.checkout("trips")
	w.git(w.p("trips"), "worktree", "add", "-qb", "W-2", w.p("wt"))
	w.Chdir(w.p("wt/a"))
	refused("its main checkout has no ", "declare", "new", "--here", "--what", "x", "--who", "me")
	there(t, false, w.p("wt/a/.keep"))
	there(t, false, w.p("trips/a/.keep"))
	if err := os.Rename(w.p("trips/.keep"), w.p("away")); err != nil {
		t.Fatal(err)
	}
	refused("merge or check out there what has it", "put", f)
	os.Rename(w.p("away"), w.p("trips/.keep"))
	w.keep(0, "put", f, "--under", "trips:W-1")
	os.Rename(w.p("trips"), w.p("moved"))
	refused("git worktree repair", "put", f)

	w.git(w.dir, "clone", "-q", "--bare", w.p("moved"), w.p("bare.git"))
	w.git(w.p("bare.git"), "worktree", "add", "-q", w.p("wt2"), "main")
	w.Chdir(w.p("wt2"))
	refused("has no main checkout", "put", f, "--under", "trips:W-1")
	refused("has no main checkout", "declare", "--here")
	w.git(w.dir, "clone", "-q", "--bare", w.p("moved"), w.p("in-one/.git"))
	w.git(w.p("in-one"), "worktree", "add", "-q", w.p("in-one/main"), "main")
	w.Chdir(w.p("in-one/main"))
	refused("has no main checkout", "put", f, "--under", "trips:W-1")
	there(t, false, w.p("in-one/main/.keep/arrivals"))
}

func TestASubmoduleHasItsOwnKeep(t *testing.T) { // INV-33
	w := newWorld(t)
	w.checkout("trips")
	w.write("house/x", "x\n")
	w.git(w.p("house"), "init", "-q", "-b", "main")
	w.git(w.p("house"), "submodule", "add", "-q", w.p("trips"), "sub")
	w.git(w.p("house"), "commit", "-qam", "x")
	w.write("cfg/sources.yaml", "")
	w.Chdir(w.p("house/sub/a"))
	w.keep(0, "put", w.write("in/page.txt", "one\n"), "--under", "trips:W-1")
	there(t, true, w.p("house/sub/.keep/arrivals"))
	// a linked work tree of the submodule, and the submodule in a linked work tree of the whole
	w.git(w.p("house/sub"), "worktree", "add", "-qb", "W-2", w.p("wt"))
	w.Chdir(w.p("wt"))
	w.keep(0, "put", w.write("in/two.txt", "two\n"), "--under", "trips:W-2")
	there(t, false, w.p("wt/.keep/arrivals"))
	w.git(w.p("house"), "worktree", "add", "-qb", "W-3", w.p("wt2"))
	w.git(w.p("wt2"), "submodule", "update", "-q", "--init")
	w.Chdir(w.p("wt2/sub"))
	w.keep(0, "put", w.write("in/three.txt", "three\n"), "--under", "trips:W-3")
	there(t, false, w.p("wt2/sub/.keep/arrivals"))
	w.want(first(w.keep(0, "latest", "trips")), "W-1/page.txt\nW-2/two.txt\nW-3/three.txt\n")
	w.has(first(w.keep(0, "latest", "trips", "W-3/three.txt")), "three")
	b, _ := os.ReadFile(w.p("house/sub/.keep/README.md"))
	w.has(string(b), "`git clean -x` would delete the originals")
}

func TestACloneIsAnotherComputer(t *testing.T) { // INV-34
	w := newWorld(t)
	was := store.Hardware
	defer func() { store.Hardware = was }()
	hardware := func(id string) { store.Hardware = func() string { return id } }
	put := func(f string) string {
		t.Helper()
		out, _ := w.keep(0, "put", w.write("in/"+f, f), "--under", "trips:W-1", "--json")
		var r struct{ Arrival int }
		if err := json.Unmarshal([]byte(out), &r); err != nil || r.Arrival == 0 {
			t.Fatal(out, err)
		}
		return strconv.Itoa(r.Arrival)[:4]
	}
	hardware("first machine")
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	one := put("a.txt")
	file, _ := os.ReadFile(w.p("one/cfg/computer"))
	if strings.Contains(string(file), "machine") || len(strings.Fields(string(file))) != 3 {
		t.Error(string(file))
	}
	there(t, false, w.p("one/cfg/state/computer"))

	// a copy of all of it, and both go on before either sees the other
	if err := os.CopyFS(w.p("two"), os.DirFS(w.p("one"))); err != nil {
		t.Fatal(err)
	}
	os.Remove(w.p("two/root/trips")) // a link to the first one
	w.write("two/cfg/sources.yaml", "trips: "+w.p("two/trips/.keep")+"\n")
	if again := put("b.txt"); again != one {
		t.Error(one, again)
	}
	hardware("second machine")
	w.computer("two")
	two := put("c.txt")
	if two == one {
		t.Error("two machines with the number " + one)
	}
	w.sync("one", "two", nil)
	w.sync("two", "one", nil)
	for _, c := range []string{"one", "two"} {
		w.computer(c)
		w.keep(0, "check")
		w.want(first(w.keep(0, "latest", "trips")), "W-1/a.txt\nW-1/b.txt\nW-1/c.txt\n")
	}
	// one folder for both, as with synced settings: each keeps its own
	for range 2 {
		hardware("first machine")
		if n := put("d.txt"); n != one {
			t.Error(n, one)
		}
		hardware("second machine")
		if n := put("e.txt"); n != two {
			t.Error(n, two)
		}
	}
	// nobody can read the hardware: it says nothing, and stays with one number
	hardware("")
	n := put("f.txt")
	if put("g.txt") != n || n == one || n == two {
		t.Error(n)
	}
	w.keep(0, "check")
}

func TestTheHardwareCanBeRead(t *testing.T) { // INV-34
	if id := store.Hardware(); id != "" && (len(id) < 16 || id != store.Hardware()) {
		t.Error("not an id") // it is not printed
	}
}

func TestAClockThatIsAhead(t *testing.T) { // INV-10, INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	put := func(c, clock, f, text string) {
		t.Helper()
		w.computer(c)
		w.clock(clock)
		w.keep(0, "put", w.write(c+"/in/"+f, text), "--under", "trips:W-1")
	}
	newest := func(want string) {
		t.Helper()
		for _, c := range []string{"one", "two"} {
			w.computer(c)
			w.clock("2026-12-28T20:00:00Z")
			w.want(first(w.keep(0, "latest", "trips", "W-1/a.txt")), want)
		}
	}
	put("one", "2027-12-26T20:00:00Z", "a.txt", "one\n") // a year ahead
	put("one", "2026-12-26T21:00:00Z", "a.txt", "two\n")
	w.sync("one", "two", nil)
	put("two", "2026-12-26T22:00:00Z", "a.txt", "three\n") // it has seen both
	b, err := os.ReadFile(w.p("two/trips/.keep/arrivals/" + w.arrivalOf("two", 1) + "/record.json"))
	var r struct{ After []int }
	if err != nil || json.Unmarshal(b, &r) != nil || fmt.Sprint(r.After) != "["+w.arrivalOf("one", 2)+"]" {
		t.Error(string(b))
	}
	w.sync("two", "one", nil)
	newest("three\n")
	put("one", "2026-12-26T21:30:00Z", "a.txt", "four\n") // a clock that is behind, and it has seen it
	w.sync("one", "two", nil)
	newest("four\n")
}

func TestAVoidClockCountsForNothing(t *testing.T) { // INV-10
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.sync("one", "two", nil)
	put := func(c, clock, text string) {
		t.Helper()
		w.computer(c)
		w.clock(clock)
		w.keep(0, "put", w.write(c+"/in/a.txt", text), "--under", "trips:W-1")
	}
	put("one", "2027-12-26T20:00:00Z", "ahead\n")
	put("one", "2026-12-26T21:00:00Z", "old\n")
	put("two", "2026-12-26T22:00:00Z", "new\n") // neither saw the other
	void := "void: [{arrival: " + w.arrivalOf("one", 1) + ", why: the clock}]\n"
	w.sync("one", "two", nil)
	w.sync("two", "one", nil)
	for _, c := range []string{"one", "two"} {
		b, _ := os.ReadFile(w.p(c + "/trips/.keep/config.yaml"))
		w.write(c+"/trips/.keep/config.yaml", string(b)+void)
		w.computer(c)
		w.want(first(w.keep(0, "latest", "trips", "W-1/a.txt")), "new\n")
	}
}

func TestMovedInHasBeenSeen(t *testing.T) { // INV-34
	w := newWorld(t)
	w.papers()
	w.clock("2027-06-01T20:00:00Z")
	w.keep(0, "put", "work", w.write("in/a.txt", "old\n"), "--under", "trips:W-1")
	w.clock("2026-12-26T21:00:00Z")
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	from, to := w.p("root/work/arrivals/000001"), w.p("one/trips/.keep/arrivals/1000000001")
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(to, "record.json"))
	os.Remove(filepath.Join(to, "record.json"))
	os.WriteFile(filepath.Join(to, "record.json"), []byte(strings.Replace(string(b), `"arrival": 1,`, `"arrival": 1000000001,`, 1)), 0o400)
	w.keep(0, "put", w.write("in/a.txt", "new\n"), "--under", "trips:W-1")
	b, _ = os.ReadFile(w.p("one/trips/.keep/arrivals/" + w.arrivalOf("one", 1) + "/record.json"))
	w.has(string(b), "1000000001")
	w.want(first(w.keep(0, "latest", "trips", "W-1/a.txt")), "new\n")
}
