package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestAFolderOfAProjectThatLooksLikeATask(t *testing.T) { // INV-33
	w := newWorld(t)
	w.project("trips", "", "main", "a")
	w.project("house", "", "main", "a")
	f := w.write("in/page.txt", "one\n")
	for _, args := range [][]string{{"put", "house", f, "--under", "lab/W-1", "--refs"}, {"add", "lab/W-1", f, "--source", "house"}, {"put", "house", f, "--under", "lab:W-1", "--refs"}, {"add", "lab: W-1", f, "--source", "house"}} {
		out, _ := w.keep(0, args...) // there is a folder lab after the first
		w.has(out, "keep:house/lab/W-1/page.txt sha256:")
	}
	for under, slash := range map[string]string{"trips/W-1": "trips/W-1", "trips:W-1": "trips/W-1", "labs:W-1": "labs/W-1"} { // a project, or most likely one that is mistyped
		_, e := w.keep(2, "put", "house", f, "--under", under)
		w.has(e, "A folder of house is written house:"+slash+". Nothing was stored.")
	}
	out, _ := w.keep(0, "put", f, "--under", "house:trips/W-1", "--refs")
	w.has(out, "keep:house/trips/W-1/page.txt sha256:")
}

// movedAs moves the first n arrivals of the source work into the project house and gives each file the name it had, and a new path.
func (w *world) movedAs(rules string, n int, path func(old string) string) {
	w.Helper()
	w.project("house", rules, "main", "a")
	for i := 1; i <= n; i++ {
		from, to := w.p("root/work/arrivals/"+numbered6(i)), w.p("house/.keep/arrivals/1000"+numbered6(i))
		if err := os.CopyFS(to, os.DirFS(from)); err != nil {
			w.Fatal(err)
		}
		b, _ := os.ReadFile(to + "/record.json")
		var r map[string]any
		if err := json.Unmarshal(b, &r); err != nil {
			w.Fatal(err)
		}
		r["arrival"], r["format"] = 1000000000+i, 2
		delete(r, "previous")
		for _, m := range r["set"].([]any) {
			m := m.(map[string]any)
			old := m["path"].(string)
			m["was"], m["path"], m["at"] = "work/"+old, path(old), "1000"+m["at"].(string)
		}
		b, _ = json.Marshal(r)
		os.Remove(to + "/record.json")
		w.write("house/.keep/arrivals/1000"+numbered6(i)+"/record.json", string(b))
	}
}

func numbered6(n int) string { return "00000" + string(rune('0'+n)) }

