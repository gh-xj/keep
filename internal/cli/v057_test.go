package cli

import (
	"fmt"
	"strings"
	"testing"
)

func TestTheSameBytesUnderANewName(t *testing.T) { // INV-28
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/one.txt", "x\n"))
	out, e := w.keep(0, "put", "work", "--refs", w.write("in/two.txt", "x\n"))
	w.has(out, "keep:work/two.txt sha256:")
	w.has(e, "kept before under another name, one.txt; the new name is on record too")
	w.keep(0, "latest", strings.TrimSpace(out))
	w.keep(0, "check", "--refs-in", w.write("r.md", out))
	// a failed one is not what a good one is cited by
	w.keep(3, "run", "work", "--name", "f.txt", "--", "sh", "-c", "echo hello; exit 5")
	out, _ = w.keep(0, "put", "work", "--refs", w.write("in/good.txt", "hello\n"))
	w.has(out, "keep:work/good.txt sha256:")
	if _, e := w.keep(0, "check", "--refs-in", w.write("r2.md", out)); strings.Contains(e, "failed") {
		t.Error(e)
	}
}

func TestMustSayWholeWords(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	for i, x := range []struct {
		say, printed string
		want         int
	}{
		{"known: 21", "unknown: 21", 3}, {"rows: 5", "rows: 5k", 3}, {"known: 21", "known: 21", 0}, {"rows: 5", "rows: 5条", 0}, {"rows: 5", "共rows: 5 ", 0},
		{"row", "rows", 3}, {"KNOWN", `{"t":"a\nKNOWN"}`, 0}, {"KNOWN", "KNOWN_ID", 0}, {"été", "l'été", 0}, {"té", "été", 3}, {"已知", "都已知道", 0}, {"rows: 5", "rows: 5, rows: 6", 0},
	} {
		w.keep(x.want, "run", "work", "--name", fmt.Sprintf("m%d.txt", i), "--must-say", x.say, "--", "printf", "%s\n", x.printed)
	}
	_, e := w.keep(3, "run", "work", "--name", "z.txt", "--must-say", "total", "--", "echo", "hello")
	w.has(e, `exit 0, but what it printed does not have "total"`)
	if strings.Contains(e, "FAILED: exit 0") {
		t.Error(e)
	}
}

func TestOnlyAZero(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	for i, x := range []struct {
		printed string
		warned  bool
	}{{"0", true}, {"a.txt:0\nb.txt:0", true}, {"10", false}, {"a.txt:0\nb.txt:3", false}, {"0.5", false}, {"rows: 0 of 7", false}} {
		_, e := w.keep(0, "run", "work", "--refs", "--name", fmt.Sprintf("m%d.txt", i), "--", "printf", "%s\n", x.printed)
		if strings.Contains(e, "printed only 0") != x.warned {
			t.Error(i, e)
		}
	}
	_, e := w.keep(0, "run", "work", "--name", "k.txt", "--must-say", "0", "--", "echo", "0")
	if strings.Contains(e, "printed only 0") {
		t.Error(e)
	}
}

func TestDeclareSaysWhatWillNotWork(t *testing.T) { // INV-32
	w := newWorld(t)
	_, e := w.keep(0, "declare", "a", "--kind", "files", "--what", "x", "--who", "me", "--every", "7d", "--quiet", "3d")
	w.has(e, "quiet 3d is shorter than every 7d")
	_, e = w.keep(0, "declare", "b", "--kind", "files", "--what", "x", "--who", "me", "--every", "1d", "--quiet", "3d")
	if e != "" && strings.Contains(e, "quiet") {
		t.Error(e)
	}
	_, e = w.keep(0, "declare", "c", "--kind", "files", "--what", "x", "--who", "me", "--every", "none")
	w.has(e, "every is none")
	w.keep(0, "put", "c", w.write("in/x.txt", "x\n"))
	if _, e = w.keep(0, "check", "c"); strings.Contains(e, "every is none") {
		t.Error(e)
	}
}

func TestTheRightNameComesFirst(t *testing.T) {
	w := newWorld(t)
	for _, n := range []string{"alpha", "statements-venmo", "wechat", "wechat-media"} {
		w.keep(0, "declare", n, "--kind", "files", "--what", "x", "--who", "me", "--every", "none")
	}
	for asked, first := range map[string]string{"wehcat": "wechat", "venmo": "statements-venmo", "wechat-medai": "wechat-media"} {
		_, e := w.keep(4, "latest", asked)
		w.has(e, "Did you mean "+first)
	}
	_, e := w.keep(4, "latest", "zzzzzz")
	if strings.Contains(e, "Did you mean") {
		t.Error(e)
	}
}

