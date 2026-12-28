package cli

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (w *world) papers() {
	w.Helper()
	w.keep(0, "declare", "work", "--what", "what the work items rest on", "--who", "whoever works on it", "--kind", "files", "--every", "none")
}

func TestCiteAndOpen(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	out, _ := w.keep(0, "put", "work", "--under", "trip/visa", "--refs", w.write("in/page 1.html", "first"), w.write("in/table.csv", "a,b\n"))
	refs := strings.Split(strings.TrimSpace(out), "\n")
	if len(refs) != 2 {
		t.Fatalf("want two references: %q", out)
	}
	w.has(refs[0], "keep:work/trip/visa/page 1.html sha256:")
	if got, _ := w.keep(0, "latest", refs[0]); got != "first" {
		t.Fatalf("got %q", got)
	}
	// a later version does not change what the reference stands for
	w.keep(0, "put", "work", "--under", "trip/visa", w.write("in/page 1.html", "second"))
	if got, _ := w.keep(0, "latest", refs[0]); got != "first" {
		t.Fatalf("got %q", got)
	}
	report := w.write("report.md", "We saw it ("+refs[0]+") and `"+refs[1]+"`.\n")
	out, _ = w.keep(0, "check", "--refs-in", report)
	w.has(out, "references: 2, all bytes are there")
	w.has(first(w.keep(1, "check", "--refs-in", w.write("empty.md", "nothing here"))), "nothing to check")
	bad := w.write("bad.md", "x\nkeep:work/page SECRETNAME.html sha256:0000000000000000\nkeep:elsewhere/a sha256:"+refs[0][len(refs[0])-16:]+"\n")
	out, _ = w.keep(1, "check", "--refs-in", bad)
	w.has(out, "bad.md:2: keep:work/... sha256:0000000000000000: nothing that is kept has that hash")
	w.has(out, "references: 2, of which 1 do not hold") // the hash decides, not the name of the source
	if strings.Contains(out, "SECRET") {
		t.Fatalf("a name was printed: %s", out)
	}
	// the bytes of one file under the name of another: the line misleads
	lie := strings.Replace(refs[1], "table.csv", "page 1.html", 1)
	out, _ = w.keep(1, "check", "--refs-in", w.write("lie.md", lie))
	w.has(out, "never kept under that name")
	out, e := w.keep(0, "check", "--refs-in", report)
	w.has(out, "cited in an older version: 1")
	w.has(e, "report.md:1: note: a newer version")
	out, _ = w.keep(0, "latest", refs[0], "--json")
	w.has(out, `"arrival":1`)
	// damage is not handed on
	kept := w.p("root/work/arrivals/000001/files/trip/visa/page 1.html")
	_ = os.Chmod(kept, 0o600)
	_ = os.WriteFile(kept, []byte("fIrst"), 0o600)
	if got, _ := w.keep(1, "latest", refs[0]); got != "" {
		t.Fatalf("damaged bytes were given: %q", got)
	}
	out, _ = w.keep(1, "check", "--refs-in", report)
	w.has(out, "were changed")
}

func TestCiteARow(t *testing.T) { // INV-20
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a#b.jsonl", msg(1, "2026-12-26T19:00:00Z", "one")+msg(2, "2026-12-26T19:01:00Z", "two")))
	// the same row with its keys in another order is kept already; the reference is to the line that is kept
	out, _ := w.keep(0, "put", "chat", "--refs", w.write("in/a#b.jsonl", msg(2, "2026-12-26T19:01:00Z", "two")))
	ref := strings.Split(strings.TrimSpace(out), "\n")[0]
	w.has(ref, "keep:chat/a#b#2,")
	if got, _ := w.keep(0, "latest", ref); got != msg(2, "2026-12-26T19:01:00Z", "two") {
		t.Fatalf("got %q", got)
	}
}

