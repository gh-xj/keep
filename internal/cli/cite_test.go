package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// piped runs keep with text on standard input.
func (w *world) piped(want int, text string, args ...string) (stdout, stderr string) {
	w.Helper()
	f, err := os.Open(w.write("stdin", text))
	if err != nil {
		w.Fatal(err)
	}
	defer f.Close()
	old := os.Stdin
	os.Stdin = f
	defer func() { os.Stdin = old }()
	return w.keep(want, args...)
}

func TestCiteWhatIsKept(t *testing.T) { // INV-28
	w := newWorld(t)
	w.chat() // id: id,ts
	at := "2026-12-26T19:00:00Z"
	id := fmt.Sprintf("1,%d", ts(at))
	first, _ := w.keep(0, "put", "chat", "--refs", w.write("in/a#b.jsonl", msg(1, at, "one")+msg(2, at, "two")))
	w.keep(0, "put", "chat", w.write("in/a#b.jsonl", msg(1, at, "one, corrected")), w.write("in/a.jsonl", msg(3, at, "x")))

	out, _ := w.keep(0, "latest", "chat", "a#b#"+id)
	w.want(out, msg(1, at, "one, corrected"))
	ref, _ := w.keep(0, "latest", "chat", "a#b#"+id, "--refs")
	w.has(ref, "keep:chat/a#b#"+id+" sha256:")
	if strings.Count(ref, "\n") != 1 || strings.Contains(first, ref) {
		t.Fatalf("not the one line of the newest version: %q", ref)
	}
	out, _ = w.keep(0, "latest", strings.TrimSpace(ref))
	w.want(out, msg(1, at, "one, corrected"))
	w.keep(0, "check", "--refs-in", w.write("report.md", ref))
	out, _ = w.keep(0, "latest", "chat", "a#b#"+id, "--json")
	w.has(out, `"ref":"`+strings.TrimSpace(ref)+`"`)
	w.has(out, `"arrival":2`)
	out, _ = w.keep(0, "latest", "chat", "a#b", "--refs") // a whole chat: every row, as put gives them
	if strings.Count(out, "\n") != 2 || !strings.Contains(out, ref) || !strings.Contains(first, strings.Split(out, "\n")[1]) {
		t.Fatalf("%q", out)
	}
	out, _ = w.keep(0, "latest", "chat", "a#b") // an object with # in its name is still that object
	w.has(out, "two")

	_, e := w.keep(4, "latest", "chat", "nobody#"+id)
	w.has(e, `no object called "nobody"`)
	_, e = w.keep(4, "latest", "chat", "a#99,1")
	w.has(e, `"a" has no row with the id "99,1"`)
	w.has(e, "id,ts")
	_, e = w.keep(2, "latest", "keep:chat/a#b#"+id)
	w.has(e, "keep latest chat 'a#b#"+id+"'")
	w.has(e, "--refs")
	w.keep(2, "latest", "chat", "--refs") // a chat has no hash, its rows have
	w.keep(2, "latest", "chat", "a#b#"+id, "--to", w.p("out"))
	w.edit("chat", "void:\n  - {arrival: 2, why: wrong}\n")
	out, _ = w.keep(0, "latest", "chat", "a#b#"+id)
	w.want(out, msg(1, at, "one"))
}

func TestCiteOddIds(t *testing.T) { // INV-28
	w := newWorld(t)
	w.keep(0, "declare", "web", "--what", "pages", "--who", "x", "--kind", "rows", "--every", "none", "--quiet", "none", "--id", "id", "--time", "ts")
	page := `{"id":"https:\/\/example.org\/caf\u00e9#x/","ts":"2026-12-01T00:00:00Z"}` + "\n"
	seven := `{"id":7.0,"ts":"2026-12-01T00:00:00Z","v":2}` + "\n"
	w.keep(3, "put", "web", w.write("in/p.jsonl", `{"id":7,"ts":"2026-12-01T00:00:00Z","v":1}`+"\n"+page+`{"ts":"2026-12-01T00:00:00Z"}`+"\n"))
	w.keep(0, "put", "web", w.write("in/p.jsonl", seven))
	out, _ := w.keep(0, "latest", "web", "p#https://example.org/café#x/") // an id may hold # and end with /
	w.want(out, page)
	out, _ = w.keep(0, "latest", "web", "p#7") // as an older version wrote it
	w.want(out, seven)
	out, _ = w.keep(0, "latest", "web", "p#7.0")
	w.want(out, seven)
	w.keep(4, "latest", "web", "p#") // the row without an id is not meant
}

