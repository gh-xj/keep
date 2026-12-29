package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"github.com/gh-xj/keep/internal/citetext"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func (w *world) mail() {
	w.Helper()
	w.keep(0, "declare", "mail", "--what", "m", "--who", "x", "--kind", "rows", "--every", "none", "--quiet", "none", "--id", "id", "--time", "ts")
}

const stamp = `,"ts":"2026-12-26T19:00:00Z"}` + "\n"

func TestARowBelongsToItsObject(t *testing.T) { // INV-20
	w := newWorld(t)
	w.mail()
	ann := strings.TrimSpace(firstRef(w.keep(0, "put", "mail", "--refs", w.write("ann.jsonl", `{"id":"a","n":1`+stamp), w.write("bob.jsonl", `{"id":"b","n":2`+stamp))))
	for _, wrong := range []string{"/bob#", "/nobody#"} { // somebody else's words, or a name with a mistake
		bad := strings.Replace(ann, "/ann#", wrong, 1)
		w.keep(1, "check", "--refs-in", w.write("r.md", bad))
		_, e := w.keep(1, "latest", bad)
		w.has(e, ann)
	}
	w.keep(0, "check", "--refs-in", w.write("r.md", ann))
	w.keep(0, "check", "--refs-in", w.write("r.md", strings.Replace(ann, "keep:mail/", "keep:elsewhere/", 1))) // a source that is not known here
}

func TestCitedAndVoid(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.mail()
	row := strings.TrimSpace(firstRef(w.keep(0, "put", "mail", "--refs", w.write("ann.jsonl", `{"id":"a","n":1`+stamp))))
	file := strings.TrimSpace(firstRef(w.keep(0, "put", "work", "--refs", w.write("a.txt", "one"))))
	w.edit("mail", "void:\n  - {arrival: 1, why: wrong}\n")
	w.edit("work", "void:\n  - {arrival: 1, why: wrong}\n")
	for _, ref := range []string{row, file} {
		out, _ := w.keep(1, "check", "--refs-in", w.write("r.md", ref))
		w.has(out, "calls void")
		out, e := w.keep(0, "latest", ref) // the bytes are there, and whoever asks for them gets them
		w.has(e, "void")
		if out == "" {
			t.Fatal("nothing came")
		}
	}
	w.keep(0, "put", "mail", w.p("ann.jsonl")) // seen again, in one that counts
	w.keep(0, "check", "--refs-in", w.write("r.md", row))
}

func TestTimesWithAnOffset(t *testing.T) {
	w := newWorld(t)
	w.mail()
	row := func(ts string) string { return `{"id":"a` + ts + `","ts":"` + ts + `"}` + "\n" }
	var good string
	for _, ts := range []string{"2026-12-25T17:06:00-0800", "2026-12-25 17:06:00-08:00", "2026-12-25 17:06:00 -08:00", "2026-12-25 17:06:00 -0800", "2026-12-25 17:06:00Z", "2026-12-25 17:06:00.123 +0000"} {
		good += row(ts)
	}
	w.keep(0, "put", "mail", w.write("good.jsonl", good))
	for _, ts := range []string{"2026-12-25 17:06:00 XST", "2026-12-25 17:06:00 CST", "12/11/2026 10:00"} { // nobody can tell which
		_, e := w.keep(3, "put", "mail", w.write("x.jsonl", "\n"+row("2026-12-25T17:06:00Z")+row(ts)))
		w.has(e, "file 1 of 1, line 3: ")
		w.has(e, `"ts"`)
		if strings.Contains(e, ts) {
			t.Fatal("a value was printed")
		}
	}
	_, e := w.keep(3, "put", "mail", "--dry-run", w.write("y.jsonl", `{"ts":"2026-12-25T17:06:00Z"}`+"\n"))
	w.has(e, `file 1 of 1, line 1: no "id"`)
	_, e = w.keep(3, "put", "mail", w.write("z.jsonl", "{broken\n"))
	w.has(e, "file 1 of 1, line 1: it is not JSON")
}

