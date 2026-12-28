package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type object struct {
	names []string // in their order
	val   map[string]any
}

func parse(t *testing.T, line string) (o object) {
	t.Helper()
	if err := json.Unmarshal([]byte(line), &o.val); err != nil {
		t.Fatalf("%v: %q", err, line)
	}
	d := json.NewDecoder(strings.NewReader(line))
	_, _ = d.Token()
	for d.More() {
		k, _ := d.Token()
		o.names = append(o.names, k.(string))
		var skip json.RawMessage
		_ = d.Decode(&skip)
	}
	return o
}

func (w *world) objects(want int, args ...string) (out []object) {
	w.Helper()
	text, _ := w.keep(want, append(args, "--json")...)
	for _, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		if l != "" {
			out = append(out, parse(w.T, l))
		}
	}
	return out
}

// troubled has a chat with a hole and an unread part, a bank without March, a film on a disk that is not there.
func troubled(t *testing.T) *world {
	w := newWorld(t)
	w.keep(0, "declare", "chat", "--what", "messages", "--who", "a <b> & c", "--kind", "rows", "--every", "1d", "--quiet", "30h", "--id", "id,ts", "--time", "ts", "--zone", "Asia/Shanghai")
	w.keep(0, "declare", "bank", "--what", "w", "--who", "finance", "--kind", "files", "--every", "400d", "--zone", "America/Los_Angeles")
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-20T00:00:00Z", "x")+msg(2, "2026-12-24T00:00:00Z", "y")+msg(3, "2026-12-26T19:00:00Z", "z")), "--failed", "p", "--failed", "q")
	for _, m := range []string{"2026-02", "2026-04..2026-11"} {
		w.keep(0, "put", "bank", w.write("in/"+m+".pdf", m), "--covers", m)
	}
	return w
}

// A program that reads these names today must read them in ten years: only ever add a name at the end.
func TestNamesInJSON(t *testing.T) { // INV-26
	want := []string{"source", "kind", "who", "folder", "every", "due", "quiet", "last_look", "part_look", "next_look", "oldest", "newest",
		"items", "arrivals", "bytes", "known_holes", "problems", "notes", "hints", "checked", "in_project", "outside", "not_read", "stays"}
	w := troubled(t)
	list, _ := os.ReadFile(w.p("cfg/sources.yaml"))
	w.write("cfg/sources.yaml", string(list)+"film: /Volumes/no such disk of keep/film\n")
	for _, os := range [][]object{w.objects(4, "check"), w.objects(0, "ls")} {
		if len(os) != 3 {
			t.Fatalf("%d objects", len(os))
		}
		for _, o := range os {
			if !slices.Equal(o.names, want) {
				t.Fatalf("got  %v\nwant %v", o.names, want)
			}
		}
		bank, chat, film := os[0].val, os[1].val, os[2].val
		for _, c := range []struct {
			got  any
			want string
		}{
			{chat["kind"], `"rows"`}, {chat["who"], `"a <b> & c"`}, {chat["every"], `"1d"`}, {chat["quiet"], `"30h"`}, {chat["due"], "null"},
			{chat["folder"], fmt.Sprintf("%q", w.p("root/chat"))}, {chat["last_look"], `"2026-12-27T04:00:00+08:00"`}, {chat["part_look"], "null"},
			{chat["next_look"], `"2026-12-28T04:00:00+08:00"`}, {chat["oldest"], `"2026-12-20T08:00:00+08:00"`}, {chat["newest"], `"2026-12-27T03:00:00+08:00"`},
			{chat["items"], "3"}, {chat["arrivals"], "1"}, {chat["known_holes"], "0"}, {chat["checked"], `"2026-12-27T04:00:00+08:00"`},
			{chat["bytes"], fmt.Sprint(len(msg(1, at, "x")) * 3)},
			{bank["quiet"], "null"}, {bank["newest"], `"2026-11-30T23:59:59-08:00"`},
			{bank["problems"], `[{"code":"no-data","from":"2026-03-01T00:00:00-08:00","text":"bank: no data from 2026-03-01 to 2026-03-31","to":"2026-03-31T23:59:59-07:00"}]`},
			{film["kind"], "null"}, {film["items"], "null"}, {film["bytes"], "null"}, {film["last_look"], "null"}, {film["notes"], "[]"}, {film["hints"], "[]"},
			{film["problems"], `[{"code":"not-attached","text":"film: the disk it is on is not attached, so it was not looked at"}]`},
		} {
			var b bytes.Buffer
			e := json.NewEncoder(&b)
			e.SetEscapeHTML(false)
			_ = e.Encode(c.got)
			if got := strings.TrimSpace(b.String()); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		}
	}
}

