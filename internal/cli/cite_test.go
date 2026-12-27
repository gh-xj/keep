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
	refs := put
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

// kept stores one file and gives the line to cite it, and its hash.
func (w *world) kept() (line, sum string) {
	w.Helper()
	w.papers()
	out, _ := w.keep(0, "put", "work", "--refs", w.write("in/a.txt", "one"))
	line = strings.TrimSpace(out)
	_, sum, _ = strings.Cut(line, "sha256:")
	return line, sum
}

func TestRefsAsPeopleWriteThem(t *testing.T) { // INV-20
	w := newWorld(t)
	line, sum := w.kept()
	out, _ := w.keep(0, "check", "--refs-in", w.write("r.md", "as keep:work/old says, "+line+"\n"+
		"("+line+"), \""+line+"\"。"+line+"…\n"))
	w.has(out, "references: 4,")
	// How to write one is not one: nothing is opened for it, and that is said.
	out, e := w.keep(0, "check", "--refs-in", w.write("how.md", line+"\nkeep:work/... sha256:"+sum+"\n"+
		"keep:work/dir/<name> sha256:"+sum+"\nkeep:work/… sha256:"+sum+"\nkeep:work/a.txt sha256:<hash>\nkeep:work/a.txt sha256:…\n"))
	w.has(out, "references: 1,")
	w.has(e, "written as an example")
	// A hash that is cut short or mistyped cannot be verified; it must not pass unseen.
	for _, cut := range []string{sum[:12], sum[:8] + "…", strings.ToUpper(sum), sum + "xyz"} {
		out, _ = w.keep(1, "check", "--refs-in", w.write("cut.md", line+"\nkeep:work/a.txt sha256:"+cut+"\n"))
		w.has(out, "cut.md:2: keep:work/... sha256:")
		w.has(out, "references: 2, of which 1 do not hold")
	}
	w.has(first(w.keep(0, "check", "--refs-in", w.write("it.md", "_"+line+"_\n"))), "references: 1,")
}

func TestRefsInManyTexts(t *testing.T) { // INV-20
	w := newWorld(t)
	line, _ := w.kept()
	bad := "keep:work/a.txt sha256:" + strings.Repeat("0", 16)
	w.write("rep/1.md", line+"\n")
	w.write("rep/sub/2.md", line+"\n")
	w.write("rep/no-citation.md", "nothing here\n")
	w.write("rep/.hidden/3.md", bad+"\n")
	w.write("rep/pic.bin", "\x00"+bad+"\n")
	out, said := w.keep(0, "check", "--refs-in", w.p("rep"))
	w.has(said, "cite nothing: 2: ") // nobody should take them for checked
	w.has(out, "1.md: ok")
	w.has(out, "2.md: ok")
	if strings.Contains(out, "no-citation.md: ") || strings.Contains(out, "3.md") || strings.Contains(out, "pic.bin") {
		t.Fatal(out)
	}
	w.has(first(w.keep(1, "check", "--refs-in", w.write("none/x.md", "nothing")[:len(w.p("none"))])), "nothing to check")

	// What the shell makes of --refs-in *.md: one after the flag, the others bare.
	a, b := w.write("a.md", line), w.write("b.md", bad)
	out, _ = w.keep(4, "check", "--refs-in", a, w.p("missing.md"), b)
	w.has(out, "a.md: ok")
	w.has(out, "b.md: references: 1, of which 1 do not hold")
	_, e := w.keep(2, "check", "work", "--refs-in", a)
	w.has(e, "leave out the source")

	out, _ = w.piped(0, line+"\n", "check", "--refs-in", "-")
	w.has(out, "standard input: ok; references: 1,")

	out, _ = w.keep(1, "check", "--json", "--refs-in", a, "--refs-in", b)
	l := strings.Split(strings.TrimSpace(out), "\n")
	if len(l) != 2 {
		t.Fatal(out)
	}
	w.has(l[0], `"references":1,"bad":0,"older":0,"pointed":0,"examples":0,`)
	w.has(l[0], `"line":1,"source":"work","sha256":"`)
	w.has(l[1], `"bad":1,`)
	w.has(l[1], `"problem":"nothing that is kept has that hash"`)
	if strings.Contains(out, "a.txt") {
		t.Fatalf("INV-15: a name is printed: %s", out)
	}
}

