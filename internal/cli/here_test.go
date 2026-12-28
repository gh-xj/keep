package cli

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// repository makes one with a line in places.yaml, and goes there.
func (w *world) repository(line, branch, folder string) {
	w.Helper()
	w.write("repo/.git/HEAD", "ref: refs/heads/"+branch+"\n")
	if line != "" {
		w.write("cfg/places.yaml", w.p("repo")+": "+line+"\n")
	}
	w.write("repo/"+folder+"/x", "")
	w.Chdir(w.p("repo/" + folder))
}

func TestThePlaceSaysWhere(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.repository("{source: work, under: trips}", "main", "a")
	f := w.write("in/page.txt", "one\n")
	ref := func(want string, args ...string) {
		t.Helper()
		out, _ := w.keep(0, append([]string{"put"}, args...)...)
		w.has(out, "keep:work/"+want+" sha256:")
	}
	ref("trips/W-0040/page.txt", f, "--under", "W-0040", "--refs")
	_, e := w.keep(0, "put", f, "--under", "W-0040")
	w.has(e, "work: folder trips/W-0040 (trips is added because of where you are)")
	ref("ledger/W-0137/page.txt", "work", f, "--under", "ledger/W-0137", "--refs")
	ref("top/page.txt", "work", f, "--under", "./top", "--refs")
	_, e = w.keep(2, "put", f, "--under", "W-0137") // of another repository
	w.has(e, "There is no trips/W-0137 yet, but there is ledger/W-0137")
	_, e = w.keep(2, "put", f)
	w.has(e, "top, ledger/W-0137, trips/W-0040")
	w.has(e, "Nothing was stored")
	w.keep(0, "put", "work", "--nothing")
	w.write("repo/.git/HEAD", "ref: refs/heads/xj/W-0041-doors\n")
	ref("trips/W-0041/page.txt", f, "--refs")
	out, _ := w.keep(0, "run", "work", "--refs", "--", "echo", "hello")
	w.has(out, "keep:work/trips/W-0041/echo-hello-")
	w.write("repo/W-0041/W-9/x", "") // two of them say nothing
	w.Chdir(w.p("repo/W-0041/W-9"))
	w.keep(2, "put", f)
	w.Chdir(w.p("repo/W-0041"))
	ref("trips/W-0041/page.txt", f, "--refs")
	w.keep(0, "declare", "other", "--kind", "files", "--what", "x", "--who", "me", "--every", "none") // the file speaks of one source
	out, _ = w.keep(0, "put", "other", f, "--refs")
	w.has(out, "keep:other/page.txt")
	_, e = w.keep(4, "put", "wrok", "--under", "W-1", f) // a name that is wrong, and no file
	w.has(e, "Did you mean work")
	w.write("elsewhere/x", "")
	w.write("cfg/places.yaml", w.p("repo")+": {source: work, under: trips}\n"+w.p("repo/sub")+": {source: work, under: sub}\n")
	w.write("repo/sub/x", "")
	if err := os.Symlink(w.p("repo/sub"), w.p("elsewhere/link")); err != nil {
		t.Fatal(err)
	}
	w.Chdir(w.p("elsewhere/link"))
	ref("sub/W-7/page.txt", f, "--under", "W-7", "--refs")
	w.write("cfg/places.yaml", w.p("elsewhere")+": {sorce: work}\n")
	_, e = w.keep(2, "put", "work", f)
	w.has(e, "places.yaml")
}

func TestAPlaceThatSaysNothing(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.repository("", "W-0040", "a")
	w.write("cfg/places.yaml", w.p("rep")+": {source: work, under: trips}\n")
	out, _ := w.keep(0, "put", "work", w.write("in/page.txt", "one\n"), "--refs")
	w.has(out, "keep:work/page.txt ")
	w.keep(4, "put", w.p("in/page.txt"))
}

func TestWhatHasNoNameGetsOne(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	in := func(text string, args ...string) string {
		t.Helper()
		f, err := os.Open(w.write("stdin", text))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		was := os.Stdin
		os.Stdin = f
		defer func() { os.Stdin = was }()
		out, _ := w.keep(0, append([]string{"put", "work", "--refs", "-"}, args...)...)
		return out
	}
	if n := in("hi\n"); !regexp.MustCompile(`^keep:work/input-20261226-120000-[0-9a-f]{6}\.txt `).MatchString(n) {
		t.Error(n)
	}
	w.has(in("<!doctype html><p>x"), ".html sha256:")
	w.has(in(`{"a": 1}`), ".json sha256:")
	w.has(in("%PDF-1.4\n%", "--note", "from=https://www.irs.gov/pub/irs-drop/rp-25-19.pdf"), "keep:work/www.irs.gov-pub-irs-drop-rp-25-19-")
	w.has(in("<html>a", "--note", "from=https://example.org/a/"), "keep:work/example.org-a-")
	one, two := in("<html>b", "--note", "from=https://example.org/a?id=1"), in("<html>c", "--note", "from=https://example.org/a?id=2")
	if strings.Fields(one)[0] == strings.Fields(two)[0] || !strings.HasPrefix(one, "keep:work/example.org-a-") {
		t.Error(one, two)
	}
	long := strings.Fields(in("x", "--note", "from=https://example.org/"+strings.Repeat("abc/", 90)+"1"))[0]
	if len(long) > 140 || long == strings.Fields(in("x", "--note", "from=https://example.org/"+strings.Repeat("abc/", 90)+"2"))[0] {
		t.Error(long)
	}
	run := func(args ...string) string {
		t.Helper()
		out, _ := w.keep(0, append([]string{"run", "work", "--refs", "--"}, args...)...)
		return strings.Fields(out)[0]
	}
	a, b, c := run("echo", "c", "d"), run("echo", "c", "d"), run("echo", "-n", "c", "d")
	if a != b || a == c || !regexp.MustCompile(`^keep:work/echo-c-d-[0-9a-f]{6}\.txt$`).MatchString(a) {
		t.Error(a, b, c)
	}
}

func TestTheLineToCiteIsThereAtOnce(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	out, _ := w.keep(0, "put", "work", w.write("in/a.txt", "one\n"))
	w.has(out, "work: arrival 1: 1 new files, 0 already kept\nkeep:work/a.txt sha256:")
	out, _ = w.keep(0, "run", "work", "--name", "n.txt", "--", "echo", "x")
	w.has(out, "\nkeep:work/n.txt sha256:")
	for _, n := range []string{"1", "2", "3", "4"} {
		w.write("many/"+n, n)
	}
	for _, args := range [][]string{{"put", "work", w.p("many")}, {"put", "work", "--json", w.p("in/a.txt")}, {"put", "work", "--dry-run", w.p("in/a.txt")}, {"run", "work", "--name", "e.txt", "--", "true"}} {
		if out, _ := w.keep(0, args...); strings.Contains(out, "keep:work/") {
			t.Error(args, out)
		}
	}
	if out, _ := w.keep(3, "run", "work", "--name", "f.txt", "--", "sh", "-c", "echo x; exit 4"); strings.Contains(out, "keep:work/") {
		t.Error(out)
	}
}
