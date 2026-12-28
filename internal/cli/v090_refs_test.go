package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// usesIn gives the lines that are shown as a use of a label, and the number of all lines that are shown.
func usesIn(t *testing.T, w *world, line, text string) (uses string, all int, shown string) {
	t.Helper()
	found, _ := citing(t, w, 0, line, w.write("r.md", text))
	var got []string
	for _, l := range found {
		if strings.Contains(l, "[uses ") {
			got = append(got, strings.Split(l[strings.Index(l, "r.md:")+5:], ":")[0])
		}
	}
	return strings.Join(got, " "), len(found), strings.Join(found, "\n")
}

func TestTheWholeBlockUnderALabel(t *testing.T) { // INV-28
	w := newWorld(t)
	line, _ := w.kept()
	other := "keep:work/other.txt sha256:" + strings.Repeat("0", 16) + "\n"
	many := func(before string) string { return strings.Repeat(before+other, 6) }
	for name, x := range map[string]struct{ text, uses string }{
		"lines":                  {"So [k1].\n\n[k1] seven:\n" + many("") + line + "\n[k2] " + other + "Not [k2].\n", "1"},
		"points":                 {"So [k1].\n\n[k1] seven:\n" + many("- ") + "- " + line + "\n", "1"},
		"points further in":      {"So [k1].\n\n- [k1] seven:\n" + many("  - ") + "  - " + line + "\n- [k2] " + other + "Not [k2].\n", "1"},
		"points in points":       {"So [k1].\n\n- [k1] seven:\n  - three\n" + many("    - ") + "  - one\n    - " + line + "\n", "1"},
		"a remark between":       {"So [k1].\n\n[k1] seven:\n" + many("") + "and from the bank\n" + line + "\n", "1"},
		"quoted":                 {"So [k1].\n\n> - [k1] seven:\n" + many(">   - ") + ">   - " + line + "\n", "1"},
		"a table":                {"So [k1].\n\n| [k1] | seven |\n" + many("| | ") + "| | " + line + " |\n", "1"},
		"under a heading":        {"So [k1].\n\n## [k1]\n\n" + many("- ") + "- " + line + "\n", "1"},
		"after an empty line":    {"So [k1].\n\n[k1] " + other + "\n" + line + "\n", ""},
		"the next point":         {"So [k1].\n\n- [k1] one\n  - " + other + "- " + line + "\n", ""},
		"the next row":           {"So [k1].\n\n| [k1] | x |\n| b | " + line + " |\n", ""},
		"after a heading":        {"So [k1].\n\n[k1] " + other + "# B\n" + line + "\n", ""},
		"behind an empty line":   {"So [k1].\n\n- [k1] a page\n\n  " + line + "\n", "1"},
		"a footnote":             {"So [^k1].\n\n[^k1]:\n\n    " + line + "\n", "1"},
		"both forms":             {"[k1] " + line + "\nSo [k1].\n\n[^k1]: " + other + "So [k1], not [^k1].\nNot [^k1].\n", "2 5"},
		"two empty lines":        {"So [k1].\n\n- [k1] a page\n\n\n  " + line + "\n", ""},
		"of the point behind it": {"So [k1].\n\n- [k1] a page\n- b\n\n  " + line + "\n", ""},
		"a sentence later":       {"# S\n[k1] " + line + "\n\n# B\nSo [k1].\n\n[k1] was compared with:\n- " + other, "5"},
		"a sentence before":      {"# B\nSo [k1].\n\n[k1] was compared with:\n- " + other + "\n# S\n[k1] " + line + "\n", "2"},
		"a sentence above":       {"[k1] was compared with:\n- " + other + "\nSo [k1].\n\n# S\n[k1]\n" + line + "\n", "4"},
		"plain, two sections":    {"# A\nSo [k1].\n\n[k1] " + line + "\n\n# B\nNot [k1].\n\n[k1] " + other, "2"},
		"sections, one sentence": {"# A\nNo [k1].\n\n[k1] " + other + "\n# B\nSo [k1].\n\n[k1] two:\n" + line + "\n", "7"},
		"of another section":     {"# A\nSo [k1].\n## S\n[k1] two:\n" + line + "\n# B\nNot [k1].\n## S\n[k1] two:\n" + many(""), "2"},
	} {
		if got, _, shown := usesIn(t, w, line, x.text); got != x.uses {
			t.Errorf("%s: got %q, want %q\n%s", name, got, x.uses, shown)
		}
	}
}