// A name can look like a blank, or hold what looks like a mention. What is kept decides.
func TestRefsWithOddNames(t *testing.T) { // INV-20
	w := newWorld(t)
	good, _ := w.kept()
	out, _ := w.keep(0, "put", "work", "--under", "<draft>", "--refs", w.write("in/a.md", "draft"))
	draft := strings.TrimSpace(out)
	out, _ = w.keep(0, "put", "work", "--under", "see keep:work", "--refs", w.write("in/b.md", "inner"))
	inner := strings.TrimSpace(out)
	w.has(first(w.keep(0, "check", "--refs-in", w.write("r.md", good+"\n"+draft+"\n"+inner+"\n"))), "references: 3,")
	wrong := draft[:len(draft)-16] + strings.Repeat("0", 16)
	w.has(first(w.keep(1, "check", "--refs-in", w.write("r.md", good+"\n"+wrong+"\n"))), "references: 2, of which 1 do not hold")
	w.has(first(w.keep(1, "check", "--refs-in", w.write("r.md", good+"\nkeep:work/a.txt sha256:abc\n"))), "of which 1 do not hold")
	w.keep(1, "check", "--refs-in", w.write("r.md", "keep:work/<name> sha256:"+strings.Repeat("0", 16))) // only an example: no reference

	w.chat()
	at := "2026-12-26T19:00:00Z"
	w.keep(0, "declare", "mail", "--what", "m", "--who", "x", "--kind", "rows", "--every", "none", "--quiet", "none", "--id", "id", "--time", "ts")
	out, _ = w.keep(0, "put", "mail", "--refs", w.write("in/in.jsonl", `{"id":"<abc-def>","ts":"`+at+`"}`+"\n"))
	row := strings.TrimSpace(out)
	w.has(first(w.keep(0, "check", "--refs-in", w.write("r.md", row))), "references: 1,")
}

// In a damaged source, a name with a blank that is not found may be what was lost: no example then.
func TestOddNamesInADamagedSource(t *testing.T) { // INV-20
	for name, harm := range map[string]struct {
		code int
		do   func(w *world)
	}{
		"arrival gone":      {1, func(w *world) { _ = os.Rename(w.p("root/work/arrivals/000002"), w.p("away")) }},
		"record unreadable": {1, func(w *world) { _ = os.Rename(w.p("root/work/arrivals/000002/record.json"), w.p("away")) }},
		"source gone":       {4, func(w *world) { _ = os.Rename(w.p("root/work"), w.p("away")) }},
		"row file changed": {1, func(w *world) {
			p := w.p("root/mail/arrivals/000001/files/in.jsonl")
			_ = os.Chmod(p, 0o600)
			_ = os.WriteFile(p, []byte("{}\n"), 0o600)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.kept()
			line := func(out, _ string) string { return strings.TrimSpace(out) }
			w.keep(0, "declare", "other", "--what", "m", "--who", "x", "--kind", "files", "--every", "none")
			good := line(w.keep(0, "put", "other", "--refs", w.write("in/g", "good")))
			draft := line(w.keep(0, "put", "work", "--under", "<draft>", "--refs", w.write("in/a.md", "draft")))
			w.keep(0, "declare", "mail", "--what", "m", "--who", "x", "--kind", "rows", "--every", "none", "--quiet", "none", "--id", "id", "--time", "ts")
			row := line(w.keep(0, "put", "mail", "--refs", w.write("in/in.jsonl", `{"id":"<abc-def>","ts":"2026-12-26T19:00:00Z"}`+"\n")))
			text := w.write("r.md", good+"\n"+draft+"\n"+row+"\n")
			w.keep(0, "check", "--refs-in", text)
			harm.do(w)
			w.has(first(w.keep(harm.code, "check", "--refs-in", text)), "do not hold")
		})
	}
}