func TestTextIsThePrintedLine(t *testing.T) { // INV-26
	w := troubled(t)
	w.edit("bank", "explained:\n  - {from: 2026-03-01, to: 2026-03-31, why: the bank has none}\n")
	out, e := w.keep(1, "check")
	var lines, more []string
	for _, o := range w.objects(1, "check") {
		for _, p := range o.val["problems"].([]any) {
			lines = append(lines, p.(map[string]any)["text"].(string))
		}
		for _, k := range []string{"notes", "hints"} {
			for _, n := range o.val[k].([]any) {
				more = append(more, n.(string))
			}
		}
	}
	if got := strings.Join(lines, "\n") + "\n"; len(lines) != 3 || !strings.Contains(out, got) || strings.Count(out, "\n") != len(lines)+1 { // and the ok line of bank
		t.Fatalf("printed:\n%s\nin JSON:\n%s", out, got)
	}
	if got := strings.Join(more, "\n") + "\n"; len(more) < 3 || !strings.HasSuffix(e, got) {
		t.Fatalf("printed:\n%s\nin JSON:\n%s", e, got)
	}
	if out, _ := newWorld(t).keep(0, "ls", "--json"); out != "" {
		t.Fatalf("no source, but %q", out)
	}
}

func TestExitCodes(t *testing.T) {
	w := troubled(t)
	x := w.write("in/x.pdf", "1")
	for _, c := range []struct {
		want int
		args string
	}{
		{0, "ls"}, {1, "check"}, {1, "check bank chat"}, {4, "check nobody"}, {4, "check bank nobody"}, {0, "ls bank"}, {4, "ls bank nobody"},
		{4, "put nobody " + x}, {2, "put bank " + x}, {1, "put chat " + x}, {4, "latest nobody"}, {4, "latest bank nothing"}, {0, "latest bank"}, {2, "latest"},
	} {
		w.keep(c.want, strings.Fields(c.args)...)
	}
	ref := "keep:bank/a sha256:0123456789abcdef"
	w.keep(4, "latest", ref)
	w.keep(4, "latest", "bank", "no such folder/")
	w.keep(4, "latest", "bank", "--gone") // nobody said what is there
	cites := w.write("cites.md", ref+"\n")
	w.keep(1, "check", "--refs-in", cites) // looked, and it does not hold
	w.keep(4, "check", "--refs-in", w.p("no such text"))
	w.keep(1, "check", "--json", "--refs-in", cites)
	list, _ := os.ReadFile(w.p("cfg/sources.yaml"))
	w.write("cfg/sources.yaml", string(list)+"film: /Volumes/no such disk of keep/film\n")
	w.keep(4, "check", "--refs-in", w.write("film.md", strings.Replace(ref, "bank", "film", 1)+"\n"+ref+"\n"))
	w.write("cfg/sources.yaml", string(list))
	w.edit("bank", "colour: red\n")
	w.keep(4, "check", "bank")
	w.keep(4, "put", "bank", x, "--covers", "none")
	w.keep(0, "ls")
	if out, _ := w.keep(0, "ls", "chat"); strings.Count(out, "\n") != 2 || !strings.Contains(out, "\nchat ") {
		t.Errorf("ls chat: %s", out)
	}
	w.write("cfg/sources.yaml", "a list\n- that: is none")
	for _, args := range []string{"ls", "check", "check chat", "put chat --nothing", "latest chat", "declare new --what w --who w --kind files --every none"} {
		w.keep(4, strings.Fields(args)...)
	}
}