func TestDeclareWhenTheFolderIsGone(t *testing.T) { // INV-28
	w := newWorld(t)
	w.set("none")
	if err := os.Rename(w.p("root/bank"), w.p("away")); err != nil {
		t.Fatal(err)
	}
	again := []string{"declare", "bank", "--what", "statements", "--who", "finance", "--kind", "files", "--every", "none"}
	_, e := w.keep(1, again...)
	w.has(e, w.p("cfg/sources.yaml"))
	w.has(e, "attach")
	if _, err := os.Stat(w.p("root/bank")); err == nil || strings.Contains(e, "edited by hand") {
		t.Fatal(e)
	}
	w.write("cfg/sources.yaml", "bank: /Volumes/no such disk/keep/bank\n")
	_, e = w.keep(1, again...)
	w.has(e, "not attached")
}

func TestWhoCites(t *testing.T) { // INV-20
	w := newWorld(t)
	line, sum := w.kept()
	w.mail()
	row := strings.TrimSpace(firstRef(w.keep(0, "put", "mail", "--refs", w.write("ann.jsonl", `{"id":"a","n":1`+stamp+`{"id":"b","n":2`+stamp))))
	w.write("d/one.md", "x\nIt costs 5 ("+line+")\n")
	w.write("d/two.md", line+"\nsee keep:work/a.txt again\n")
	w.write("d/other.md", "keep:oldname/b.txt sha256:"+sum+"\nkeep:work/a.txt sha256:123\n")
	w.write("d/row.md", row+"\n")
	who := func(want int, ref string, more ...string) (string, string) {
		w.Helper()
		return w.keep(want, append([]string{"check", "--citing", ref, "--refs-in"}, append(more, w.p("d"))...)...)
	}
	out, e := who(0, line)
	for _, want := range []string{"one.md:2: It costs 5", "two.md:1: ", "two.md:2: [without a hash] see keep:", "other.md:1: [under another name] ", "other.md:2: [with another hash] "} {
		w.has(out, want)
	}
	if strings.Count(out, "\n") != 5 {
		t.Fatal(out)
	}
	w.has(e, "cited in 5 places, in 3 of the 4 files that were read")
	w.has(e, "says so without citing it")
	out, _ = who(0, "keep:mail/ann") // an object stands for its rows
	w.has(out, "row.md:1: ")
	out, _ = who(0, row)
	w.has(out, "row.md:1: ")
	b, _ := w.keep(0, "latest", "mail", "ann#b", "--refs")
	_, e = who(1, strings.TrimSpace(b)) // the other row
	w.has(e, "NOT FOUND in the 4 files that were read, which does not show that nothing cites it")
	out, _ = who(0, "keep:work/a.txt")
	w.has(out, "one.md:2: ")

	w.write("d/.hid/x.md", line)
	_, e = who(1, strings.TrimSpace(b)) // not simply no
	w.has(e, "NOT everything was looked at")
	w.has(e, "/.hid")
	_, e = who(4, "keep:work/a.txt sha256:"+strings.Repeat("0", 16)) // a mistake in the question is no answer
	w.has(e, "nothing that is kept has that hash")
	who(4, "keep:work/nosuch.txt")
	who(2, "work/a.txt")
	w.keep(2, "check", "--citing", line) // where?
	who(4, line, w.p("nosuchfile"))
	out, _ = w.keep(0, "check", "--json", "--citing", line, "--refs-in", w.p("d"))
	w.has(out, `"line":2,"how":"","text":"It costs 5`)
}

// What put says about a period is what check makes of it.
func TestPutSaysWhatThePeriodIsWorth(t *testing.T) { // INV-13
	w := newWorld(t)
	w.set("none")
	a := w.write("in/a.pdf", "november")
	w.keep(0, "put", "bank", "--covers", "none", a)
	out, _ := w.keep(0, "put", "bank", "--covers", "2026-11", a) // the first period it proves
	if strings.Contains(out, "does not show") || strings.Contains(out, "counts only") {
		t.Fatal(out)
	}
	for _, more := range [][]string{{a}, {"--nothing"}} {
		out, _ = w.keep(0, append([]string{"put", "bank", "--dry-run", "--covers", "2026-10"}, more...)...)
		w.has(out, "does not show that 2026-10 is there")
		w.has(out, map[bool]string{true: "quiet: 3d", false: "--covers none"}[more[0] == "--nothing"])
	}
	out, _ = w.keep(0, "put", "bank", "--covers", "2026-12", w.write("in/b.pdf", "half a month"))
	w.has(out, "2026-12 counts only up to 2026-12-26 12:00, when it was read")
	out, _ = w.keep(0, "put", "bank", "--covers", "2026-09", "--failed", "x", w.write("in/c.pdf", "c"))
	w.has(out, "fills no period")
}