func TestTheOldNameLeadsToThePathInTheProject(t *testing.T) { // INV-33: the top folders were kept, with and without a was line
	same := func(p string) string { return p }
	for name, c := range map[string]struct {
		rules, says string
		path        func(string) string
		lab         string // where lab/W-1 is now
	}{
		"kept":    {"was: [work/house, work/lab]", "work/lab has moved", same, "lab/W-1"},
		"records": {"", "part of work has moved", same, "lab/W-1"},
		"cut":     {"was: [work/house, work/lab]", "work/lab has moved", func(p string) string { return strings.TrimPrefix(p, "lab/") }, "W-1"},
		"renamed": {"was: [work/lab]", "work/lab has moved", func(p string) string { return strings.Replace(p, "lab/", "old/", 1) }, "old/W-1"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.papers()
			w.clock("2026-12-20T20:00:00Z")
			refs := ""
			for _, d := range []string{"house", "lab"} {
				out, _ := w.keep(0, "put", "work", w.write("in/page.txt", d+" one\n"), "--under", d+"/W-1", "--refs")
				refs += out
			}
			r := w.write("r.md", refs)
			w.movedAs(c.rules, 2, c.path)
			quiet := func() {
				t.Helper()
				_, e := w.keep(0, "latest", "work")
				_, e2 := w.keep(0, "check", "--refs-in", r)
				w.hasNot(e+e2, "house")
			}
			quiet()
			w.clock("2026-12-22T20:00:00Z")
			now, _ := w.keep(0, "add", "house:"+c.lab, w.write("in/page.txt", "lab two\n"))
			w.has(now, "keep:house/"+c.lab+"/page.txt ")
			w.keep(0, "add", "house:"+c.lab, w.write("in/new.txt", "new\n"))
			w.keep(0, "add", "house:garden/W-9", w.write("in/else.txt", "of nobody else\n"))
			for _, args := range [][]string{{"lab/W-1/page.txt"}, {"lab/"}, {}} {
				_, e := w.keep(0, append([]string{"latest", "work"}, args...)...)
				w.has(e, c.says+" to the project house, which has another version, read 2026-12-22T12:00-08:00: "+strings.TrimSpace(now))
				if len(args) == 0 || args[0] != "lab/" {
					continue
				}
				switch name {
				case "kept":
					w.has(e, c.says+": 1 files: keep latest house lab/\n")
				case "records": // only of the folder that something came from
					w.has(e, c.says+": 1 files: keep latest house lab/W-1/\n")
				default: // the folder was left out, or only one task shows where it is: nobody can tell its files from the rest
					w.has(e, c.says+": 2 files: keep latest house\n")
				}
			}
			_, e := w.keep(4, "diff", "work", "lab/W-1/page.txt")
			w.has(e, strings.TrimSpace(now))
			for _, verb := range []string{"latest", "diff"} {
				_, e = w.keep(4, verb, "work", "lab/W-1/new.txt")
				is := "is"
				if c.rules == "" { // it lies beside what was moved, and nobody said that it was too
					is = "may be"
				}
				w.has(e, "It "+is+" in the project house: keep latest house "+c.lab+"/new.txt")
			}
			_, e = w.keep(0, "check", "--refs-in", r)
			w.has(e, "r.md:2: note: a newer version of what is cited came in since, in the project house")
			w.hasNot(e, "r.md:1:")
			if c.rules == "" { // nobody said that all of the folder went
				return
			}
			out, _ := w.keep(0, "put", "work", w.write("in/more.txt", "more\n"), "--under", "lab/W-1", "--refs")
			w.has(out, "keep:house/"+c.lab+"/more.txt ")
			_, e = w.keep(1, "put", "work", "--name", "lab/W-1/z.txt", w.p("in/more.txt"))
			w.has(e, "has moved to the source house: keep put --under house:"+c.lab+" --name z.txt FILE. Nothing was stored")
		})
	}
}

func TestAProjectThatIsAwayIsNotPassedOverInSilence(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("in/page.txt", "one\n")
	old, _ := w.keep(0, "put", "work", f, "--under", "lab/W-1", "--refs")
	w.keep(0, "put", "work", w.write("in/top.txt", "top\n"))
	r := w.write("r.md", old)
	w.project("house", "was: [work/lab]", "main", "a")
	w.keep(0, "add", "house:W-1", f)
	w.Chdir(w.dir)
	says := func(text string) {
		t.Helper()
		out, e := w.keep(0, "latest", "work", "lab/W-1/page.txt")
		w.want(out, "one\n")
		w.has(e, text)
		_, e = w.keep(0, "check", "--refs-in", r)
		w.has(e, "the project house")
		_, e = w.keep(0, "latest", "work", "top.txt") // no folder, so it moved nowhere
		w.hasNot(e, "house")
		for i, args := range [][]string{{"put", "work", "--under", "lab/W-1"}, {"put", "work", "--name", "lab/W-1/b.txt"}, {"add", "lab/W-1", "--source", "work"}, {"put", "work", "--under", "lab/pics", "--dry-run"}} {
			_, e := w.keep(3, append(args, w.write("in/b.txt", text+args[0]+string(rune('a'+i))))...)
			w.has(e, "stored here, but the project house")
		}
		_, e = w.keep(0, "put", "work", w.p("in/top.txt"))
		w.hasNot(e, "house")
	}
	// the rules are gone: the records have them
	if err := os.Rename(w.p("house/.keep/config.yaml"), w.p("config.yaml")); err != nil {
		t.Fatal(err)
	}
	says("the project house, where work/lab has moved, could not be read whole")
	_, e := w.keep(0, "put", "work", f, "--under", "other")
	w.hasNot(e, "house")
	// all of it is gone
	if err := os.Rename(w.p("house"), w.p("elsewhere")); err != nil {
		t.Fatal(err)
	}
	says("the project house cannot be read now, and work/lab may have moved there")
}

