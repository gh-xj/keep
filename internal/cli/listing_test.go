package cli

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestOneFileToAFolder(t *testing.T) { // INV-9
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", "--under", "f", w.write("in/a.txt", "one"), w.write("in/b.txt", "two"))
	w.keep(0, "latest", "work", "f/a.txt", "--to", w.p("out"))
	if b, err := os.ReadFile(w.p("out/f/a.txt")); err != nil || string(b) != "one" {
		t.Fatalf("%q %v", b, err)
	}
	if _, err := os.Stat(w.p("out/f/b.txt")); err == nil {
		t.Fatal("more than was asked for")
	}
}

func TestColumnsWithWideLetters(t *testing.T) {
	w := newWorld(t)
	w.keep(0, "declare", "a", "--what", "x", "--who", "我和机器人", "--kind", "files", "--every", "none")
	w.keep(0, "declare", "b", "--what", "x", "--who", "me", "--kind", "files", "--every", "none")
	out, _ := w.keep(0, "ls")
	at := map[int]bool{}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n")[1:] {
		cells := 0
		for _, c := range l[:strings.Index(l, "  -")] {
			cells++
			if utf8.RuneLen(c) == 3 {
				cells++
			}
		}
		at[cells] = true
	}
	if len(at) != 1 {
		t.Fatalf("columns do not line up:\n%s", out)
	}
}

func TestTimesOfTheSource(t *testing.T) { // the zone of a source is where its days are counted
	w := newWorld(t)
	w.keep(0, "declare", "far", "--what", "x", "--who", "me", "--kind", "files", "--every", "none", "--zone", "Asia/Shanghai")
	w.keep(0, "put", "far", w.write("in/a.txt", "one"))
	for _, args := range [][]string{{"latest", "far", "--json"}, {"latest", "far", "a.txt", "--json"}, {"ls", "far", "--arrivals", "--json"}} {
		out, _ := w.keep(0, args...)
		w.has(out, `"taken":"2026-12-27T04:00:00+08:00"`)
	}
}

func TestJSONWhenItCannot(t *testing.T) { // INV-26
	w := newWorld(t)
	w.strict()
	w.papers()
	for _, c := range []struct {
		code int
		args []string
	}{
		{4, []string{"latest", "nobody", "--json"}},
		{4, []string{"latest", "work", "nothing", "--json"}},
		{4, []string{"put", "nobody", "--json", w.write("in/a", "1")}},
		{1, []string{"put", "work", "--json", w.write("in/s.env", "API_KEY="+strings.Repeat("z9", 8))}},
		{2, []string{"latest", "work", "--json", "--since", "9"}},
		{2, []string{"ls", "--json", "--colour"}},
	} {
		out, e := w.keep(c.code, c.args...)
		var got struct{ Error string }
		if err := json.Unmarshal([]byte(out), &got); err != nil || got.Error == "" {
			t.Fatalf("%v: %q %v", c.args, out, err)
		}
		w.has(e, "keep: ") // and people read it where they always did
	}
	out, _ := w.keep(4, "ls", "--json", "nobody") // here each source has its object already
	if strings.Count(out, "\n") != 1 || !strings.Contains(out, `"no-source"`) {
		t.Fatal(out)
	}
}

func TestArrivals(t *testing.T) { // INV-15
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", "--by", "me", w.write("in/SECRET.txt", "one"))
	w.clock("2026-12-27T20:00:00Z")
	w.keep(0, "put", "work", "--nothing")
	w.keep(0, "put", "work", w.write("in/SECRET.txt", "two"))
	w.edit("work", "void:\n  - {arrival: 3, why: wrong}\n")
	out, _ := w.keep(0, "ls", "work", "--arrivals")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 4 || strings.Contains(out, "SECRET") {
		t.Fatal(out)
	}
	w.has(lines[1], "me")
	w.has(lines[2], "nothing")
	w.has(lines[3], "void")
	out, _ = w.keep(0, "ls", "work", "--arrivals", "--json")
	w.has(out, `"source":"work","arrival":1,`)
	w.has(out, `"handed":1,"kept":1,`)
	if _, err := time.Parse(time.RFC3339, strings.Split(strings.SplitAfter(out, `"put":"`)[1], `"`)[0]); err != nil {
		t.Fatal(err)
	}
	w.keep(2, "ls", "--arrivals") // of which source?
	w.keep(4, "ls", "nobody", "--arrivals")
}

func TestLostDeclaration(t *testing.T) { // INV-6
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("in/a.txt", "one"))
	before, _ := os.ReadFile(w.p("root/work/source.yaml"))
	if err := os.Remove(w.p("root/work/source.yaml")); err != nil {
		t.Fatal(err)
	}
	_, e := w.keep(4, "check")
	w.has(e, "arrivals/000001/record.json")
	w.has(e, "declaration")
	w.write("root/work/source.yaml", string(before))
	w.keep(0, "check")
}
