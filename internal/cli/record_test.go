package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/gh-xj/keep/internal/store"
)

func record(w *world, folder string, n int) (path, text string) {
	w.Helper()
	path = filepath.Join(folder, "arrivals", fmt.Sprintf("%06d", n), "record.json")
	b, err := os.ReadFile(path)
	if err != nil {
		w.Fatal(err)
	}
	return path, string(b)
}

// rewrite changes a record as another version of keep would have written it, with .last to fit.
func rewrite(w *world, folder string, n int, change func(string) string) {
	w.Helper()
	path, was := record(w, folder, n)
	is := change(was)
	if is == was {
		w.Fatal("nothing changed in", was)
	}
	if err := os.Remove(path); err != nil {
		w.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(is), 0o400); err != nil {
		w.Fatal(err)
	}
	sum := func(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }
	lasts, _ := filepath.Glob(filepath.Join(folder, ".last*"))
	for _, l := range lasts {
		b, _ := os.ReadFile(l)
		if err := os.WriteFile(l, []byte(strings.Replace(string(b), sum(was), sum(is), 1)), 0o600); err != nil {
			w.Fatal(err)
		}
	}
}

func newer(s string) string { return strings.Replace(s, `"format": 1`, `"format": 3`, 1) }

func TestANewerFormatIsNotGuessedAt(t *testing.T) {
	w := newWorld(t)
	w.papers()
	old, _ := w.keep(0, "put", "work", "--refs", w.write("in/a.txt", "first\n"))
	new2, _ := w.keep(0, "put", "work", "--refs", w.write("in/b.txt", "second\n"))
	rewrite(w, w.p("root/work"), 2, newer)
	before := tree(t, w.p("root/work/arrivals"))
	const say = "work: arrival 2 is stored by a newer keep; update this one"
	ran := w.p("ran")
	for _, args := range [][]string{
		{"latest", "work"}, {"latest", "work", "a.txt"}, {"latest", strings.TrimSpace(new2)},
		{"diff", "work", "a.txt"}, {"ls", "work", "--arrivals"}, {"latest", "work", "--gone"},
		{"put", "work", w.write("in/c.txt", "third\n")}, {"put", "work", "--dry-run", w.p("in/c.txt")},
		{"add", "--source", "work", ".", "--name", "d.txt", "--", "touch", ran},
	} {
		out, e := w.keep(4, args...)
		if out != "" || !strings.Contains(e, say) || strings.Count(e, "\nkeep: ") != 1 || strings.Count(e, "\n") != 2 {
			t.Error(args, out, e)
		}
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("the command was run")
	}
	if after := tree(t, w.p("root/work/arrivals")); fmt.Sprint(after) != fmt.Sprint(before) {
		t.Error("something was written", after)
	}
	w.want(first(w.keep(0, "latest", strings.TrimSpace(old))), "first\n")
	w.keep(4, "check", "--refs-in", w.write("r.md", new2))
	w.keep(0, "check", "--refs-in", w.write("r.md", old))
	w.keep(4, "ls", "work")
	out, _ := w.keep(4, "check", "--json")
	w.has(out, `"newer-format"`)
	for _, not := range []string{`"changed"`, `"lost"`, `"foreign"`, `"marked"`} {
		if strings.Contains(out, not) {
			t.Error(not, out)
		}
	}
}

func TestANewerRowIsNotOpened(t *testing.T) {
	w := newWorld(t)
	w.chat()
	old, _ := w.keep(0, "put", "chat", "--refs", w.write("in/ann.jsonl", msg(1, "2026-12-26T10:00:00Z", "one")+"\n"))
	new2, _ := w.keep(0, "put", "chat", "--refs", w.write("in/bob.jsonl", msg(2, "2026-12-26T11:00:00Z", "two")+"\n"))
	rewrite(w, w.p("root/chat"), 2, newer)
	w.keep(0, "latest", strings.TrimSpace(old))
	_, e := w.keep(4, "latest", strings.TrimSpace(new2))
	w.has(e, "newer keep")
}