// A period that was read before it was over does not vouch for the rest of it.
func TestAPeriodReadTooEarly(t *testing.T) { // INV-13
	w := newWorld(t)
	w.set("none")
	w.keep(0, "put", "bank", "--covers", "2026-10", "--taken", "2026-10-10", w.write("in/a.pdf", "ten days"))
	w.keep(0, "put", "bank", "--covers", "2026-11", "--taken", "2026-12-02", w.write("in/b.pdf", "november"))
	out, _ := w.keep(1, "check", "bank")
	w.has(out, "no data from 2026-10-1")
	w = newWorld(t)
	w.set("none")
	w.keep(0, "put", "bank", "--covers", "2026", "--taken", "2026-01-02", w.write("in/a.pdf", "a year, read in January"))
	w.keep(0, "put", "bank", "--covers", "2026-11", "--taken", "2026-12-02", w.write("in/b.pdf", "november"))
	out, _ = w.keep(1, "check", "bank")
	w.has(out, "no data from 2026-01-0")
}

// An old file handed over again and again is no look at the source.
func TestTheSameOldFileIsNoLook(t *testing.T) { // INV-12
	w := newWorld(t)
	w.set("1d")
	a := w.write("in/a.pdf", "old")
	for range 8 {
		w.keep(0, "put", "bank", "--covers", "none", "--taken", "2026-12-20", a)
	}
	out, _ := w.keep(1, "check", "bank")
	w.has(out, "nobody looked since 2026-12-20")
}