// ls answers from the last check. Whatever happens to a source, it must say what a check would say.
func TestListSaysWhatACheckWould(t *testing.T) { // INV-27
	const first = "root/chat/arrivals/000001/"
	w := troubled(t)
	cp := func(from, to string) {
		if b, err := exec.Command("/bin/cp", "-Rp", w.p(from), w.p(to)).CombinedOutput(); err != nil {
			t.Fatalf("%v %s", err, b)
		}
	}
	cp("root", "root as it was")
	cp("cfg", "cfg as it was")
	for name, do := range map[string]func(w *world){
		"nothing":            func(w *world) {},
		"a row came in":      func(w *world) { w.keep(0, "put", "chat", w.write("in/b.jsonl", msg(9, "2026-12-26T18:00:00Z", "n"))) },
		"looked, no news":    func(w *world) { w.keep(0, "put", "chat", "--nothing") },
		"a file is lost":     func(w *world) { w.remove(first + "files/a.jsonl") },
		"a file was changed": func(w *world) { w.rewrite(first+"files/a.jsonl", "x", "X") },
		"one too many":       func(w *world) { w.write(first+"files/b.jsonl", "") },
		"a folder too many":  func(w *world) { _ = os.Mkdir(w.p("root/chat/new"), 0o700) },
		"an arrival is lost": func(w *world) { w.remove(first) },
		"no .last":           func(w *world) { w.remove("root/chat/.last") },
		"a record changed":   func(w *world) { w.rewrite(first+"record.json", `"handed": 3`, `"handed": 4`) },
		"declared anew":      func(w *world) { w.rewrite("root/chat/source.yaml", "30h", "99h") },
		"explained":          func(w *world) { w.edit("chat", "explained:\n  - {arrival: 1, why: w}\n") },
		"declaration broken": func(w *world) { w.edit("chat", "colour: red\n") },
		"it is gone":         func(w *world) { w.remove("root/chat") },
		"off the list":       func(w *world) { w.rewrite("cfg/sources.yaml", "chat", "chat2") },
		"later":              func(w *world) { w.clock("2026-12-28T20:00:01Z") },
		"unreadable": func(w *world) {
			_ = os.Chmod(w.p(first+"files"), 0)
			w.Cleanup(func() { _ = os.Chmod(w.p(first+"files"), 0o700) })
		},
		"a link in its place, and then what it leads to": func(w *world) {
			p := w.p(first + "files/a.jsonl")
			_ = os.Chmod(filepath.Dir(p), 0o700)
			_ = os.Rename(p, w.p("moved"))
			_ = os.Symlink(w.p("moved"), p)
			w.keep(1, "check")
			w.rewrite("moved", "x", "X")
		},
		"a copy in its place": func(w *world) {
			cp("root/chat", "copy")
			w.remove("root/chat")
			_ = os.Rename(w.p("copy"), w.p("root/chat"))
			w.rewrite(first+"files/a.jsonl", "x", "X")
		},
		"in git now, and then encrypted": func(w *world) {
			_ = exec.Command("git", "init", "-q", w.p("root")).Run()
			w.keep(1, "check")
			w.write("root/.gitattributes", "** filter=git-crypt\n")
		},
		"the memory cut short": func(w *world) { _ = os.Truncate(w.p("cfg/state/check-chat"), 200) },
		"the memory was edited": func(w *world) {
			w.rewrite("cfg/state/check-chat", `"Items":3`, `"Items":4`)
		},
		"the memory of another source": func(w *world) {
			b, _ := os.ReadFile(w.p("cfg/state/check-bank"))
			w.write("cfg/state/check-chat", string(b))
		},
		"an old memory put back": func(w *world) {
			b, _ := os.ReadFile(w.p("cfg/state/check-chat"))
			w.keep(0, "put", "chat", "--nothing")
			w.keep(1, "check")
			w.write("cfg/state/check-chat", string(b))
		},
		"no memory":           func(w *world) { w.remove("cfg/state") },
		"nowhere to remember": func(w *world) { w.remove("cfg/state"); w.write("cfg/state", "a file") },
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{T: t, dir: w.dir}
			w.remove("root")
			w.remove("cfg")
			cp("root as it was", "root")
			cp("cfg as it was", "cfg")
			w.clock("2026-12-26T20:00:00Z")
			w.keep(1, "check")
			w.clock("2026-12-26T21:00:00Z")
			do(w)
			say := func(args ...string) string {
				var o, e bytes.Buffer
				Execute(append(args, "--json"), &o, &e)
				var out []string
				for _, l := range strings.Split(strings.TrimSpace(o.String()), "\n") {
					v := parse(t, l).val
					delete(v, "checked")
					if notes, ok := v["notes"].([]any); ok { // only a check that cannot write says so
						v["notes"] = slices.DeleteFunc(notes, func(n any) bool { return strings.Contains(n.(string), "cannot be written down") })
					}
					slices.SortFunc(v["problems"].([]any), func(a, b any) int { return strings.Compare(fmt.Sprint(a), fmt.Sprint(b)) })
					b, _ := json.Marshal(v)
					out = append(out, string(b))
				}
				return strings.Join(out, "\n")
			}
			one, two, checked := say("ls"), say("ls"), say("check")
			if one != checked || two != checked {
				t.Fatalf("ls:\n%s\nagain:\n%s\ncheck:\n%s", one, two, checked)
			}
		})
	}
}

