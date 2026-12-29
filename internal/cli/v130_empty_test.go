package cli

import (
	"errors"
	"maps"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestAnEmptyDeclarationIsSaidSo(t *testing.T) { // INV-14: the file, and how to have its text again
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	w.keep(0, "put", "work", f)
	w.keep(0, "declare", "new", "--kind", "files", "--what", "x", "--who", "me", "--every", "none")
	w.project("house", "", "main", "a")
	w.keep(0, "put", f, "--under", "house:W-1")
	for file, name := range map[string]string{"root/work/source.yaml": "work", "root/new/source.yaml": "new", "house/.keep/config.yaml": "house"} {
		was, err := os.ReadFile(w.p(file))
		if err != nil {
			t.Fatal(err)
		}
		base := file[strings.LastIndex(file, "/")+1:]
		for _, text := range []string{"", "\n# nothing\n"} {
			w.write(file, text)
			w.Chdir(w.p("in"))
			_, e := w.keep(4, "latest", name)
			w.has(e, base+" has nothing in it")
			w.has(e, "What to do: keep check "+name)
			out, e := w.keep(4, "check", name)
			w.has(out+e, base+" has nothing in it")
			w.hasNot(out+e, "What to do: keep check")
			if w.hasNot(out+e, "EOF"); text != "" { // somebody wrote that: no line is given that writes over it
				w.has(out+e, "correct "+w.p(file)+" by hand")
				w.hasNot(out+e, "jq -j")
				w.hasNot(out+e, "from a copy")
				w.write(file, string(was))
				continue
			}
			if name == "new" {
				w.has(out+e, "Put "+w.p(file)+" back from a copy; if there is none, write it by hand")
				w.write(file, string(was))
				continue
			}
			line := ""
			for _, l := range strings.Split(out+e, "\n") {
				if _, after, ok := strings.Cut(l, "jq -j .declaration "); ok {
					line = "jq -j .declaration " + after
				}
			}
			if b, err := exec.Command("sh", "-c", line).CombinedOutput(); err != nil || line == "" {
				t.Fatalf("%q: %v %s", line, err, b)
			}
			if now, _ := os.ReadFile(w.p(file)); string(now) != string(was) {
				t.Errorf("%s:\n%s\nwant\n%s", file, now, was)
			}
			w.keep(0, "check", name)
		}
	}
	w.write("house/.keep/config.yaml", "")
	w.Chdir(w.p("house"))
	_, e := w.keep(4, "put", f, "--under", "W-1")
	w.has(e, "config.yaml has nothing in it (0 bytes). Nothing was stored. What to do: to have config.yaml as it was when arrival ")
	w.hasNot(e, "keep declare --here")
	for _, args := range [][]string{{"declare", "--here"}, {"declare", "house", "--here", "--what", "x", "--who", "me"}} { // it said that all was well
		_, e = w.keep(1, args...)
		w.has(e, "config.yaml has nothing in it")
		w.has(e, "jq -j .declaration ")
	}
}

func TestABrokenDeclarationIsNotFine(t *testing.T) { // INV-14: declare said that it is on the list, exit 0
	w := newWorld(t)
	w.project("house", "", "main", "a")
	w.Chdir(w.p("house"))
	file := w.p("house/.keep/config.yaml")
	good, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	list, err := os.ReadFile(w.p("cfg/sources.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	do := "correct " + file + " by hand"
	refused := func(why string) {
		t.Helper()
		for _, args := range [][]string{{"declare", "--here"}, {"declare", "house", "--here", "--what", "x", "--who", "me"}} {
			before := tree(t, w.p("house/.keep"))
			_, e := w.keep(1, args...)
			w.has(e, why)
			w.has(e, "Nothing was changed. What to do: "+do+"\n")
			w.hasNot(e, "attach it")
			for _, writes := range []string{"jq ", "checkout", " > ", "one of"} { // the file is there, and what is in it may stand nowhere else
				w.hasNot(e, writes)
			}
			if after := tree(t, w.p("house/.keep")); !maps.Equal(before, after) {
				t.Errorf("%s: changed", args)
			}
		}
	}
	for _, stored := range []bool{false, true} {
		if stored {
			w.keep(0, "put", w.write("in/a.txt", "a\n"), "--under", "house:W-1")
		}
		for text, why := range map[string]string{"null\n": "config.yaml: the name", "{}\n": "config.yaml: the name", "[]\n": "config.yaml: yaml:", "name: [\n": "config.yaml: yaml:",
			"name: garden\n": "config.yaml: what is missing", string(good) + "colour: red\n": "field colour not found"} {
			w.write("house/.keep/config.yaml", text)
			refused(why)
			w.write("cfg/sources.yaml", "{}\n") // and it does not get on the list
			refused(why)
			if now, _ := os.ReadFile(w.p("cfg/sources.yaml")); string(now) != "{}\n" {
				t.Errorf("the list has %s", now)
			}
			w.write("cfg/sources.yaml", string(list))
		}
		w.write("house/.keep/config.yaml", string(good))
		w.keep(0, "declare", "house", "--here", "--what", "what it rests on", "--who", "me")
	}
	if err := errors.Join(os.Remove(file), os.Mkdir(file, 0o700)); err != nil {
		t.Fatal(err)
	}
	do = "a file belongs there, and it is a folder: move " + file + " out of the way, and run this again"
	refused("config.yaml: is a directory")
}