// firstRef gives the first line that a put --refs printed.
func firstRef(out, _ string) string { return strings.SplitN(out, "\n", 2)[0] }

// The same line gets the same answer whatever is checked with it, and name and hash belong together.
func TestRefNameAndHashBelongTogether(t *testing.T) { // INV-20
	w := newWorld(t)
	file, sum := w.kept()
	w.set("none")
	w.keep(0, "declare", "mail", "--what", "m", "--who", "x", "--kind", "rows", "--every", "none", "--quiet", "none", "--id", "id", "--time", "ts")
	at := `,"ts":"2026-12-26T19:00:00Z"}` + "\n"
	in := w.write("in/box.jsonl", `{"id":"a#1","n":1`+at+`{"id":7.0,"n":2`+at)
	w.keep(0, "put", "mail", in, w.write("in/other.jsonl", `{"id":"z","n":3`+at))
	row := firstRef(w.keep(0, "put", "mail", "--refs", in))
	_, h, _ := strings.Cut(row, "sha256:")
	good := []string{file, row, "keep:mail/box#7.0 " + strings.SplitN(first(w.keep(0, "latest", "mail", "box#7", "--refs")), " ", 2)[1], strings.Replace(row, "keep:mail/", "keep:oldname/", 1), strings.Replace(file, "keep:work/", "keep:oldname/", 1), strings.Replace(row, "/box#", "/renamed#", 1), "keep:nosuch/b.txt sha256:" + sum}
	for _, bad := range []string{
		"keep:nosuch/x.md sha256:" + h, "keep:mail/box#0000000000000000 sha256:" + h, "keep:mail/box#7 sha256:" + h, "keep:mail/box sha256:" + h, "keep:mail/other#z sha256:" + h,
		"keep:bank/a.txt sha256:" + sum, "keep:work/b.txt sha256:" + sum, "keep:work/a.txt sha256:" + h,
	} {
		w.has(first(w.keep(1, "check", "--refs-in", w.write("one.md", bad))), "of which 1 do not hold")
		w.has(first(w.keep(1, "check", "--refs-in", w.write("all.md", strings.Join(good, "\n")+"\n"+bad+"\n"))), "references: 8, of which 1 do not hold")
		c := program("latest", bad)
		if b, err := c.Output(); err == nil || len(b) > 0 {
			t.Fatalf("latest gives %q for %s", b, bad)
		}
	}
	for _, g := range good {
		w.has(first(w.keep(0, "check", "--refs-in", w.write("one.md", g))), "ok; references: 1,")
		w.keep(0, "latest", strings.TrimSpace(g))
	}
	_, e := w.keep(1, "latest", "keep:mail/box#7 sha256:"+h) // to whoever asks for it, the right line
	w.has(e, row)
	_, e = w.keep(0, "check", "--refs-in", w.write("moved.md", good[3]+"\n"+good[5]))
	w.has(e, `moved.md:1: note: the source it names cannot be read here; found in "mail"`)
	w.has(e, "moved.md:2: note: its object has another name by now")
	_, e = w.keep(0, "latest", good[3])
	w.has(e, `found in "mail"`)

	w.keep(0, "put", "mail", w.write("in/box.jsonl", `{"id":"a#1","n":9`+at)) // a row was edited
	out, e := w.keep(0, "check", "--refs-in", w.write("one.md", row))
	w.has(out, "older version: 1")
	w.has(e, "a newer version")
}