func TestListSaysWhenItWasChecked(t *testing.T) { // INV-27
	w := troubled(t)
	checked := func(want ...string) {
		t.Helper()
		out, _ := w.keep(0, "ls")
		lines := strings.Split(out, "\n")
		for i, day := range want {
			if !strings.HasSuffix(lines[i+1], "  "+day) {
				t.Fatalf("no %q in:\n%s", day, out)
			}
		}
	}
	w.keep(1, "check")
	w.clock("2026-12-29T20:00:00Z")
	checked("2026-12-26 12:00", "2026-12-27 04:00") // each in its own zone
	out, _ := w.keep(0, "ls", "--json")
	w.has(out, `{"code":"not-looked","text":"chat: nobody looked since 2026-12-27T04:00+08:00 (every 1d)","from":"2026-12-27T04:00:00+08:00"}`)
	w.keep(0, "put", "chat", "--nothing")
	checked("2026-12-26 12:00", "2026-12-30 04:00") // only what something came in for is read again
	w.keep(1, "check")
	checked("2026-12-29 12:00", "2026-12-30 04:00")
	w.clock("2026-12-20T20:00:00Z") // a check that is still to come proves nothing
	checked("2026-12-20 12:00", "2026-12-21 04:00")
}

func TestDue(t *testing.T) { // INV-11, INV-13: looked at every week, a statement a month, two weeks after its end
	w := newWorld(t)
	w.keep(0, "declare", "bank", "--what", "w", "--who", "w", "--kind", "files", "--every", "7d", "--due", "45d", "--zone", "UTC")
	w.keep(0, "put", "bank", w.write("in/11.pdf", "november"), "--covers", "2026-11")
	look := func(day string, want int) string {
		t.Helper()
		w.clock(day)
		w.keep(0, "put", "bank", "--nothing")
		out, _ := w.keep(want, "check")
		return out
	}
	look("2027-01-14T12:00:00Z", 0)
	w.has(look("2027-01-15T12:00:00Z", 1), "bank: no data from 2026-12-01 until now (due 45d)")
	yaml, _ := os.ReadFile(w.p("root/bank/source.yaml"))
	w.rewrite("root/bank/source.yaml", "due: 45d", "due: 60d") // the way to green that NO-10 is about
	out, e := w.keep(1, "check")
	w.has(out, "bank: due went from 45d to 60d without a changed line")
	_, line, _ := strings.Cut(e, "source.yaml:")
	line, _, _ = strings.Cut(line, "\n")
	w.edit("bank", "changed:\n"+line+"\n")
	w.keep(0, "check")
	_ = os.WriteFile(w.p("root/bank/source.yaml"), bytes.Replace(yaml, []byte("due: 45d\n"), nil, 1), 0o600)
	w.has(first(w.keep(1, "check")), "bank: no data from 2026-12-01 until now (every 7d)") // as before there was a due
	w.keep(0, "put", "bank", w.write("in/12.pdf", "december"), "--covers", "2026-12")
	w.clock("2027-01-16T12:00:00Z")

	w.set2("31d")
	w.keep(0, "put", "old", w.p("in/11.pdf"), "--covers", "2026-11")
	w.rewrite("root/old/source.yaml", "every: 31d", "every: 62d")
	if out, _ := w.keep(1, "check", "old"); strings.Count(out, "went from") != 1 { // one change, one line, as before there was a due
		t.Fatal(out)
	}
	w.rewrite("root/old/source.yaml", "every: 62d", "every: 31d")
	w.edit("old", "due: 32d\n") // every and a day is what was allowed, so this is no longer than before
	if out, _ := w.keep(1, "check", "old"); strings.Contains(out, "due went") {
		t.Fatal(out)
	}
	w.rewrite("root/old/source.yaml", "due: 32d", "due: none")
	w.has(first(w.keep(1, "check", "old")), "old: due went from 32d to none without")
	w.keep(1, "declare", "chat", "--what", "w", "--who", "w", "--kind", "rows", "--every", "1d", "--quiet", "1d", "--id", "i", "--time", "t", "--due", "3d")
}

func (w *world) set2(every string) {
	w.keep(0, "declare", "old", "--what", "w", "--who", "w", "--kind", "files", "--every", every, "--zone", "UTC")
}

func TestFarLessSeenInJSON(t *testing.T) { // INV-26, INV-27
	w := newWorld(t)
	w.set("none")
	w.keep(0, "put", "bank", "--nothing", "--saw", w.write("all", "a\nb\nc\n"))
	w.keep(0, "put", "bank", "--nothing", "--saw", w.write("few", "a\n"))
	want := `"problems":[{"code":"few-seen","text":"bank: arrival 2 saw less than half of what had been there: 1 instead of 3","arrival":2,"count":2}]`
	w.has(first(w.keep(1, "check", "--json")), want)
	w.has(first(w.keep(0, "ls", "--json")), want)
}