func TestWhatIsCitedAndDoubtful(t *testing.T) { // INV-20: latest gives the version before it, so there is no newer one
	w := newWorld(t)
	w.papers()
	big, _ := w.keep(0, "put", "work", w.write("in/a.txt", strings.Repeat("line\n", 1000)), "--refs")
	w.clock("2026-12-27T20:00:00Z")
	small, _ := w.keep(3, "put", "work", w.write("in/a.txt", "small\n"), "--refs")
	r := w.write("r.md", small)
	w.want(first(w.keep(0, "latest", "work", "a.txt", "--refs")), big)
	_, e := w.keep(0, "check", "--refs-in", r)
	w.has(e, "what is cited is doubtful")
	w.hasNot(e, "newer version")
	out, _ := w.keep(0, "check", "--refs-in", r, "--json")
	w.has(out, `"older":false,"doubtful":true`)
	_, e = w.keep(0, "check", "--refs-in", w.write("r1.md", big))
	w.hasNot(e, "doubtful")
	w.clock("2026-12-28T20:00:00Z") // now there is a newer one
	w.keep(0, "put", "work", w.write("in/a.txt", strings.Repeat("more\n", 1000)))
	_, e = w.keep(0, "check", "--refs-in", r)
	w.has(e, "a newer version of what is cited came in since")
}

func TestSinceSeesWhatBecameVoidOrAccepted(t *testing.T) { // INV-22
	w := newWorld(t)
	w.papers()
	w.chat()
	row := func(text string) string { return msg(1, "2026-12-26T10:00:00Z", text) }
	for _, text := range []string{"one\n", "two\n"} {
		w.keep(0, "put", "work", w.write("in/a.txt", text))
		w.keep(0, "put", "chat", w.write("in/ann.jsonl", row(text[:3])))
	}
	w.keep(0, "put", "work", w.write("in/b.txt", "b\n"))
	for _, s := range []string{"work", "chat"} {
		_, e := w.keep(0, "latest", s, "--since", "2")
		w.hasNot(e, "void")
		w.edit(s, "void:\n  - {arrival: 2, why: wrong day}\n")
	}
	out, e := w.keep(0, "latest", "work", "--since", "3")
	w.want(out, "a.txt\n") // one is current again
	w.has(e, "arrivals that became void after arrival 3 came in: 2;")
	out, e = w.keep(0, "latest", "chat", "ann", "--since", "2")
	w.want(out, row("one"))
	w.has(e, "became void")
	w.want(first(w.keep(0, "latest", "chat", "--since", "2")), "ann\n")
	// once something came in after that, whoever asks from there on knew it
	w.keep(0, "put", "work", w.write("in/c.txt", "c\n"))
	out, e = w.keep(0, "latest", "work", "--since", "4")
	if w.hasNot(e, "void"); out != "" {
		t.Error(out)
	}
	// a marked version that was accepted since is new
	w.keep(0, "put", "work", w.write("in/d.txt", strings.Repeat("line\n", 1000)))
	w.keep(3, "put", "work", w.write("in/d.txt", "small\n"))
	w.want(first(w.keep(0, "latest", "work", "--since", "6")), "")
	w.edit("work", "explained:\n  - {arrival: 6, why: it is that short}\n")
	w.want(first(w.keep(0, "latest", "work", "--since", "6")), "d.txt\n")
}

func TestAnotherSpellingIsSaidWhenReading(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", "a\n"), "--under", "w0204")
	_, e := w.keep(4, "latest", "work", "W-0204/phase1/")
	w.has(e, "there is: w0204/ (1 files)")
	_, e = w.keep(0, "latest", "work", "w0204/")
	w.hasNot(e, "spelling")
	w.keep(0, "put", "work", w.write("in/b.txt", "b\n"), "--under", "W-0204")
	out, e := w.keep(0, "latest", "work", "W-0204/")
	w.want(out, "W-0204/b.txt\n")
	w.has(e, "not in this: what differs from it only in spelling: w0204/ (1 files)")
}

func TestStoringIntoAProjectOffTheListSaysWhereItIs(t *testing.T) { // INV-35
	w := newWorld(t)
	w.project("house", "", "main", "a")
	w.Chdir(w.dir)
	w.write("cfg/sources.yaml", "look-in: ["+w.dir+"]\n")
	f := w.write("in/a.txt", "a\n")
	for _, args := range [][]string{{"put", "house", f, "--under", "W-1"}, {"put", f, "--under", "house:W-1"}, {"add", "house:W-1", f}} {
		_, e := w.keep(map[bool]int{true: 4, false: 2}[args[1] == "house"], args...)
		if n := strings.Count(e, "&& keep declare --here"); n != 1 {
			t.Errorf("%d times: %s", n, e)
		}
	}
}