// "Cited nowhere" is taken for leave to change something, so every way to write a citation has to be found.
func TestCitingFindsEveryWayToWriteIt(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.mail()
	refs := func(name, body string) string {
		return strings.TrimSpace(firstRef(w.keep(0, "put", "work", "--refs", w.write(name, body))))
	}
	a, sum := refs("a.txt", "one"), ""
	ch, _, _ := refs("ch 1.txt", "chapter"), refs("scan(1)", "scan"), refs("it's.txt", "its")
	w.keep(0, "put", "work", w.write("b.txt", "one")) // the same bytes: --refs gives the line of a.txt
	_, sum, _ = strings.Cut(a, "sha256:")
	row := strings.TrimSpace(firstRef(w.keep(0, "put", "mail", "--refs", w.write("ann.jsonl", `{"id":7,"n":1`+stamp))))
	whole := hash256("chapter")
	wrong := sum[:15] + map[bool]string{true: "1", false: "0"}[sum[15] == '0']
	for _, x := range []struct{ asked, text, how string }{
		{"keep:work/b.txt", a, "[under another name] "},
		{"keep:work/a.txt", "见（keep:work/a.txt）", "[without a hash] "}, {a, "见（keep:work/a.txt）", "[without a hash] "}, {a, "见keep:work/a.txt。", "[without a hash] "},
		{"keep:work/ch 1.txt", "see keep:work/ch 1.txt for it", "[without a hash] "}, {ch, "see keep:work/ch 1.txt for it", "[without a hash] "},
		{"keep:work/ch 1.txt", "keep:work/ch 1.txt (sha256:" + whole + ")", ""},
		{"keep:work/a.txt", "| keep:work/a.txt | sha256:" + sum + " |", ""}, {a, "`keep:work/a.txt` sha256:" + sum, ""}, {a, "**keep:work/a.txt** sha256:" + sum, ""},
		{a, "keep:work/b.txt (sha256:" + sum + ")", "[under another name] "}, {a, "keep:work/b.txt sha256:" + strings.ToUpper(sum), "[under another name] "},
		{a, sum + "  a.txt", "[only its hash] "}, {a, "Keep：work/a.txt", "[without a hash] "}, {a, a + " " + a, ""},
		{"keep:mail/ann#7", strings.Replace(row, "#7", "#7.0", 1), ""}, {row, strings.Replace(row, "#7", "#7.0", 1), ""}, {"keep:mail/ann", row, ""}, {"keep:mail/ann", "keep:mail/ann#7", "[without a hash] "},
		{ch, "keep:work/ch\n1.txt sha256:" + whole, ""}, {"keep:work/ch 1.txt", "> keep:work/ch\n> 1.txt is it", "[without a hash] "},
		{"keep:work/scan(1)", "keep:work/scan(1)", "[without a hash] "}, {"keep:work/it's.txt", "keep:work/it's.txt", "[without a hash] "},
		{a, "keep:work/a.txt sha256:" + wrong, "[with another hash] "}, {"keep:work/a.txt", "keep:work/a.txt sha256:" + sum[:9], "[with another hash] "},
		{a, a + "\r\n", ""}, {a, "x\nkeep:work/a.txt\n  sha256:" + sum, ""},
	} {
		out, _ := w.keep(0, "check", "--citing", x.asked, "--refs-in", w.write("r.md", x.text))
		if _, rest, ok := strings.Cut(out, ": "); !ok || strings.Count(out, "\n") != 1 || !strings.HasPrefix(rest, x.how) || x.how == "" && strings.HasPrefix(rest, "[") {
			t.Errorf("%s in %q: %s", x.asked, x.text, out)
		}
	}
	newer := refs("a.txt", "two")
	refs("ch", "short")
	for _, x := range [][2]string{{a, newer}, {newer, a}, {a, "keep:work/a.txt.bak and keep:work/a.txt/b"}, {"keep:work/ch", ch}, {a, ch}, {row, "keep:mail/ann#77"}, {"keep:mail/ann", "keep:mail/anna#7"}} {
		out, _ := w.keep(1, "check", "--citing", x[0], "--refs-in", w.write("r.md", x[1]))
		if out != "" {
			t.Errorf("%s in %q: %s", x[0], x[1], out)
		}
	}
	out, _ := w.keep(0, "check", "--citing", "keep:work/a.txt", "--refs-in", w.write("r.md", a+"\n"+newer)) // every version
	if strings.Count(out, "\n") != 2 {
		t.Error(out)
	}
	w.keep(2, "check", "--citing", "", "--refs-in", w.p("r.md")) // an empty variable in a script
	w.keep(2, "check", "--citing", "")
}

