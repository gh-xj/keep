package cli

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func (w *world) diffSource(name string) {
	w.Helper()
	w.keep(0, "declare", name, "--kind", "files", "--what", "made up", "--who", "test", "--every", "none")
}

// ref puts one file and gives the line by which it is cited.
func (w *world) ref(source, name, body string) string {
	w.Helper()
	out, _ := w.keep(0, "put", source, "--refs", w.write("in/"+name, body))
	return strings.Split(out, "\n")[1]
}

// tree says what is on disk, so that a command can be shown to have written nothing.
func (w *world) tree() (out string) {
	_ = filepath.Walk(w.dir, func(p string, i os.FileInfo, err error) error {
		if err == nil && !i.IsDir() {
			out += fmt.Sprintf("%s %d %d\n", p, i.Size(), i.ModTime().UnixNano())
		}
		return nil
	})
	return out
}

func TestDiffFiles(t *testing.T) { // INV-31
	w := newWorld(t)
	w.diffSource("notes")
	one := w.ref("notes", "a.txt", "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	_, e := w.keep(4, "diff", "notes", "a.txt")
	w.has(e, "only one version")
	w.clock("2026-12-26T21:00:00Z")
	two := w.ref("notes", "a.txt", "1\n2\n3\n4\nfive\n6\n7\n8\n9")

	before := w.tree()
	out, _ := w.keep(1, "diff", "notes", "a.txt")
	want := "--- " + one + "\n+++ " + two + "\n@@ -2,8 +2,8 @@\n 2\n 3\n 4\n-5\n+five\n 6\n 7\n 8\n-9\n+9\n\\ No newline at end of file\n"
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	if got, _ := w.keep(1, "diff", one, two); got != want {
		t.Fatalf("by references:\n%s", got)
	}
	if got, _ := w.keep(0, "diff", two, two); got != "" {
		t.Fatalf("same, yet: %q", got)
	}
	if w.tree() != before {
		t.Fatal("diff wrote something")
	}
	_, e = w.keep(4, "diff", "notes", "nothing.txt")
	w.has(e, `holds nothing called "nothing.txt"`)
	_, e = w.keep(4, "diff", "nobody", "a.txt")
	w.has(e, "nobody")
	w.keep(4, "diff", one, "keep:notes/a.txt sha256:0000000000000000")
	w.keep(2, "diff", one, "a.txt")
	w.keep(2, "diff", one, "keep:notes/a.txt")
	w.keep(2, "diff", "notes")

	// a void arrival does not count
	w.clock("2026-12-26T22:00:00Z")
	w.ref("notes", "a.txt", "wrong, and long enough not to be marked\n")
	w.edit("notes", "void:\n  - {arrival: 3, why: test}\n")
	if got, _ := w.keep(1, "diff", "notes", "a.txt"); got != want {
		t.Fatalf("void counted:\n%s", got)
	}
	// back to what it was: the one before is the one in between
	w.ref("notes", "a.txt", "1\n2\n3\n4\n5\n6\n7\n8\n9\n")
	out, _ = w.keep(1, "diff", "notes", "a.txt")
	w.has(out, "--- "+two+"\n+++ "+one+"\n")

	// a damaged file is not looked up, and is not called different
	p := w.p("root/notes/arrivals/000002/files/a.txt")
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	w.write("root/notes/arrivals/000002/files/a.txt", "edited\n")
	w.keep(4, "diff", "notes", "a.txt")
}

func TestDiffBinaryAndLarge(t *testing.T) { // INV-31
	w := newWorld(t)
	w.diffSource("notes")
	many := func(c string) string {
		var b strings.Builder
		for i := range 3000 {
			fmt.Fprintf(&b, "%s%d\n", c, i)
		}
		return b.String()
	}
	for name, v := range map[string][2]string{
		"b.bin":    {"a\x00b", "a\x00c"},
		"big.txt":  {strings.Repeat("x\n", 3<<20), strings.Repeat("x\n", 3<<20) + "y\n"},
		"far.txt":  {many("a"), many("b")},
		"long.txt": {strings.Repeat("\n", 200_000), strings.Repeat("\n", 200_001)},
	} {
		a, b := w.ref("notes", name, v[0]), w.ref("notes", name, v[1])
		out, _ := w.keep(1, "diff", a, b)
		say := "too large or too different to show"
		if name == "b.bin" {
			say = "binary content differs"
		}
		if out != "--- "+a+"\n+++ "+b+"\n"+say+"\n" {
			t.Fatalf("%s: %.300q", name, out)
		}
		w.keep(0, "diff", b, b)
	}
}

func TestDiffRows(t *testing.T) { // INV-31
	w := newWorld(t)
	w.chat() // id: id,ts
	at := "2026-12-26T19:00:00Z"
	one, two, three := msg(1, at, "one"), msg(2, at, "two"), msg(3, at, "three")
	fixed := msg(1, at, "one, corrected")
	id := func(n int) string { return fmt.Sprintf("%d,%d", n, ts(at)) }

	w.keep(0, "put", "chat", w.write("in/ann.jsonl", one+two))
	_, e := w.keep(4, "diff", "chat", "ann")
	w.has(e, "only one version")
	_, e = w.keep(4, "diff", "chat", "ann#"+id(1))
	w.has(e, "only one version")

	w.keep(0, "put", "chat", w.write("in/ann.jsonl", fixed+three))
	w.keep(0, "put", "chat", w.write("in/ann.jsonl", two+three)) // nothing new: it did not change ann
	out, _ := w.keep(1, "diff", "chat", "ann")
	want := "--- chat/ann before arrival 2\n+++ chat/ann as of arrival 2\n@@ changed " + id(1) + " @@\n-" + one + "+" + fixed + "@@ added " + id(3) + " @@\n+" + three
	if out != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out, want)
	}
	out, _ = w.keep(1, "diff", "chat", "ann#"+id(1))
	w.has(out, "@@ changed "+id(1)+" @@\n-"+one+"+"+fixed)
	if strings.Contains(out, "three") {
		t.Fatal(out)
	}
	_, e = w.keep(4, "diff", "chat", "ann#"+id(2))
	w.has(e, "only one version")
	_, e = w.keep(4, "diff", "chat", "ann#99,1")
	w.has(e, "no row with the id")
	w.keep(4, "diff", "chat", "bob")

	// back to the first words: that is a change, and the one before is the correction
	w.keep(0, "put", "chat", w.write("in/ann.jsonl", one))
	out, _ = w.keep(1, "diff", "chat", "ann#"+id(1))
	w.has(out, "-"+fixed+"+"+one)
	// without that arrival it did not happen
	w.edit("chat", "void:\n  - {arrival: 4, why: test}\n")
	out, _ = w.keep(1, "diff", "chat", "ann#"+id(1))
	w.has(out, "-"+one+"+"+fixed)

	refs, _ := w.keep(0, "latest", "chat", "ann", "--refs")
	r := strings.Split(refs, "\n")
	out, _ = w.keep(1, "diff", r[0], r[1])
	w.has(out, "\n@@ -1 +1 @@\n-")
}

func TestDiffLines(t *testing.T) { // INV-31: the lines shown turn the one into the other
	r := rand.New(rand.NewPCG(1, 2))
	some := func() (out []string) {
		for range r.IntN(12) {
			out = append(out, string(rune('a'+r.IntN(3)))+"\n")
		}
		return out
	}
	for range 3000 {
		x, y := some(), some()
		edits, ok := script(x, y)
		var a, b []string
		for _, e := range edits {
			if e.op != '+' {
				a = append(a, e.line)
			}
			if e.op != '-' {
				b = append(b, e.line)
			}
		}
		// the shortest: what is kept is a longest common subsequence
		common := make([]int, len(y)+1)
		for _, l := range x {
			prev := 0
			for j, m := range y {
				was := common[j+1]
				if l == m {
					common[j+1] = prev + 1
				} else {
					common[j+1] = max(common[j+1], common[j])
				}
				prev = was
			}
		}
		if !ok || !slices.Equal(a, x) || !slices.Equal(b, y) || len(edits) != len(x)+len(y)-common[len(y)] {
			t.Fatalf("%q %q: %v", x, y, edits)
		}
	}
}