func TestLabelsOfEachSection(t *testing.T) { // INV-28
	w := newWorld(t)
	w.papers()
	out, _ := w.keep(0, "put", "work", "--refs", w.write("in/a.txt", "one\n"))
	line := strings.TrimSpace(out)
	other := "keep:work/zz.txt"
	for n, x := range map[string]struct {
		text string
		uses []int
	}{
		"below, sections":  {"# A\nIt is so [k1].\n## Sources\n- [k1] " + line + "\n# B\nNot this [k1].\n## Sources\n- [k1] " + other + "\n", []int{2}},
		"below, flat":      {"## A\nIt is so [1].\n## Sources\n[1] " + line + "\n## B\nNot this [1].\n## Sources\n[1] " + other + "\n", []int{2}},
		"above":            {"[k1] " + line + "\nIt is so [k1].\n\n[k1] " + other + "\nNot this [k1].\n", []int{2}},
		"code and links":   {"So [1].\n`x = row[1]`\n`row[1].name`\nsee `a[1]`\n[1](https://example.org)\n```\nrow[1]\n```\nAnd [1] too, as they said[1].\n\n[1] " + line + "\n", []int{1, 9}},
		"other brackets":   {"是这样【k1】。\n\n【k1】 " + line + "\n", []int{1}},
		"next source line": {"So [k1].\n\n- [k1] " + other + "\n- " + line + "\n", nil},
		"right below":      {"So [k1].\n\n[k1] " + other + "\n" + line + "\n[k2] " + other + "\nNot [k2].\n", []int{1}},
	} {
		found, _ := citing(t, w, 0, line, w.write("r.md", x.text))
		var got []string
		for _, l := range found {
			if strings.Contains(l, "[uses ") {
				got = append(got, strings.Split(l[strings.Index(l, "r.md:")+5:], ":")[0])
			}
		}
		want := strings.Trim(fmt.Sprint(x.uses), "[]")
		if strings.Join(got, " ") != want {
			t.Errorf("%s: got %v, want %s\n%s", n, got, want, strings.Join(found, "\n"))
		}
	}
}

func TestRecordsAreOnlyCounted(t *testing.T) { // INV-28
	w := newWorld(t)
	w.papers()
	out, _ := w.keep(0, "put", "work", "--refs", "--under", "x/visa", w.write("in/page.html", "one\n"))
	line := strings.TrimSpace(out)
	w.keep(0, "put", "work", "--refs", "--under", "x/tax", w.write("in2/page.html", "two\n"))
	w.write("d/events.jsonl", `{"a":"`+line+`"}`+"\n"+`{"a":"`+line+`"}`+"\n")
	w.write("d/sub/n.md", line+` says "the fee is 120 dollars"`+"\n")
	so, e := w.keep(0, "check", "--citing", line, "--refs-in", w.p("d"), w.p("d/sub"), w.p("d"))
	if strings.Contains(so, "events.jsonl") || !strings.Contains(so, "n.md:1") {
		t.Error(so)
	}
	w.has(e, "in records: 2 places in 1 files: ")
	w.has(e, "-e visa")
	w.has(e, "-e 'the fee is 120 dollars'")
	i := strings.LastIndex(e, " -- ")
	if i < 0 || len(strings.Fields(e[i+4:])) != 1 || strings.Contains(e, "-e page.html") {
		t.Error(e)
	}
	so, _ = w.keep(0, "check", "--json", "--citing", line, "--refs-in", w.p("d"))
	if strings.Count(so, "events.jsonl") != 2 {
		t.Error(so)
	}
	so, _ = w.keep(0, "check", "--citing", line, "--refs-in", w.p("d/events.jsonl")) // asked for by name
	w.has(so, "events.jsonl:2")
}

func TestNothingIsSaidInPlainWords(t *testing.T) { // INV-32
	w := newWorld(t)
	w.december(1)
	w.daily("bank", "--quiet", "3d")
	w.putDay("bank", 1)
	w.december(2)
	out, _ := w.keep(0, "put", "bank", "--nothing", "--covers", "2026-12-02")
	w.has(out, "on record: nothing new for 2026-12-02. After more than 3d of that in a row it rings (quiet 3d)")
	w.december(6)
	w.keep(0, "put", "bank", "--nothing", "--covers", "2026-12-03..2026-12-06")
	_, e := w.keep(1, "check", "bank")
	for _, l := range strings.Split(e, "\n") {
		if strings.Contains(l, "explained:") && strings.Contains(l, "changed:") {
			t.Error(l)
		}
	}
	w.has(e, "under changed:")
}

func TestNobodyLooksForLoginsUnlessAsked(t *testing.T) { // INV-17
	w := newWorld(t)
	w.logins = ""
	w.papers()
	f := w.write("in/c.txt", "GITHUB_TOKEN="+known()["github"]+"\n-----BEGIN PRIVATE"+" KEY-----\n"+made("", 64, anyChar)+"\n")
	quiet := func(e string) {
		t.Helper()
		if strings.Contains(e, "login") {
			t.Error(e)
		}
	}
	_, e := w.keep(0, "put", "work", f)
	quiet(e)
	_, e = w.keep(0, "run", "work", "--name", "o.txt", "--", "cat", f)
	quiet(e)
	_, e = w.keep(0, "run", "work", "--name", "s.txt", "--", "sh", w.write("in/s.sh", "TOKEN="+known()["github"]+"\necho hi\n"))
	quiet(e)
	_, e = w.keep(0, "check", "work")
	quiet(e)
	w.keep(1, "run", "work", "--name", "l.txt", "--", "echo", "--token="+known()["github"]) // the command line is always looked at
	w.rewrite("root/work/source.yaml", "zone: ", "logins: sure\nzone: ")
	w.keep(1, "put", "work", f)
}