// What looks like a reference and cannot be read is no silence.
func TestRefsThatCannotBeRead(t *testing.T) { // INV-20
	w := newWorld(t)
	line, sum := w.kept()
	name, _, _ := strings.Cut(line, " ")
	wrong := strings.Repeat("0", 16)
	for _, wrap := range []string{"\n", "\r\n", "\n  ", "\n> ", "\t", "  "} { // as an editor breaks a line: read all the same
		w.has(first(w.keep(0, "check", "--refs-in", w.write("r.md", line+"\nas in "+name+wrap+"sha256:"+sum+" says\n"))), "ok; references: 2,")
		w.has(first(w.keep(1, "check", "--refs-in", w.write("r.md", line+"\nas in "+name+wrap+"sha256:"+wrong+"\n"))), "r.md:2: ")
	}
	for _, odd := range []string{" sha-256:", " SHA256:", " sha256: ", "` `sha256:", " (sha256:", " sha256=", "\nsha-256:"} {
		out, _ := w.keep(1, "check", "--refs-in", w.write("r.md", line+"\n"+name+odd+sum+"\n"))
		w.has(out, "r.md:2: ")
		w.has(out, "cannot be read")
		w.keep(1, "check", "--refs-in", w.write("r.md", name+odd+sum+", and "+line)) // before a good one on the same line
	}
	w.keep(1, "check", "--refs-in", w.write("r.md", line+"\n"+name+" sha256:o"+sum[1:]+"\n")) // the letter o for a zero
	// A name alone is no reference; it is pointed out, unless this text cites it in full or it is an example.
	out, e := w.keep(0, "check", "--refs-in", w.write("r.md", line+"\nsee keep:evidence/x.md.\n"+name+" again, keep:work/... and keep:work/<name> and keep:work/\n| keep:bank/y | "+line+"\n"))
	w.has(out, "ok; references: 2,")
	w.has(e, "r.md: note: names without a hash, so not looked at, on line 2, 4")
	w.has(first(w.keep(0, "check", "--json", "--refs-in", w.p("r.md"))), `"without_hash":[2,3,4]`)
	w.write("dir/a.md", line)
	w.write("dir/b.md", "keep:evidence/x.md")
	w.write("away/c.md", name+" sha256:"+wrong)
	if err := os.Symlink(w.p("away"), w.p("dir/leaf")); err != nil {
		t.Fatal(err)
	}
	_, e = w.keep(0, "check", "--refs-in", w.p("dir"))
	w.has(e, "b.md: note: names without a hash")
	w.has(e, "leaf: note: a link to a folder, not looked into")
}

func TestRefsNamesWithBlanksAndProse(t *testing.T) { // INV-20
	w := newWorld(t)
	line, sum := w.kept()
	name, _, _ := strings.Cut(line, " ")
	for _, odd := range []string{"x ", "y\u00a0", "z\nz", "a  b.txt"} {
		out, _ := w.keep(0, "put", "work", "--refs", w.write("in/"+odd, "text of "+odd))
		w.has(first(w.keep(0, "check", "--refs-in", w.write("r.md", out))), "ok; references: 1,")
		w.has(first(w.keep(0, "latest", strings.TrimSpace(out))), "text of ")
	}
	other := strings.Repeat("12ab", 4)
	for _, prose := range []string{
		"In " + name + " the checksum (sha256 " + other + ") is of something else.", "see " + name + " for the details\nsha256:" + other,
	} {
		w.has(first(w.keep(0, "check", "--refs-in", w.write("r.md", line+"\n"+prose+"\n"))), "ok; references: 1,")
	}
	w.keep(1, "check", "--refs-in", w.write("r.md", line+"\n"+name+" (sha256 "+sum+")"))
	w.keep(0, "put", "work", w.write("in/ch 1.txt", "chapter"))
	out, _ := w.keep(0, "latest", "work", "ch 1.txt", "--refs")
	w.has(first(w.keep(0, "check", "--refs-in", w.write("r.md", "as in "+strings.Replace(out, " sha256", "\nsha256", 1)))), "ok; references: 1,")
}