func TestSeveralLabelsInOneBracket(t *testing.T) { // INV-28
	w := newWorld(t)
	line, _ := w.kept()
	defs := "\n[k1] keep:work/a1.txt\n[k2] " + line + "\n[k3] keep:work/a3.txt\n"
	for text, want := range map[string]string{
		"So [k1-k3].": "1", "So [k1–3].": "1", "So [k1 - k3].": "1", "So [k1, k2].": "1", "So [^k2].": "1", "So [^k1-^k3].": "1", "So 【k1~k3】.": "1", "[k1-k3] say so.": "1", "[k1, k2] say so.": "1",
		"So [k1, k3].": "", "So [k3-k9].": "", "So [k2-k9].": "", "`[k1-k3]`": "", "`[^k2]`": "", "```\nx[k1-k3]\n```": "", "So [k1-k3](a.md).": "", "So [k2](https://example.org).": "", "So [[k2]].": "", "So [[k1-k3]].": "", "So [k3-k1].": "",
	} {
		if got, _, shown := usesIn(t, w, line, text+"\n"+defs); got != want {
			t.Errorf("%q: got %q, want %q\n%s", text, got, want, shown)
		}
	}
	for def, text := range map[string]string{"[k1-k3] three:\nkeep:work/a.txt\n" + line: "So [k2].", "- [k1, k3] " + line: "So [k3].", "[^k1]: a page\n    " + line: "So [^k1].", "[^k1]: " + line: "So [k1]."} {
		if got, _, shown := usesIn(t, w, line, text+"\n\n"+def+"\n"); got != "1" {
			t.Errorf("%q: %q\n%s", def, got, shown)
		}
	}
	// numbers: a list of sources has them, and so has a measure
	nums := "\n[1] keep:work/a1.txt\n[2] " + line + "\n[3] keep:work/a3.txt\n"
	for text, want := range map[string]string{"So [1-3].": "1", "About 9 [2–12].": "", "On [2026-12-21].": "", "So [^2].": ""} {
		if got, _, shown := usesIn(t, w, line, text+"\n"+nums); got != want {
			t.Errorf("%q: got %q, want %q\n%s", text, got, want, shown)
		}
	}
	out, _ := citing(t, w, 0, line, w.write("r.md", "So [k1-k3].\n"+defs))
	w.has(out[0], "[uses [k2]] So [k1-k3].")
	for text, says := range map[string]bool{"So [k1-k9].": true, "So [k0-k3].": true, "So [k3-k9].": false, "`[k1-k9]`": false, "So [k1-k3].": false, "So [k7-k9].": false} {
		_, e := citing(t, w, 0, line, w.write("r.md", text+"\n"+defs))
		if strings.Contains(e, "r.md:1: "+strings.Trim(text, "So .`")+" is a range with an end that is no label here") != says {
			t.Errorf("%q: %s", text, e)
		}
	}
}