func TestWhereItCameFrom(t *testing.T) { // INV-21
	w := newWorld(t)
	w.papers()
	t.Setenv("KEEP_BY", "tester")
	value := strings.Repeat("z9", 24)
	w.keep(0, "put", "work", "--note", "from=https://me:"+value+"@example.org/doc?id=7&access_token=abc&x="+value+"#"+value, "--note", "for=visa", w.write("in/a.pdf", "1"))
	b, err := os.ReadFile(w.p("root/work/arrivals/000001/record.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), value) || strings.Contains(string(b), "abc") {
		t.Fatalf("a login was written down: %s", b)
	}
	var r struct {
		Format               int
		By, Program, Machine string
		Declaration          string
		Notes                map[string]string
		Set                  []struct{ Origin string }
	}
	if err := json.Unmarshal(b, &r); err != nil {
		t.Fatal(err)
	}
	if r.Format != 1 || r.By != "tester" || !strings.HasPrefix(r.Program, "keep ") || r.Machine == "" || !strings.Contains(r.Declaration, "whoever works on it") ||
		r.Notes["from"] != "https://example.org/doc?id=7" || r.Notes["for"] != "visa" || !strings.HasSuffix(r.Set[0].Origin, "/in/a.pdf") {
		t.Fatalf("%+v", r)
	}
	// the declaration is written again only when it changed
	w.keep(0, "put", "work", w.write("in/b.pdf", "2"))
	w.edit("work", "void:\n  - {arrival: 1, why: a trial}\n")
	w.keep(0, "put", "work", w.write("in/c.pdf", "3"))
	for n, want := range map[string]bool{"000002": false, "000003": true} {
		b, _ := os.ReadFile(w.p("root/work/arrivals/" + n + "/record.json"))
		if strings.Contains(string(b), `"declaration"`) != want {
			t.Fatalf("arrival %s: %s", n, b)
		}
	}
	for _, bad := range []string{"from", "=x", "From=x", "token=" + value, "from="} {
		w.keep(2, "put", "work", "--note", bad, w.write("in/d.pdf", "4"))
	}
	for _, bad := range []string{"/abs", "../up", ".", "a/../.."} {
		w.keep(2, "put", "work", "--under", bad, w.write("in/d.pdf", "4"))
	}
}

func TestFolderAndSince(t *testing.T) { // INV-22
	w := newWorld(t)
	w.papers()
	w.chat()
	for i, id := range []string{"n-1", "n-2", "n-1", "n-10"} {
		w.keep(0, "put", "work", "--under", id, w.write("in/"+string(rune('a'+i))+".txt", id+string(rune('a'+i))))
	}
	if out, _ := w.keep(0, "latest", "work", "n-1/"); out != "n-1/a.txt\nn-1/c.txt\n" {
		t.Fatalf("got %q", out)
	}
	w.keep(0, "latest", "work", "n-1/", "--to", w.p("out"))
	if m := tree(t, w.p("out")); len(m) != 2 {
		t.Fatalf("%v", m)
	}
	w.keep(4, "latest", "work", "n-3/")
	// known bytes under another name, brought by somebody else, are new there and theirs
	w.keep(0, "put", "work", "--under", "n-2", "--by", "other", w.write("in/a.txt", "n-1a"))
	out, _ := w.keep(0, "latest", "work", "n-2/", "--since", "4", "--json")
	w.has(out, `"arrival":5`)
	w.has(out, `"by":"other"`)
	w.keep(0, "put", "work", "--under", "n-1", w.write("in/a.txt", "n-1a")) // nothing new
	if out, _ := w.keep(0, "latest", "work", "--since", "5"); out != "" {
		t.Fatalf("got %q", out)
	}
	out, e := w.keep(0, "latest", "work", "--since", "2", "--json")
	w.has(e, "up to arrival 6")
	if strings.Count(out, "\n") != 3 || strings.Contains(out, "n-2/b") {
		t.Fatalf("got %s", out)
	}
	w.keep(2, "latest", "work", "--since", "9")
	w.keep(0, "put", "chat", w.write("in/x.jsonl", msg(1, "2026-12-26T18:00:00Z", "one")))
	w.keep(0, "put", "chat", w.write("in/x.jsonl", msg(1, "2026-12-26T18:00:00Z", "one")+msg(2, "2026-12-26T19:00:00Z", "two")))
	if out, _ := w.keep(0, "latest", "chat", "x", "--since", "1"); out != msg(2, "2026-12-26T19:00:00Z", "two") {
		t.Fatalf("got %q", out)
	}
	if out, _ := w.keep(0, "latest", "chat", "--since", "2"); out != "" {
		t.Fatalf("got %q", out)
	}
}

func first(a, _ string) string { return a }

// Two people kept the same letter, and it got two names to be cited by.
func TestCiteWhatWasThereFirst(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	put := func(under string, files ...string) (refs []string, e string) {
		t.Helper()
		args := []string{"put", "work", "--refs", "--under", under}
		for _, f := range files {
			args = append(args, w.p("in/"+f))
		}
		out, e := w.keep(0, args...)
		return strings.Split(strings.TrimSpace(out), "\n"), e
	}
	w.write("in/letter.eml", "dear")
	w.write("in/copy.eml", "dear")
	w.write("in/new.eml", "other")
	w.write("in/empty", "")
	one, e := put("a", "letter.eml", "new.eml", "empty")
	if strings.Contains(e, "another name") {
		t.Fatal(e)
	}
	w.write("in/new.eml", "news")
	for i := range 2 { // the name just given is the one to cite it by
		two, e := put("b", "copy.eml", "new.eml", "empty")
		if len(two) != 3 || !strings.HasPrefix(two[0], "keep:work/b/copy.eml ") || !strings.HasPrefix(two[1], "keep:work/b/new.eml ") || !strings.HasPrefix(two[2], "keep:work/b/empty ") {
			t.Fatalf("got %q, first %q", two, one)
		}
		if i == 0 {
			w.has(e, "work: the bytes were kept before under another name, a/letter.eml; the new name is on record too")
		} else if strings.Contains(e, "another name") {
			t.Error(e)
		}
		w.keep(0, "check", "--refs-in", w.write("report.md", strings.Join(two, "\n")))
	}
	if same, _ := put("a", "letter.eml", "copy.eml"); same[0] != one[0] || !strings.HasPrefix(same[1], "keep:work/a/copy.eml ") {
		t.Fatalf("got %q", same)
	}
	_, e = w.keep(0, "put", "work", "--under", "c", w.p("in/copy.eml")) // names are for whoever asks for them
	if strings.Contains(e, "another name") {
		t.Fatal(e)
	}
	w.edit("work", "void:\n  - {arrival: 1, why: wrong}\n")
	if two, _ := put("b", "copy.eml"); !strings.HasPrefix(two[0], "keep:work/b/copy.eml ") {
		t.Fatalf("cited by what is void: %q", two)
	}
}

// Nine pages, nine addresses, nine calls: with a list it is one.
func TestEachWithItsOwnAddress(t *testing.T) { // INV-21
	w := newWorld(t)
	w.papers()
	value := strings.Repeat("z9", 24)
	a, b, c := w.write("in/a.html", "1"), w.write("in/b c.html", "2"), w.write("in/plain.pdf", "3")
	list := w.write("list", a+"\thttps://example.org/a?id=7&access_token="+value+"\r\n\n"+b+"\tfrom=https://example.org/b\tseen=in the browser\n")
	out, _ := w.keep(0, "put", "work", "--under", "x", "--refs", "--note", "for=n-1", "--note", "from=https://example.org/", "--list", list, c)
	if strings.Count(out, "keep:work/x/") != 3 {
		t.Fatal(out)
	}
	want := map[string]map[string]string{
		"x/a.html":    {"for": "n-1", "from": "https://example.org/a?id=7"},
		"x/b c.html":  {"for": "n-1", "from": "https://example.org/b", "seen": "in the browser"},
		"x/plain.pdf": {"for": "n-1", "from": "https://example.org/"},
	}
	out, _ = w.keep(0, "latest", "work", "--json")
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		var e struct {
			Name  string
			Notes map[string]string
		}
		if err := json.Unmarshal([]byte(l), &e); err != nil || !maps.Equal(e.Notes, want[e.Name]) {
			t.Errorf("%v: %s", err, l)
		}
		delete(want, e.Name)
	}
	if len(want) > 0 {
		t.Errorf("not there: %v", want)
	}
	if record, _ := os.ReadFile(w.p("root/work/arrivals/000001/record.json")); strings.Contains(string(record), value) {
		t.Fatalf("a login was written down: %s", record)
	}
	new := w.write("in/new.html", "4")
	for name, bad := range map[string]string{
		"no address": new + "\n", "no tab": new + " https://example.org/\n", "neither address nor note": new + "\tpage\n", "a login": new + "\ttoken=" + value + "\n",
		"twice": new + "\thttps://example.org/\tfrom=https://example.org/b\n", "a folder": w.p("in") + "\thttps://example.org/\n", "empty": "\n",
	} {
		if _, e := w.keep(2, "put", "work", "--list", w.write("bad", bad)); strings.Contains(e, value) {
			t.Errorf("%s: the value was printed", name)
		}
	}
	w.keep(2, "put", "work", "--list", w.p("no such list"))
	w.keep(1, "put", "work", "--list", w.write("bad", new+"\thttps://example.org/\n"+w.p("in/gone")+"\thttps://example.org/\n"))
	w.keep(1, "put", "work", "--list", w.write("bad", new+"\thttps://example.org/\n"+new+"\thttps://example.org/b\n"))
	if got, _ := filepath.Glob(w.p("root/work/arrivals/*")); len(got) != 1 {
		t.Fatalf("a bad list was stored: %v", got)
	}
	w.chat()
	w.keep(2, "put", "chat", "--list", list)
}