// Programs and formats write a citation in their own way; the blind attempt to fool the search found these.
func TestCitingSeesThroughWhatAFormatDoes(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.mail()
	refs := func(folder, name, body string) string {
		return strings.TrimSpace(firstRef(w.keep(0, "put", "work", "--under", folder, "--refs", w.write(name, body))))
	}
	page := refs("visa/fees", "page_1.html", "fee 120")
	_, sum, _ := strings.Cut(page, "sha256:")
	zh, cafe, qa := refs("签证", "费用（最终版）.txt", "zh"), refs("café", "résumé.txt", "cafe"), refs("my books", "Q&A 'x'.txt", "qa")
	row := strings.TrimSpace(firstRef(w.keep(0, "put", "mail", "--refs", w.write("ann.jsonl", `{"id":"v1","n":1`+stamp))))
	name := "keep:work/visa/fees/page_1.html"
	js := func(s string) string { b, _ := json.Marshal(map[string]string{"text": s}); return string(b) }
	for _, x := range []struct{ asked, text, how string }{
		{name, js("Fee is 120.\n" + name + "\nnext"), "without a hash"},
		{page, js("Fee is 120.\n" + page), ""},
		{name, js("see \"" + name + "\" so"), "without a hash"},
		{name, js(js("Fee.\n" + name + "\nnext")), "without a hash"}, // a transcript holds the JSON of another program
		{name, strings.ReplaceAll(js(name), "/", `\/`), "without a hash"},
		{"keep:work/签证/费用（最终版）.txt", `{"a":"keep:work/\u7b7e\u8bc1/\u8d39\u7528\uff08\u6700\u7ec8\u7248\uff09.txt"}`, "without a hash"},
		{"keep:work/签证/费用（最终版）.txt", "keep:work/签证/费用(最终版).txt", "without a hash"},
		{"keep:work/签证/费用（最终版）.txt", "见 keep:work/签证/费用\n（最终版）.txt", "without a hash"},
		{zh, "x\n" + zh, ""},
		{"keep:work/café/résumé.txt", "keep:work/cafe\u0301/re\u0301sume\u0301.txt", "without a hash"},
		{cafe, `keep:work/caf\303\251/r\303\251sum\303\251.txt`, "without a hash"},
		{"keep:work/my books/Q&A 'x'.txt", "keep:work/my%20books/Q%26A%20%27x%27.txt", "without a hash"},
		{qa, "keep:work/my&nbsp;books/Q&amp;A &#39;x&#x27;.txt", "without a hash"},
		{qa, "keep:work/my books/Q&A ‘x’.txt", "without a hash"},
		{name, strings.ReplaceAll(name, "_", `\_`), "without a hash"},
		{name, "_" + name + "_", "without a hash"},
		{name, "keep: `work/visa/fees/page_1.html`", "without a hash"},
		{name, `keep: "work/visa/fees/page_1.html"`, "without a hash"},
		{name, "keep:work/visa/fees/<b>page_1.html</b>", "without a hash"},
		{name, "<tr><td>" + name + "</td><td>" + sum + "</td></tr>", ""},
		{name, "| " + name + " | " + sum + " |", ""},
		{name, "keep:work/visa/\n  fees/page_1.html is it", "without a hash"},
		{name, "keep latest work visa/fees/page_1.html", "without a hash"},
		{"keep:mail/ann#v1", "`keep latest mail 'ann#v1' --refs`", "without a hash"},
		{page, "https://x.example/?ref=" + strings.NewReplacer(":", "%3A", " ", "%20").Replace(page), ""},
		{page, "https://x.example/?h=sha256%3A" + hash256("fee 120"), "only its hash"},
		{page, "sha256:" + sum[:9] + "=\n" + sum[9:], "only its hash"},
		{page, "sha256:" + sum[:8] + "</b>" + sum[8:], "only its hash"},
		{page, "sha256:" + sum[:8] + "\u200b" + sum[8:], "only its hash"},
		{page, "all of it rests on keep:work/visa/fees/.", "the folder or object it is in"},
		{row, "the chat keep:mail/ann says so", "the folder or object it is in"},
		{"keep:work/visa/fees/", "all of keep:work/visa/fees is old", "without a hash"},
		{name, name + " and once more " + page, ""}, // one line, one place
		{qa, `keep:work/my\ books/Q\&A\ \'x\'.txt`, "without a hash"}, {name, "keep latest \\\n  work \\\n  visa/fees/page_1.html", "without a hash"},
		{name, name + `\\ x`, "without a hash"}, {name, name + "/", "without a hash"},
		{name, "keep\u00a0: work/visa/fees/page_1.html", "without a hash"}, {name, "all from keep:work/visa/fees", "the folder or object it is in"},
	} {
		want := 0
		if x.how == citetext.Whole {
			want = 1 // it is said, and cites nothing
		}
		out, _ := w.keep(want, "check", "--json", "--citing", x.asked, "--refs-in", w.write("r.md", x.text))
		var p struct {
			Line int
			How  string
		}
		if err := json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[0]), &p); err != nil || p.How != x.how || p.Line != 1 && !strings.HasPrefix(x.text, "x\n") {
			t.Errorf("%s in %q: %s", x.asked, x.text, out)
		}
	}
	for _, x := range [][2]string{{name, "keep:work/visa/fees/other.html"}, {name, "keep:work/visa/feeshop is"}, {row, "keep:mail/ann#v2 and keep:mail/anna"}, {name, "upkeep:work/visa/fees/page_1.html"}, {page, "keep:work/visa/fees/page_1.htmlx"}} {
		if out, _ := w.keep(1, "check", "--citing", x[0], "--refs-in", w.write("r.md", x[1])); out != "" {
			t.Errorf("%s in %q: %s", x[0], x[1], out)
		}
	}
	w.keep(0, "put", "work", "--under", "other", w.write("same.html", "fee 120"))
	for asked, also := range map[string]string{page: "keep:work/other/same.html", "keep:work/other/same.html": name} { // --refs gives the first name only
		_, e := w.keep(1, "check", "--citing", asked, "--refs-in", w.write("r.md", "nothing"))
		w.has(e, "the same bytes are kept as 1: "+also)
	}
	out, _ := w.keep(0, "check", "--citing", page, "--refs-in", w.write("cr.txt", "a\rb\r"+page+"\r"))
	w.has(out, "cr.txt:3: "+page)
	out, _ = w.keep(0, "check", "--citing", page, "--refs-in", w.write("long.jsonl", strings.Repeat("x", 5000)+" "+page+" "+strings.Repeat("y", 5000)))
	w.has(out, page) // the piece of a long line that is shown is the one that matters
	for name, text := range map[string]string{
		"late.bin": strings.Repeat("x", 6000) + "\x00", "r.pdf": "%PDF-1.4\nplain", "gbk.txt": "\xb7\xd1\xd3\xc3 keep",
		"m.eml": "Content-Transfer-Encoding: base64\n\na2VlcA==\n",
	} {
		_, e := w.keep(1, "check", "--citing", page, "--refs-in", w.write("odd/"+name, text))
		w.has(e, "NOT everything was looked at")
		w.has(e, name)
		w.has(e, "in the 0 files that were read")
	}
	out, e := w.keep(0, "check", "--citing", page, "--refs-in", w.write("odd/both.txt", "\xb7\xd1 "+page)) // what can be read of it is
	w.has(out, page)
	w.has(e, "both.txt")
	w.has(e, "in 1 of the 1 files")
	w.has(e, "search for the file name")
}