func TestCiteFiles(t *testing.T) { // INV-28
	w := newWorld(t)
	w.papers()
	put, _ := w.keep(0, "put", "work", "--under", "f", "--refs", w.write("in/a#1.txt", "one"), w.write("in/b.txt", "two"))
	refs := strings.SplitAfterN(put, "\n", 2)[1]
	out, _ := w.keep(0, "latest", "work", "f/", "--refs")
	w.want(out, refs)
	out, _ = w.keep(0, "latest", "work", "f/a#1.txt", "--refs")
	w.want(out, strings.SplitAfter(refs, "\n")[0])
	out, _ = w.keep(0, "latest", "work", "f/a#1.txt", "--json")
	w.has(out, `"ref":"keep:work/f/a#1.txt sha256:`)
	out, _ = w.keep(0, "latest", "work", "f/a#1.txt")
	w.want(out, "one")
	_, e := w.keep(4, "latest", "work", "f/a#2.txt")
	w.has(e, "holds nothing called")
	_, e = w.keep(2, "latest", "keep:work/f/it's.txt")
	w.has(e, `keep latest work 'f/it'\''s.txt'`)
	w.keep(2, "latest", "work", "f/", "--refs", "--to", w.p("out"))
}

func TestPutFromStandardInput(t *testing.T) { // INV-17, INV-28
	w := newWorld(t)
	w.papers()
	out, _ := w.piped(0, "a page", "put", "work", "--under", "f", "--name", "page.txt", "--refs", "-")
	w.has(out, "keep:work/f/page.txt sha256:")
	out, _ = w.keep(0, "latest", "work", "f/page.txt")
	w.want(out, "a page")
	if b, _ := os.ReadFile(w.p("root/work/arrivals/000001/record.json")); strings.Contains(string(b), "origin") {
		t.Fatalf("a file of our own is no origin: %s", b)
	}
	w.piped(0, "one more", "put", "work", "--name", "x/one.txt", w.write("in/two.txt", "2"), "-", w.saw("x/one.txt", "two.txt"))

	_, e := w.piped(2, "", "put", "work", "--name", "none.txt", "-")
	w.has(e, "Nothing was stored")
	_, e = w.piped(2, "", "put", "work", "--name", "none.txt", w.p("in/two.txt"), "-") // not hidden by the other file
	w.has(e, "Nothing was stored")
	_, e = w.piped(1, `{"access_token":"`+strings.Repeat("z9", 24)+`"}`, "put", "work", "--name", "t.json", "-")
	w.has(e, `standard input: the field "access_token"`)
	w.piped(2, "x", "put", "work", "-")                                         // no name
	w.piped(2, "x", "put", "work", "--name", "a", w.p("in/two.txt"))            // no -
	w.piped(2, "x", "put", "work", "--name", "../a", "-")                       // outside
	w.piped(2, "x", "put", "work", "--name", "a", "-", "-")                     // twice
	w.piped(1, "x", "put", "work", "--name", "two.txt", w.p("in/two.txt"), "-") // two of one name
	_, e = w.piped(2, "x", "put", "work", "--name", "a", "--saw", "-", "-")
	w.has(e, "both")
	w.chat()
	w.piped(2, msg(1, "2026-12-26T19:00:00Z", "one"), "put", "chat", "--name", "a.jsonl", "-")
	if left, _ := os.ReadDir(w.p("root/work/arrivals")); len(left) != 2 {
		t.Fatalf("something was stored: %d", len(left))
	}
}