func TestFormatOfAProject(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", "a\n"))
	_, r := record(w, w.p("root/work"), 1)
	w.has(r, `"format": 1,`)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", "trips", "--under", "W-1", w.write("in/b.txt", "b\n"))
	found, _ := filepath.Glob(w.p("one/trips/.keep/arrivals/*/record.json"))
	if len(found) != 1 {
		t.Fatal(found)
	}
	b, _ := os.ReadFile(found[0])
	w.has(string(b), `"format": 2,`)
	w.keep(0, "check", "trips")
	rewrite(w, w.p("one/trips/.keep"), numberOf(found[0]), func(s string) string { return strings.Replace(s, `"format": 2`, `"format": 3`, 1) })
	w.keep(4, "latest", "trips")
}

func numberOf(record string) (n int) {
	fmt.Sscan(filepath.Base(filepath.Dir(record)), &n)
	return n
}

var words = map[string]string{
	"unreadable-rows": "rows without a readable id or time",
	"shrunk":          "files that came back at less than half their size",
}

func TestMarksAreCodesAndOldSentencesAreRead(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", strings.Repeat("long ", 100)))
	_, e := w.keep(3, "put", "work", w.write("in/a.txt", "short"))
	w.has(e, "marked: "+words["shrunk"]+": 1")
	_, r := record(w, w.p("root/work"), 2)
	w.has(r, `"code": "shrunk"`)
	if strings.Contains(r, words["shrunk"]) {
		t.Error(r)
	}
	now, _ := w.keep(1, "check")
	listed, _ := w.keep(0, "ls", "work", "--arrivals")
	w.has(listed, "marked: "+words["shrunk"]+": 1")
	out, _ := w.keep(0, "ls", "work", "--arrivals", "--json")
	w.has(out, `"what":"`+words["shrunk"]+`"`)

	old := func(sentence string) func(string) string {
		return func(s string) string {
			return regexp.MustCompile(`"code": "[a-z-]+"`).ReplaceAllLiteralString(s, `"what": "`+sentence+`"`)
		}
	}
	rewrite(w, w.p("root/work"), 2, old(words["shrunk"]))
	before, _ := w.keep(1, "check")
	w.want(before, now)
	rewrite(w, w.p("root/work"), 2, func(s string) string { return strings.Replace(s, words["shrunk"], "something nobody says now", 1) })
	other, _ := w.keep(1, "check")
	w.has(other, "arrival 2 is marked: something nobody says now: 1")
}

func TestEveryOldSentenceHasItsCode(t *testing.T) {
	for _, s := range []string{
		"items handed over twice in different words, so id may not name a row",
		"parts of an old export that could not be read",
		"folders that came back with less than half their files",
		"files that came back at less than half their size",
		"files under a name that stands for another period already, so only the newest can be read back; void this, rename them and hand them over again",
		"rows without a readable id or time",
		"rows dated after they were read",
	} {
		var d store.Doubt
		if err := json.Unmarshal([]byte(`{"what":"`+s+`","count":2}`), &d); err != nil || d.Code == "" || d.What != "" || d.Text() != s {
			t.Error(s, d, err)
		}
	}
}

func TestNothingIsAlwaysWrittenDown(t *testing.T) {
	w := newWorld(t)
	w.set("none") // no quiet
	out, _ := w.keep(0, "put", "bank", "--nothing", "--covers", "2026-11")
	w.has(out, `"nothing" does not show that 2026-11 is there`)
	_, r := record(w, w.p("root/bank"), 1)
	w.has(r, `"nothing": true`)
	out, _ = w.keep(0, "check")
	if strings.Contains(out, "nothing") {
		t.Error(out)
	}
	out, _ = w.keep(0, "put", "bank", "--failed", "page 2", "--covers", "2026-11")
	_, r = record(w, w.p("root/bank"), 2)
	if strings.Contains(r, `"nothing"`) {
		t.Error("nobody said it", out, r)
	}
}