func TestMustSayAWholeLine(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	fill := strings.Repeat("x", 1<<16-20)
	for i, x := range []struct {
		say, printed string
		want         int
	}{
		{"\n批准\n", "批准\n", 0}, {"\n批准\n", "批准", 0}, {"\n批准\n", "a\n批准\nb\n", 0}, {"\n批准\n", "a\r\n批准\r\nb", 0},
		{"\n批准\n", "未批准\n", 3}, {"\n批准\n", "批准了\n", 3}, {"\n批准\n", "未批准\n批准了\n", 3}, {"\n批准\n", "未批准\n批准\n", 0},
		{"\n批准", "批准了", 0}, {"\n批准", "未批准", 3}, {"批准\n", "未批准", 0}, {"批准\n", "批准了\n", 3}, {"^批准$", "批准\n", 3},
		{"\n0\n", "10\n", 3}, {"\n0\n", "0\n", 0}, {"\na\nb\n", "a\nb", 0}, {"\n", "a", 3}, {"\n", "a\n", 0},
	} {
		_, e := w.keep(x.want, "add", "--source", "work", ".", "--name", fmt.Sprintf("m%d.txt", i), "--must-say", x.say, "--", "cat", w.write("said", x.printed))
		if strings.HasPrefix(x.say, "^") {
			w.has(e, `--must-say $'\nTEXT\n'`)
		}
	}
	for i := range 40 { // wherever the block ends
		at := fill + strings.Repeat("y", i)
		w.keep(0, "add", "--source", "work", ".", "--name", "n.txt", "--must-say", "\n批准\n", "--", "cat", w.write("said", at+"\n批准\nz"))
		w.keep(3, "add", "--source", "work", ".", "--name", "n.txt", "--must-say", "\n批准\n", "--", "cat", w.write("said", at+"批准\nz"))
	}
	_, e := w.keep(0, "add", "--source", "work", ".", "--name", "l", "--must-say", "\nok\n", "--", "printf", "first\nok\nlast\n")
	w.has(e, "is in the line: ok\n")
}

func TestStandardErrorIsOneNoteBesideTheCitation(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	_, e := w.keep(0, "add", "--source", "work", ".", "--name", "q", "--", "sh", "-c", "echo 5; printf 'one\ntwo\nthree\nfour\n' >&2")
	if strings.Count(e, "standard error") != 1 {
		t.Error(e)
	}
	w.has(e, "note: the command also wrote to standard error: one | two | three ... (4 lines). That is kept too, and cited by the line that has .stderr in it\n")
	if strings.Index(e, "standard error") < strings.Index(e, ": arrival ") {
		t.Error(e)
	}
	if _, e = w.keep(0, "add", "--source", "work", ".", "--name", "r", "--", "echo", "5"); strings.Contains(e, "standard error") {
		t.Error(e)
	}
}

func TestRefsInAProjectThatIsNotWhole(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("in/page.txt", "one\n")
	w.keep(0, "put", "work", f, "--under", "house/W-1")
	line := firstRef(w.keep(0, "latest", "work", "house/W-1/page.txt", "--refs"))
	stays := firstRef(w.keep(0, "put", "work", "--refs", f, "--under", "W-2"))
	w.project("house", "was: [work/house]", "main", "a")
	w.keep(0, "put", "house", f, "--under", "W-1")
	w.keep(0, "put", "house", w.write("in/new.txt", "n\n"), "--under", "W-1")
	r, s := w.write("r.md", line+"\n\n"+line+"\n"), w.write("s.md", stays+"\n")
	if _, e := w.keep(0, "check", "--refs-in", r); strings.Contains(e, "project") {
		t.Error(e)
	}
	if err := os.Rename(w.p("house/.keep/arrivals/"+w.numberIn("house")+"000002"), w.p("lost")); err != nil {
		t.Fatal(err)
	}
	_, e := w.keep(0, "check", "--refs-in", r)
	w.has(e, "r.md: note: the project house, where work/house has moved, could not be read whole, so something newer may be there; citations by the old name: 2\n")
	out, _ := w.keep(0, "check", "--refs-in", r, "--json")
	w.has(out, `"projects_not_whole":["house"]`)
	if out, e := w.keep(0, "check", "--refs-in", s); strings.Contains(out+e, "project") {
		t.Error(out, e)
	}
	w.Chdir(w.dir)
	if err := os.Rename(w.p("house"), w.p("elsewhere")); err != nil {
		t.Fatal(err)
	}
	_, e = w.keep(0, "check", "--refs-in", r)
	w.has(e, "the project house cannot be read now, and work/house may have moved there; citations by the old name: 2")
}
