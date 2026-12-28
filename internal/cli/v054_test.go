package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Exit 1 without a word is no answer, whatever else lies in the folder.
func TestNothingToCheckIsAlwaysSaid(t *testing.T) { // INV-20
	w := newWorld(t)
	w.kept()
	for _, c := range []struct{ name, hidden string }{{"plain", ""}, {"keepfile", ".gitkeep"}, {"finder", ".DS_Store"}, {"hidden", ".work/x.md"}, {"link", "LINK"}} {
		w.write(c.name+"/x.md", "nothing")
		switch c.hidden {
		case "":
		case "LINK":
			if err := os.Symlink(w.p("plain"), w.p("link/to")); err != nil {
				t.Fatal(err)
			}
		default:
			w.write(c.name+"/"+c.hidden, "")
		}
		out, _ := w.keep(1, "check", "--refs-in", w.p(c.name))
		if !strings.Contains(out, "there is no citation in it") {
			t.Errorf("%s: %q", c.name, out)
		}
		out, _ = w.keep(1, "check", "--json", "--refs-in", w.p(c.name))
		var j struct {
			References *int
			Note       string
			Hidden     []string `json:"hidden_not_read"`
		}
		if err := json.Unmarshal([]byte(out), &j); err != nil || j.References == nil || *j.References != 0 || !strings.Contains(j.Note, "no citation") || (len(j.Hidden) > 0) != (c.name == "hidden") {
			t.Errorf("%s: %v %q", c.name, err, out)
		}
	}
	if err := os.Mkdir(w.p("empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, _ := w.keep(1, "check", "--refs-in", w.p("empty"))
	w.has(out, "there is no citation in it")
}

// What is handed over after a refusal comes where it would have come without one: behind what was stored before it.
func TestHandedOverInTheSameSecond(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	f := w.write("said.txt", "said\nnewer\n")
	w.clock("2026-12-26T20:00:00.2Z")
	w.keep(0, "add", "--source", "work", ".", "--name", "r.txt", "--", "echo", "older")
	w.clock("2026-12-26T20:00:00.7Z")
	out, _ := w.unstored("work", "--json", "--name", "r.txt", "--", "cat", f)
	w.clock("2026-12-26T20:00:05Z")
	pasted(t, sayRan(t, out).Put)
	out, _ = w.keep(0, "latest", "work", "r.txt")
	w.has(out, "newer")
}

// An answer is as old as its end, as it is when it is stored at once; another one may have been stored while it ran.
func TestHandedOverAfterALongRun(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	t.Setenv("KEEP_NOW", "")
	os.Unsetenv("KEEP_NOW")
	f := w.write("said.txt", "said\nnewer\n")
	keep := program().Path
	begun := time.Now()
	out, _ := w.keep(1, "add", "--source", "work", ".", "--json", "--name", "r.txt", "--", "sh", "-c", `KEEP_AS_PROGRAM=1 "$1" add --source work . --name r.txt -- echo older >&2; cat "$2"; chmod 500 "$3"`, "sh", keep, f, w.p("root/work"))
	_ = os.Chmod(w.p("root/work"), 0o700)
	if out == "" || time.Since(begun) > time.Minute {
		t.Fatal(out)
	}
	pasted(t, sayRan(t, out).Put)
	out, _ = w.keep(0, "latest", "work", "r.txt")
	w.has(out, "newer")
}

// 0 rows is not in "10 rows": a text that ends in a number ends where the number does.
func TestMustSayANumber(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	fill := strings.Repeat("x", 1<<16-3)
	for _, c := range []struct {
		say, must string
		want      int
	}{
		{"10 rows", "0 rows", 3}, {"0 rows", "0 rows", 0}, {"10 rows, then 0 rows", "0 rows", 0}, {"rows: 690", "rows: 69", 3}, {"rows: 69.", "rows: 69", 0},
		{"rows: 69.5", "rows: 69", 3}, {"1.0 rows", "0 rows", 3}, {"rows: 1,000", "rows: 1", 3}, {"rows: 1, 2", "rows: 1", 0}, {"rows: 1_000", "rows: 1", 3}, {"1'000 rows", "000 rows", 3}, {"rows: 1e6", "rows: 1", 3}, {"rows: 1 each", "rows: 1", 0}, {"1,000 rows", "000 rows", 3}, {"a10 rows", "rows", 0},
		{"on 2026-12-26", "2026", 0}, {fill + "10 rows", "0 rows", 3}, {fill + "x 0 rows", "0 rows", 0}, {fill + "\nrows: 690", "rows: 69", 3}, {fill[2:] + "\nrows: 69\n", "rows: 69", 0},
	} {
		w.keep(c.want, "add", "--source", "work", ".", "--name", "n.txt", "--must-say", c.must, "--", "cat", w.write("n", c.say))
	}
	for i := range 24 { // wherever the block ends
		at := "." + strings.Repeat("x", 1<<16-13+i)
		w.keep(3, "add", "--source", "work", ".", "--name", "n.txt", "--must-say", "0 rows", "--", "cat", w.write("n", at+" 10 rows"))
		w.keep(0, "add", "--source", "work", ".", "--name", "n.txt", "--must-say", "0 rows", "--must-say", ".", "--", "cat", w.write("n", at+" 0 rows"))
	}
}

// What was handed over still says which command printed it, and that it failed.
func TestHandedOverItKeepsItsCommand(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	f := w.write("said.txt", "said\nhalf\n")
	s := w.write("get it.sh", "cat \"$1\"\nchmod 500 \"$2\"\nexit 3\n")
	w.keep(0, "add", "--source", "work", ".", "--name", "a/rep.txt", "--", "echo", "good")
	out, _ := w.keep(1, "add", "--source", "work", ".", "--json", "--name", "a/rep.txt", "--", "sh", s, f, w.p("root/work"))
	_ = os.Chmod(w.p("root/work"), 0o700)
	pasted(t, sayRan(t, out).Put)
	ref, e := w.keep(0, "latest", "work", "failed/a/rep.txt", "--refs")
	w.has(e, "printed by a command that failed (exit 3): failed/a/rep.txt")
	var j struct {
		Origin string
		Notes  map[string]string
	}
	out, _ = w.keep(0, "latest", "work", "failed/a/rep.txt", "--json")
	if err := json.Unmarshal([]byte(out), &j); err != nil {
		t.Fatal(err)
	}
	if j.Origin != "" { // a folder that is to be deleted
		t.Error(j.Origin)
	}
	w.has(j.Notes["command"], "get it.sh")
	w.has(j.Notes["script"], "sha256:")
	_, e = w.keep(0, "latest", strings.TrimSpace(ref))
	w.has(e, "printed by a command that failed: exit 3")
	_, e = w.keep(0, "check", "--refs-in", w.write("r.md", ref))
	w.has(e, "printed by a command that failed: exit 3")
	out, e = w.keep(0, "latest", "work", "a/rep.txt")
	if out != "good\n" {
		t.Error(out)
	}
	w.has(e, "failed since")
	w.has(e, "failed/a/rep.txt")
	w.clock("2026-12-27T20:00:00Z")
	w.keep(0, "add", "--source", "work", ".", "--name", "a/rep.txt", "--", "echo", "mended")
	if _, e = w.keep(0, "latest", "work", "a/rep.txt"); strings.Contains(e, "failed") {
		t.Error(e)
	}
}

// An empty output looks the same when the question was wrong.
func TestNothingPrintedIsNotCited(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	for _, script := range []string{"true", "echo"} {
		out, e := w.keep(0, "add", "--source", "work", ".", "--name", "none.txt", "--", "sh", "-c", script)
		if strings.Contains(out, "keep:") {
			t.Error(out)
		}
		w.has(e, "no line to cite")
		w.has(e, "--must-say")
	}
	if _, e := w.keep(0, "add", "--source", "work", ".", "--name", "some.txt", "--", "echo", "x"); strings.Contains(e, "no line to cite") {
		t.Error(e)
	}
}

func TestTheRefusalSaysWhatIsLeft(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	f := w.write("said.txt", "said\n")
	_, e := w.unstored("work", "--name", "r.txt", "--", "cat", f)
	if rm, put := strings.Index(e, "rm -r "), strings.Index(e, "keep put "); put < 0 || rm < put {
		t.Error(e)
	}
	w.has(e, "denied. Nothing was stored.")
	if strings.Contains(e, "still lie") {
		t.Error("it speaks of its own output as of an earlier one")
	}
	_, e = w.unstored("work", "--name", "r.txt", "--", "sh", "-c", `cat "$1"; exit 1`, "sh", f)
	w.has(e, "does not take the place of a good one")
	if _, e = w.keep(0, "add", "--source", "work", ".", "--name", "fine.txt", "--", "echo", "fine"); strings.Contains(e, "still lie") {
		t.Error("add speaks of what others left", e)
	}
	_, e = w.keep(0, "check", "work") // two of them are left
	w.has(e, "still lie")
	w.has(e, "there: 2:")
	if err := os.RemoveAll(w.p("tmp")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.p("tmp"), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, e = w.keep(0, "check", "work"); strings.Contains(e, "still lie") {
		t.Error(e)
	}
}

func TestANameAfterALineBreakInAWord(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	for _, field := range []string{"password", "token", "api_key"} {
		_, e := w.keep(1, "add", "--source", "work", ".", "--name", "r.txt", "--", "printf", `x\n`+field+": "+madeUp+`\n`)
		w.has(e, `"`+field+`"`)
	}
}

// Whoever writes the name of a source as part of a path, or leaves it out, is told how it is written.
func TestHowItIsWritten(t *testing.T) {
	w := newWorld(t)
	w.papers()
	ref := strings.TrimSpace(firstRef(w.keep(0, "put", "work", "--under", "finance/W-1", "--refs", w.write("a.txt", "one"))))
	_, e := w.keep(4, "latest", "work/finance/W-1/a.txt")
	w.has(e, "keep latest work finance/W-1/a.txt")
	_, e = w.keep(4, "latest", "finance/W-1/a.txt")
	w.has(e, "keep latest work finance/W-1/a.txt")
	short := strings.Replace(ref, "keep:work/", "keep:", 1)
	if out, _ := w.keep(0, "latest", short); out != "one" { // the hash finds it
		t.Error(out)
	}
	_, e = w.keep(2, "latest", "keep:finance/W-1/a.txt")
	w.has(e, "keep latest work 'finance/W-1/a.txt'")
	_, e = w.keep(4, "check", "--citing", "keep:finance/W-1/a.txt", "--refs-in", w.write("r.md", "x"))
	w.has(e, "keep:work/finance/W-1/a.txt")
	_, e = w.keep(4, "check", "--citing", "keep:finance/W-1/", "--refs-in", w.p("r.md"))
	w.has(e, "keep:work/finance/W-1/")
	if _, e = w.keep(4, "latest", "nosuch/a.txt"); strings.Contains(e, "written") {
		t.Error(e)
	}
}

func citing(t *testing.T, w *world, want int, ref string, where ...string) (lines []string, e string) {
	t.Helper()
	out, e := w.keep(want, append([]string{"check", "--citing", ref, "--refs-in"}, where...)...)
	return strings.Split(strings.TrimSpace(out), "\n"), e
}

// The line with the citation is a footnote; what has to be corrected is where the footnote is used.
func TestCitingShowsWhereALabelIsUsed(t *testing.T) { // INV-20
	w := newWorld(t)
	line, _ := w.kept()
	w.write("d/n.md", strings.Join([]string{
		"It costs 5 [k1].", "Both say so [k1, k3], and [k1][k2] too.", "Not this [k11] nor arr[k2].", "- [x] done", "",
		"- [k1] " + line, "- [k2] keep:work/other.txt", "  [k3]: https://example.org"}, "\n"))
	w.write("d/f.md", "Yes[^1] and [^12].\n\n[^1]: "+line+"\n")
	w.write("d/box.md", "- [x] one\n- [x] "+line+"\n")
	w.write("d/two.md", "So it is [a].\n- [a] what the page says:\n  "+line+"\n")
	w.write("d/else.md", "Another one [k1].\n")
	out, e := citing(t, w, 0, line, w.p("d"))
	all := strings.Join(out, "\n")
	for _, want := range []string{"n.md:1: [uses [k1]] It costs", "n.md:2: [uses [k1]] Both", "n.md:6: - [k1]", "f.md:1: [uses [^1]] Yes", "two.md:1: [uses [a]] So"} {
		w.has(all, want)
	}
	if len(out) != 8 {
		t.Error(all)
	}
	w.has(e, "cited in 4 places, in 4 of the 5 files that were read; 4 more lines use the label")
	js, _ := w.keep(0, "check", "--json", "--citing", line, "--refs-in", w.p("d"))
	w.has(js, `"how":"uses [k1]"`)
	w.has(js, `"places":4`)
}

// A mail is often named by its number alone, and a page by its address.
func TestCitingByNumberAndAddress(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.mail()
	id, other := "1b7c"+"44d0e9a2f513", "1b7c"+"44d0e9a2f514"
	row := strings.TrimSpace(firstRef(w.keep(0, "put", "mail", "--refs", w.write("messages.jsonl", `{"id":"`+id+`","n":1`+stamp+`{"id":"`+other+`","n":2`+stamp))))
	name := "keep:mail/messages#" + id
	eml := "keep:work/x/refund-" + id + ".eml"
	w.keep(0, "put", "work", "--under", "x", w.write("refund-"+id+".eml", "a mail"))
	for _, ask := range []string{row, name, eml} {
		for text, how := range map[string]string{
			"sent (gmail:" + id + ")": "only its number", "- gmail-" + id + "+" + other + "-refund.eml": "only its number", "- new `" + id + "` (17:44)": "only its number",
			`evidence: "Shop email ` + id + `; the reply"`: "only its number", "| 08-05 | mail | " + id + " |": "only its number", `{"m":"gmail:` + id + `\nNext"}`: "only its number",
			"gmail:" + other: "", "x" + id: "", id + "0": "",
		} {
			out, e := w.keep(map[bool]int{true: 1, false: 0}[how == ""], "check", "--citing", ask, "--refs-in", w.write("r.md", "x\n"+text+"\n"))
			if how != "" && !strings.Contains(out, "r.md:2: ["+how+"]") || how == "" && out != "" {
				t.Errorf("%s in %s: %q %s", ask, text, out, e)
			}
		}
	}
	w.keep(0, "put", "work", "--under", "p", "--note", "from=https://www.example.org/en/fees.html", w.write("fees.html", "120"))
	w.keep(0, "put", "work", "--under", "q", "--note", "from=https://example.org/en/fees.html", w.write("fees-new.html", "150"))
	page := "keep:work/p/fees.html"
	for text, found := range map[string]bool{
		"see example.org/en/fees.html.": true, "https://www.example.org/en/fees.html": true, "<http://example.org/en/fees.html#top>": true, "https://example.org/en/fees.html?utm_source=1": true, "Example.org/en/fees.html": true,
		"example.org/en/fees.html5": false, "my-example.org/en/fees.html": false, "old.example.org/en/fees.html": false, "example.org": false, "example.org/en/fees.html/more": false,
	} {
		out, e := w.keep(map[bool]int{true: 0, false: 1}[found], "check", "--citing", page, "--refs-in", w.write("r.md", text))
		if found && !strings.Contains(out, "[only its address]") {
			t.Errorf("%s: %q", text, out)
		}
		w.has(e, "from the same address")
		w.has(e, "keep:work/q/fees-new.html")
	}
}

// keep latest mail messages is no citation of one of the messages.
func TestTheWholeIsNoCitationOfAPart(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.mail()
	row := strings.TrimSpace(firstRef(w.keep(0, "put", "mail", "--refs", w.write("messages.jsonl", `{"id":7,"n":1`+stamp))))
	w.keep(0, "put", "work", "--under", "fees", w.write("a.txt", "one"))
	w.write("d/n.md", "keep latest mail messages --json\nall of keep:mail/messages\nand keep:work/fees/\n")
	for _, ask := range []string{row, "keep:mail/messages#7", "keep:work/fees/a.txt"} {
		out, e := citing(t, w, 1, ask, w.p("d"))
		if out[0] != "" {
			t.Error(out)
		}
		w.has(e, "NOT FOUND in the 1 files")
		w.has(e, "name only the folder or object it is in, which cites no part of it: ")
		w.has(e, "n.md:")
	}
	js, _ := w.keep(1, "check", "--json", "--citing", row, "--refs-in", w.p("d"))
	w.has(js, `"places":0`)
	w.has(js, `"whole":2`)
	w.has(js, `"how":"the folder or object it is in"`)
	if out, _ := citing(t, w, 0, "keep:mail/messages", w.p("d")); len(out) != 2 {
		t.Error(out)
	}
	if out, _ := citing(t, w, 0, "keep:work/fees/", w.p("d")); len(out) != 1 {
		t.Error(out)
	}
}

func TestCitingWhatIsCutShort(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", "--under", "fin/W-1", w.write("instant-deposits.html", "one"))
	ask := "keep:work/fin/W-1/instant-deposits.html"
	for text, found := range map[string]bool{
		`"keep:work/fin/W-1/instant-dep…"`: true, "keep:work/fin/W-1/inst... and": true, `{"x":"keep:work/fin/W-1/instant\u2026"}`: true,
		"keep:work/fin/W-1/other…": false, "keep:work/...": false, "keep:work/fin/W-1/...": false,
	} {
		out, _ := w.keep(map[bool]int{true: 0, false: 1}[found], "check", "--citing", ask, "--refs-in", w.write("r.md", text))
		if found && !strings.Contains(out, "[cut short, may be it]") {
			t.Errorf("%s: %q", text, out)
		}
	}
}

// What was not looked at is said so that somebody reads it.
func TestCitingSaysWhatItPassedOver(t *testing.T) { // INV-20
	w := newWorld(t)
	line, _ := w.kept()
	w.write("d/a.html", line)
	for _, n := range []string{"a.pdf", "b.pdf", "c.pdf"} {
		w.write("d/"+n, "%PDF-1.7\n\x00")
	}
	for _, n := range []string{"1.png", "2.png", "x.pyc", "old.txt"} {
		w.write("d/"+n, "\x00\x01")
	}
	for _, n := range []string{".aaa", ".bbb", "z/.work"} {
		w.write("d/"+n+"/x.md", "x")
	}
	_, e := citing(t, w, 0, line, w.p("d"))
	w.has(e, "a.pdf (beside a file that cites it)")
	w.has(e, ".pdf: 3, .png: 2, .pyc: 1")
	w.has(e, "old.txt")
	if strings.Contains(e, "b.pdf") || strings.Contains(e, "1.png") {
		t.Error(e)
	}
	if work, other := strings.Index(e, "z/.work"), strings.Index(e, ".aaa"); work < 0 || other < work {
		t.Error(e)
	}
}

func TestCitingNothingNamesTheHiddenFirst(t *testing.T) { // INV-20
	w := newWorld(t)
	line, _ := w.kept()
	w.write("a b/x.md", "nothing")
	w.write("a b/.work/x.md", line)
	_, e := citing(t, w, 1, line, w.p("a b"))
	first := strings.SplitN(e[strings.Index(e, "NOT FOUND"):], "\n", 2)[0]
	w.has(first, ".work")
	_, search, ok := strings.Cut(e, "grep -rnIF ")
	if !ok {
		t.Fatal(e)
	}
	c := exec.Command("sh", "-c", "grep -rnIF "+strings.SplitN(search, "\n", 2)[0])
	b, err := c.CombinedOutput()
	if err != nil || !strings.Contains(string(b), ".work/x.md:1:") {
		t.Error(err, string(b), search)
	}
}

// Every empty file has the same bytes, which says nothing.
func TestCitingAnEmptyFile(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.keep(0, "add", "--source", "work", ".", "--name", "a.txt", "--", "true")
	w.keep(0, "add", "--source", "work", ".", "--name", "b.txt", "--", "true")
	sum := hash256("")[:16]
	w.write("d/x.md", "keep:work/b.txt sha256:"+sum+"\n")
	for _, ask := range []string{"keep:work/a.txt", "keep:work/a.txt sha256:" + sum} {
		if _, e := citing(t, w, 1, ask, w.p("d")); strings.Contains(e, "same bytes") {
			t.Error(e)
		}
		if out, _ := citing(t, w, 0, ask, w.write("y.md", "keep:work/a.txt sha256:"+sum)); strings.Contains(out[0], "[") {
			t.Error(out)
		}
	}
}

// A neighbour of the same case, or another original with the same number in its name, is not this one.
func TestANumberInAnotherCitation(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.mail()
	id := "1b7c" + "44d0e9a2f513"
	w.keep(0, "put", "work", "--under", "case-202612261200", w.write("other.html", "a"), w.write("m.eml", "b"))
	w.keep(0, "put", "work", w.write("mail-"+id+".eml", "c"), w.write("log-20261226103000.txt", "d"))
	w.keep(0, "put", "mail", w.write("messages.jsonl", `{"id":"`+id+`","n":1`+stamp))
	w.write("gone.md", "x")
	for _, x := range []struct {
		ask, text string
		want      int
	}{
		{"keep:work/case-202612261200/m.eml", "keep:work/case-202612261200/other.html", 1},
		{"keep:work/case-202612261200/m.eml", "keep latest work case-202612261200/", 1},
		{"keep:mail/messages#" + id, "keep:work/mail-" + id + ".eml", 1},
		{"keep:mail/messages#" + id, "keep:work/mistyped-" + id + ".eml", 0},
		{"keep:mail/messages#" + id, "keep:work/a.txt and gmail:" + id, 0},
		{"keep:work/log-20261226103000.txt", "backup 20261226103000", 1}, // a date is no number of its own
	} {
		w.keep(x.want, "check", "--citing", x.ask, "--refs-in", w.write("r.md", x.text))
	}
	line := "keep:work/mail-" + id + ".eml"
	began := time.Now()
	w.keep(0, "check", "--citing", line, "--refs-in", w.write("many.md", strings.Repeat(line+"\n", 100000)))
	if took := time.Since(began); took > 20*time.Second {
		t.Error("many citations took ", took)
	}
}

func TestAnAddressWithAnotherQuery(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", "--note", "from=https://example.org/search", w.write("s.html", "a"))
	w.keep(0, "put", "work", "--note", "from=https://example.org/wiki/%E8%B4%B9", w.write("f.html", "b"))
	for text, want := range map[string]int{"https://example.org/search?q=cat": 1, "https://example.org/search?utm_source=x": 0, "https://example.org/search?": 0} {
		w.keep(want, "check", "--citing", "keep:work/s.html", "--refs-in", w.write("r.md", text))
	}
	for _, text := range []string{"https://example.org/wiki/费", "https://example.org/wiki/%E8%B4%B9"} {
		w.keep(0, "check", "--citing", "keep:work/f.html", "--refs-in", w.write("r.md", text))
	}
}

func TestCitingMoreLabelsAndDots(t *testing.T) { // INV-20
	w := newWorld(t)
	line, _ := w.kept()
	for _, def := range []string{"| [k1] | " + line + " |", "([k1]) " + line, "[k1]. " + line, "[k1], " + line, "## [k1]\n" + line, "- [k1] a page\n  of today:\n  " + line, "[K1] " + line} {
		if out, _ := citing(t, w, 0, line, w.write("r.md", "So it is [k1].\n\n"+def+"\n")); !strings.Contains(out[0], "r.md:1: [uses [k1]]") {
			t.Errorf("%q: %s", def, out)
		}
	}
	if out, _ := citing(t, w, 0, line, w.write("r.md", "So it is [k1].\n- [k1] another\n- "+line+"\n")); len(out) != 1 {
		t.Error(out)
	}
	w.keep(0, "put", "work", "--under", "visa/2026", w.write("page.html", "p"))
	ask := "keep:work/visa/2026/page.html"
	for text, want := range map[string]int{"keep:work/visa/…/page.html": 0, "keep:work/visa/.../other.html": 1, "KEEP:WORK/visa/2026/pa...": 0, "keep latest work visa/2026/pa...": 0, "keep:work/visa/…": 1} {
		_, e := citing(t, w, want, ask, w.write("r.md", text))
		if text == "keep:work/visa/…" {
			w.has(e, "name only the folder")
		}
	}
}

// The door does not know every login, so the command line is not repeated where everybody reads it.
func TestTheRefusalDoesNotRepeatTheCommand(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	f := w.write("said.txt", "said\n")
	out, e := w.unstored("work", "--json", "--name", "r.txt", "--note", "command=mine", "--", "sh", "-c", `cat "$1"; exit 3`, "sh", f, "unheard-of-"+"value")
	if strings.Contains(out+e, "unheard-of-") {
		t.Error("the command line was printed: ", e)
	}
	j := sayRan(t, out)
	if info, err := os.Stat(j.Output + "/run.json"); err != nil || info.Mode().Perm() != 0o600 {
		t.Error(err)
	}
	pasted(t, j.Put)
	out, _ = w.keep(0, "latest", "work", "failed/r.txt", "--json")
	w.has(out, "unheard-of-")
	w.has(out, `"command":"mine"`)
	pasted(t, j.Delete)

	// a folder that only looks like one of those
	p := w.write("tmp/keep-2026/0/scans/a.txt", "a")
	w.keep(0, "put", "work", p)
	out, _ = w.keep(0, "latest", "work", "a.txt", "--json")
	w.has(out, "keep-2026/0/scans/a.txt")
	if _, e = w.keep(0, "add", "--source", "work", ".", "--name", "f.txt", "--", "echo", "f"); strings.Contains(e, "keep-2026") {
		t.Error(e)
	}
}

func TestHintsThatWork(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.mail()
	w.keep(0, "put", "work", "--under", "t", w.write("a b.txt", "ab"))
	w.keep(0, "put", "work", "--under", "failed", w.write("x/hand.txt", "2"))
	w.keep(0, "put", "work", w.write("hand.txt", "1"))
	w.clock("2026-12-26T21:00:00Z")
	w.keep(0, "put", "work", "--under", "failed", w.write("x/hand.txt", "3"))
	if _, e := w.keep(0, "latest", "work", "hand.txt"); strings.Contains(e, "failed since") {
		t.Error(e)
	}
	w.keep(0, "put", "mail", w.write("messages.jsonl", `{"id":7,"n":1`+stamp))
	for asked, hint := range map[string]string{"t/a b.txt": "keep latest work 't/a b.txt'", "work/t": "keep latest work t/", "mail/messages#7": "keep latest mail 'messages#7'"} {
		_, e := w.keep(4, "latest", asked)
		w.has(e, hint)
	}
	if _, e := w.keep(4, "ls", "t/a b.txt"); strings.Contains(e, "written") {
		t.Error(e)
	}
	_, e := w.keep(4, "latest", "keep:finance/x.html")
	w.has(e, `no source is called "finance"`)
}