// Whatever happens to a citation, somebody is told: it is bad, or its line is pointed out. One good line
// stands beside it, because that is what used to hide it.
func TestNoBrokenReferencePassesInSilence(t *testing.T) { // INV-20
	w := newWorld(t)
	line, sum := w.kept()
	w.keep(0, "put", "work", w.write("in/中文 名.md", "two"), w.write("in/README", "three"))
	zero := strings.Repeat("0", 16)
	said := func(broken string) (int, string) {
		var out, e strings.Builder
		code := Execute([]string{"check", "--refs-in", w.write("r.md", line+"\n\n"+broken+"\n\nthe end\n")}, &out, &e)
		return code, out.String() + e.String()
	}
	for _, bad := range []string{
		"keep：work/a.txt sha256:" + sum, "Keep:work/a.txt sha256:" + zero, "KEEP:work/a.txt sha256:" + zero, "keep:Work/a.txt sha256:" + zero, "keep: work/a.txt sha256:" + zero,
		"keep:work／a.txt sha256:" + zero, "keep work/a.txt sha256:" + zero, "keep:work sha256:" + zero, "keep://work/a.txt sha256:" + zero, "见Keep:work/a.txt sha256：" + zero, "Keep:work/a.txt\nsha256:" + zero,
	} {
		if code, all := said(bad); code != 1 || !strings.Contains(all, "r.md:3: ") {
			t.Errorf("%q: exit %d %s", bad, code, all)
		}
	}
	for _, told := range []string{
		"keep:work/中文 名.md", "keep:work/README", "keep:work/a.txt", "keep:work/b.txt sha256:", "keep:work/b.txt sha256", "Keep:work/b.txt", "work/a.txt sha256:" + zero,
	} {
		if code, all := said(told); code != 0 || !strings.Contains(all, "line 3") {
			t.Errorf("%q: exit %d %s", told, code, all)
		}
	}
	for _, fine := range []string{ // prose, and how to write one
		"We keep the file; keep: the rest.", "keep:SOURCE/NAME sha256:HASH", "keep:SOURCE/NAME sha256:0123456789abcdef", "Keep the work/life balance", "image@sha256:" + strings.Repeat("0a", 32),
	} {
		if code, all := said(fine); code != 0 || strings.Contains(all, "line 3") || strings.Contains(all, ":3:") {
			t.Errorf("%q: exit %d %s", fine, code, all)
		}
	}
	out, _ := w.keep(0, "put", "work", "--under", "Takeout/Keep notes", "--refs", w.write("in/x.json", "k")) // a name may well say keep
	w.has(first(w.keep(0, "check", "--refs-in", w.write("k.md", out))), "ok; references: 1,")

	r := []rune(line)
	for i := range r {
		for _, to := range []string{"", "0", "Z", " ", "：", string(r[i]) + string(r[i])} {
			broken := string(r[:i]) + to + string(r[i+1:])
			if strings.TrimSpace(broken) == line || strings.HasPrefix(broken, line) || strings.HasSuffix(broken, line) {
				continue
			}
			code, all := said(broken)
			if code == 0 && !strings.Contains(all, "line 3") && !strings.Contains(all, ":3: note") && !strings.Contains(all, "references: 2,") {
				t.Errorf("silence for %q: %s", broken, all)
			}
		}
	}
}

func TestNothingToCheckIsNotBroken(t *testing.T) { // INV-20
	w := newWorld(t)
	line, _ := w.kept()
	w.write("d/ok.md", line)
	for i := range 7 {
		w.write(fmt.Sprintf("d/n%d.md", i), "nothing")
	}
	_, e := w.keep(0, "check", "--refs-in", w.p("d"))
	w.has(e, "cite nothing: 7: ")
	w.has(e, "n0.md, ")
	w.has(e, "n4.md and 2 more")
	out, _ := w.keep(1, "check", "--refs-in", w.p("d/n1.md"))
	w.has(out, "there is no citation in it, so there was nothing to check")
	w.write("e/x.md", "nothing")
	out, _ = w.keep(1, "check", "--refs-in", w.p("e"))
	w.has(out, "there is no citation in it, so there was nothing to check")
}
