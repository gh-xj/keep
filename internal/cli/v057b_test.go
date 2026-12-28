package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestALineIsShownWhenItIsNotSureWhichLabelIsMeant(t *testing.T) { // INV-28
	w := newWorld(t)
	w.papers()
	out, _ := w.keep(0, "put", "work", "--refs", w.write("in/a.txt", "one\n"))
	line, other := strings.TrimSpace(out), "keep:work/zz.txt"
	for name, x := range map[string]struct {
		text string
		uses string
	}{
		"an address, then the original": {"Fee [1].\n## Sources\n[1] https://example.org/fee\n## Evidence\n[1] " + line + "\n", "1"},
		"a remark":                      {"Fee [k1].\n- [k1] was checked again at https://example.org\nSo [k1].\n## Sources\n- [k1] " + line + "\n", "1 3"},
		"a comparison":                  {"Fee [k1].\n- [k1] fee, compare " + other + "\nSo [k1].\n\n- [k1] " + line + "\n", "1 3"},
		"above one and below the other": {"## Sources\n[1] " + line + "\n## X\nFee [1].\n## Y\nFee [1].\n## Sources\n[1] " + other + "\n", "4 6"},
		"the list of the last":          {"## Sources\n[1] " + other + "\n## X\nFee [1].\n## Y\nFee [1].\n## Sources\n[1] " + line + "\n## End\nboth [1].\n", "4 6 10"},
		"in backticks":                  {"Fee `[k1]`.\n| `[k1]` | 5 |\nIt`s 5 [k1], it`s 6.\n\n- `[k1]` " + line + "\n", "1 3"},
		"beside a word":                 {"Fee [k1](p. 3)\nFee[k1](see below)\nword[k1].next\ntotal=fee[k1]\nFee[k1] = 5\n\n[k1] " + line + "\n", "1 2 3 4 5"},
		"a table in a fence":            {"```\nfee 5 [1]\nx = row[1]\n```\nand `row[1]`\n\n[1] " + line + "\n", "2"},
	} {
		found, _ := citing(t, w, 0, line, w.write("r.md", x.text))
		var got []string
		for _, l := range found {
			if strings.Contains(l, "[uses ") {
				got = append(got, strings.Split(l[strings.Index(l, "r.md:")+5:], ":")[0])
			}
		}
		if strings.Join(got, " ") != x.uses {
			t.Errorf("%s: got %v, want %s\n%s", name, got, x.uses, strings.Join(found, "\n"))
		}
	}
}

func (w *world) stdin(text string, args ...string) (name string) {
	w.Helper()
	f, err := os.Open(w.write("stdin", text))
	if err != nil {
		w.Fatal(err)
	}
	defer f.Close()
	was := os.Stdin
	os.Stdin = f
	defer func() { os.Stdin = was }()
	out, _ := w.keep(0, append([]string{"put", "work", "--refs", "-"}, args...)...)
	return strings.Fields(out)[0]
}

func TestTwoThingsNeverGetOneMadeUpName(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	seen := map[string]string{}
	for i, from := range []string{"a-b", "a/b", "s?keywords=visa", "s?keywords=tax", "s?zipcode=94110", "s?zipcode=94107", "#/one", "#/two"} {
		n := w.stdin(fmt.Sprint("<html>", i), "--note", "from=https://example.org/"+from)
		if seen[n] != "" {
			t.Error(n, from, seen[n])
		}
		seen[n] = from
	}
	if w.stdin("one") == w.stdin("two") {
		t.Error("two in the same second")
	}
	if a, b := w.stdin("<html>a", "--note", "from=https://example.org/x"), w.stdin("<html>b", "--note", "from=https://example.org/x"); a != b {
		t.Error("the same address is a new version", a, b)
	}
	for _, n := range []string{w.stdin("x", "--note", "from=https://example.org/reset/ann@example.com/p"), w.stdin("x", "--note", "from=https://example.org/reset/fake4test8example2value6xyz9/p")} {
		if strings.Contains(n, "ann") || strings.Contains(n, "fake4") {
			t.Error(n)
		}
	}
	run := func(args ...string) string {
		t.Helper()
		out, _ := w.keep(0, append([]string{"run", "work", "--refs", "--"}, args...)...)
		return strings.Fields(out)[0]
	}
	w.write("d1/n.md", "one")
	w.write("d2/n.md", "two")
	w.Chdir(w.p("d1"))
	a := run("cat", "n.md")
	w.Chdir(w.p("d2"))
	if b := run("cat", "n.md"); a == b || !strings.HasPrefix(b, "keep:work/cat-n.md-") {
		t.Error(a, b)
	}
	if n := run("echo", "--as", "ann:fakevalue", "https://example.org/p?user=ann@example.com", "x"); strings.Contains(n, "ann") || strings.Contains(n, "fake") {
		t.Error(n)
	}
}

func TestTheFolderIsAskedForWhenNotSure(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.repository("{source: work, under: ledger}", "main", "a")
	f := w.write("in/p.txt", "one\n")
	w.keep(0, "put", f, "--under", "W-0001")
	for _, b := range []string{"W-0137-followup-of-W-0120", "W-1_W-2", "fix-UTF-8-decoding", "upgrade-GPT-5"} {
		w.write("repo/.git/HEAD", "ref: refs/heads/"+b+"\n")
		w.keep(2, "put", f)
	}
	w.write("repo/.git/HEAD", "ref: refs/heads/W-0137-and-more\n")
	w.keep(0, "put", f)
	// a name of a source that is wrong, and a folder that is called so
	w.write("repo/a/wrok/q", "x")
	_, e := w.keep(4, "put", "wrok", f)
	w.has(e, "Did you mean work")
	// only pointed at is there too
	w.keep(0, "put", "work", "--under", "life/W-0600", "--pointer", "large", w.write("in/big", "big"))
	_, e = w.keep(2, "put", f, "--under", "W-0600")
	w.has(e, "life/W-0600")
	// two lines for one folder
	w.write("cfg/places.yaml", w.p("repo")+": {source: work, under: a}\n"+w.p("repo")+"/: {source: work, under: b}\n")
	_, e = w.keep(2, "put", f, "--under", "W-0001")
	w.has(e, "two lines")
	// what run gives to copy goes where the first one would have gone
	w.write("cfg/places.yaml", w.p("repo")+": {source: work, under: ledger}\n")
	s := w.write("in/s.txt", "GITHUB_TOKEN="+known()["github"]+"\n")
	out, _ := w.keep(1, "run", "work", "--json", "--under", "./top", "--name", "o.txt", "--", "cat", s)
	w.has(sayRan(t, out).Put, "--under=./top")
}

func TestMustSayAcceptsWhatItShows(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	for i, x := range []struct {
		say, printed string
		want         int
	}{
		{"2026-12-27", "2026-12-27T10:00:00Z", 0}, {"10:00:00", "10:00:00Z", 0}, {"PASS", "\x1b[32mPASS\x1b[0m", 0}, {"30c001c", "30c001cdeadbeef", 0}, {"known", `\u4e2dknown`, 0},
		{"5", "5k", 3}, {"5", "5 MB", 0}, {"5", "5MB", 3}, {"error", "errors", 3}, {"known", "unknown", 3},
	} {
		w.keep(x.want, "run", "work", "--name", fmt.Sprintf("m%d.txt", i), "--must-say", x.say, "--", "printf", "%s\n", x.printed)
	}
}