func TestCitingSaysWhatItDidNotRead(t *testing.T) { // INV-20
	w := newWorld(t)
	line, _ := w.kept()
	w.write("d/u.md", "k\x00e\x00e\x00p\x00")
	w.write("out/r.md", line)
	w.write("d/plain.md", "nothing")
	for _, l := range [][2]string{{"out", "d/.work"}, {"nowhere", "d/broken.md"}} {
		if err := os.Symlink(w.p(l[0]), w.p(l[1])); err != nil {
			t.Fatal(err)
		}
	}
	w.write("d/.locked", line)
	if err := os.Chmod(w.p("d/.locked"), 0); err != nil {
		t.Fatal(err)
	}
	_, e := w.keep(1, "check", "--citing", line, "--refs-in", w.p("d"))
	for _, want := range []string{"in the 1 files that were read", "NOT everything was looked at", "u.md", ".work", "broken.md", ".locked"} {
		w.has(e, want)
	}
	out, _ := w.keep(1, "check", "--json", "--citing", line, "--refs-in", w.p("d"))
	w.has(out, `"not_read":[`)
	w.has(out, `"places":0`)
	out, _ = w.keep(1, "check", "--json", "--citing", line, "--refs-in", w.p("d/plain.md")) // all was read, and still it is no "nothing"
	w.has(out, `"files_read":1,"not_read":[],"note":"not found`)
	w.has(out, "does not show that nothing cites it")
	out, _ = w.keep(0, "check", "--citing", line, "--refs-in", w.p("out"), w.p("out/r.md")) // named twice
	if strings.Count(out, "\n") != 1 {
		t.Fatal(out)
	}
	w.edit("work", "") // the original is damaged: now the list is wanted most
	p, _ := filepath.Glob(w.p("root/work/arrivals/000001/files/*"))
	_ = os.Chmod(p[0], 0o600)
	if err := os.WriteFile(p[0], []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	out, _ = w.keep(0, "check", "--citing", line, "--refs-in", w.p("out"))
	w.has(out, "r.md:1: ")
}

func TestARowInADamagedSourceIsNotCalledVoid(t *testing.T) { // INV-20
	for _, harm := range []string{"seen/ann.txt", "", "record.json", "SHA256SUMS"} {
		w := newWorld(t)
		w.mail()
		f := w.write("ann.jsonl", `{"id":"a","n":1`+stamp)
		row := strings.TrimSpace(firstRef(w.keep(0, "put", "mail", "--refs", f)))
		w.keep(0, "put", "mail", f)
		w.edit("mail", "void:\n  - {arrival: 1, why: wrong}\n")
		p := w.p("root/mail/arrivals/000002/" + harm)
		_ = exec.Command("chmod", "-R", "u+w", w.p("root/mail/arrivals/000002")).Run()
		if harm == "seen/ann.txt" {
			_ = os.WriteFile(p, []byte("0000000000000000\n"), 0o600)
		} else if err := os.RemoveAll(p); err != nil {
			t.Fatal(err)
		}
		_, e := w.keep(0, "check", "--refs-in", w.write("r.md", row)) // check of the source says what is wrong with it
		if strings.Contains(e, "void") {
			t.Fatal(harm, e)
		}
	}
}

func TestPutNamesTheRightLineAndPeriod(t *testing.T) {
	w := newWorld(t)
	w.mail()
	w.set("none")
	_, e := w.keep(3, "put", "mail", "--dry-run", w.write("ann.jsonl", `{"id":"q","ts":"2026-12-20T10:00:00Z","reply":{"id":"x"}}`+"\n\n"+`{"id":"x"}`+"\n"))
	w.has(e, `line 3: no "ts"`)
	n := w.write("in/n.pdf", "november")
	w.keep(0, "put", "bank", "--covers", "2026-11", n)
	out, _ := w.keep(0, "put", "bank", "--covers", "2026-11", n) // the same again: check has that period
	if strings.Contains(out, "does not show") {
		t.Fatal(out)
	}
	out, _ = w.keep(0, "put", "bank", "--json", "--covers", "2026-11", n)
	w.has(out, `"covers":"2026-11"`)
	w.has(out, `"counts_up_to":"2026-12-01T`)
	good := ""
	for i, ts := range []string{"2026-12-25 17:06:00+00", "2026-12-25T17:06-0800", "2026-12-25 17:06-08:00", "2026-12-25T17:06:00 -0800", `2026-12-25T17:06:00\u002b00:00`} {
		good += fmt.Sprintf(`{"id":%d,"ts":"%s"}`+"\n", i, ts)
	}
	w.keep(0, "put", "mail", w.write("good.jsonl", good))
	if err := os.Remove(w.p("root/bank/source.yaml")); err != nil { // the arrivals are still there
		t.Fatal(err)
	}
	_, e = w.keep(1, "declare", "bank", "--what", "statements", "--who", "finance", "--kind", "files", "--every", "none")
	w.has(e, "source.yaml is gone")
	w.has(e, "declaration")
	if strings.Contains(e, "take the line") {
		t.Fatal(e)
	}
}

func hash256(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

// The four ways in docs/format.md to say that there was nothing new, as they are written there.
func TestNothingNewInFourWays(t *testing.T) { // INV-13
	day := func(d, name string) (w *world) {
		w = newWorld(t)
		w.set("31d")
		w.keep(0, "put", "bank", "--covers", d, w.write("in/"+name, d))
		return w
	}
	w := day("2026-12-23", "a.pdf")
	w.keep(0, "put", "bank", "--nothing", "--covers", "2026-12-24")
	w.keep(0, "put", "bank", "--covers", "2026-12-25", w.write("in/c.pdf", "c"))
	out, _ := w.keep(1, "check", "bank") // the way that does not work
	w.has(out, "no data from 2026-12-24 to 2026-12-24")
	w.edit("bank", `explained: [{from: 2026-12-24, to: 2026-12-24, why: "the bank was closed"}]`+"\n") // 4
	w.keep(0, "check", "bank")

	w = newWorld(t)
	w.set("1d")
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/a.pdf", "a")) // 1
	w.keep(0, "put", "bank", "--nothing")
	w.keep(0, "check", "bank")
	w = day("2026-12-23", "a.pdf")
	w.keep(0, "put", "bank", "--covers", "2026-12-24..2026-12-25", w.write("in/both.pdf", "both")) // 2
	w.keep(0, "check", "bank")
	w = day("2026-12-23", "a.pdf")
	w.keep(0, "put", "bank", "--covers", "2026-12-24", w.write("in/answer.json", `{"day":"2026-12-24","items":[]}`)) // 3
	w.keep(0, "put", "bank", "--covers", "2026-12-25", w.write("in/c.pdf", "c"))
	w.keep(0, "check", "bank")
}