func TestANameThatCannotBeCitedIsRefused(t *testing.T) {
	w := newWorld(t)
	w.papers()
	f := w.write("in/x.txt", "x\n")
	ran := w.p("ran")
	for _, name := range []string{
		"a sha256:0123456789abcdef.txt", "a sha256:no.txt", "two\nlines.txt", "two\rlines.txt", "d sha256:/e.txt",
	} {
		for _, args := range [][]string{
			{"put", "work", f, "--name", name}, {"put", "work", f, "--under", name}, {"put", "work", f, "--dry-run", "--name", name},
			{"add", "--source", "work", ".", "--name", name, "--", "touch", ran},
		} {
			var o, e strings.Builder
			if code := Execute(args, &o, &e); code != 2 || o.Len() > 0 || !strings.Contains(e.String(), "--name") && !(args[3] == "--under" && strings.ContainsAny(name, "\n\r")) {
				t.Error(code, args, o.String(), e.String())
			}
		}
	}
	script := w.write("in/get sha256:x.sh", "touch "+ran+"\n")
	w.keep(2, "add", "--source", "work", ".", "--name", "ok.txt", "--", "sh", script)
	w.keep(2, "put", "work", w.write("in/dir/b sha256:1.txt", "b\n"))
	if _, err := os.Stat(ran); err == nil {
		t.Error("a command was run")
	}
	if found, _ := os.ReadDir(w.p("root/work/arrivals")); len(found) != 0 {
		t.Error(found)
	}
}

var odd = []string{
	"page 1.html", "a (1).pdf", "[x].txt", "报告 第一版（终）.md", "a#1.txt", "a,b.txt", "it's.txt", `say "hi".txt`, "<name>.txt", "{a}.txt",
	"$x.txt", "a\tb.txt", " a.txt", "a .txt ", "...", "a…", "(sha256).txt", "sha256 notes.txt", "sha-256 0123456789abcdef.txt",
	"x sha256.txt", "SHA256:0123456789abcdef.txt", "a sha256-0123456789abcdef", "`tick`.md", "*star*.md", "_u_.md", "|pipe|.txt",
	"q?.txt", "NAME", "keep notes.txt", "keep:other.txt", "notes keep:work", "a;b&c=d%20e.txt", "x\u00a0y.txt", `back\slash.txt`, "> quote.md", "- item.md",
}

func TestOddNamesGoOnWorking(t *testing.T) {
	w := newWorld(t)
	w.papers()
	files, rows := "", ""
	for i, name := range odd {
		ref, _ := w.keep(0, "put", "work", "--name="+name, "--refs", w.write("in/x", fmt.Sprint("file ", i)))
		ref = strings.TrimSuffix(ref, "\n")
		w.want(first(w.keep(0, "latest", ref)), fmt.Sprint("file ", i))
		files += ref + "\n"
	}
	w.chat()
	for i, name := range odd {
		line := fmt.Sprintf(`{"id":%d,"ts":"2026-12-26T10:00:00Z"}`, i)
		ref, _ := w.keep(0, "put", "chat", "--name="+name+".jsonl", "--refs", w.write("in/x", line+"\n"))
		w.want(first(w.keep(0, "latest", strings.TrimSuffix(ref, "\n"))), line+"\n")
		rows += ref
		b, _ := json.Marshal(name)
		line = fmt.Sprintf(`{"id":%s,"ts":"2026-12-26T11:00:00Z"}`, b)
		ref, _ = w.keep(0, "put", "chat", "--name", "ids.jsonl", "--refs", w.write("in/x", line+"\n"))
		w.want(first(w.keep(0, "latest", strings.TrimSuffix(ref, "\n"))), line+"\n")
	}
	for _, lines := range []string{files, rows} { // none is passed over
		w.has(first(w.keep(0, "check", "--refs-in", w.write("r.md", lines))), fmt.Sprintf("ok; references: %d,", len(odd)))
	}
}

func TestARowThatCannotBeCitedIsRefused(t *testing.T) {
	w := newWorld(t)
	w.chat()
	for _, id := range []string{`"a sha256:0123456789abcdef"`, `"two\nlines"`} {
		_, e := w.keep(2, "put", "chat", w.write("in/ann.jsonl", `{"id":`+id+`,"ts":"2026-12-26T10:00:00Z"}`+"\n"))
		w.has(e, "line 1")
		w.has(e, "Nothing was stored.")
	}
}
