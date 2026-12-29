package cli

import (
	"strings"
	"testing"
)

func TestARefusalNamesTheNewName(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	for _, n := range []string{"a", "b", "c"} {
		w.write("in/lab/W-1/"+n+".txt", n+"\n")
	}
	w.keep(0, "put", "work", w.p("in/lab"))
	w.project("house", "was: [work/lab]", "main", "a")
	w.goneTo("house", map[string]string{"lab/W-1/a.txt": "W-1/a-2.txt", "lab/W-1/b.txt": "W-1/b.txt", "lab/W-1/c.txt": "W-1/c.txt"})
	for _, args := range [][]string{{w.p("in/lab/W-1/a.txt"), "--name", "lab/W-1/a.txt"}, {w.p("in/lab")}, {w.p("in/lab/W-1/a.txt"), "--under", "Lab/W-1"}} {
		_, e := w.keep(2, append([]string{"put", "work"}, args...)...)
		w.has(e, "work/lab/W-1/a.txt is called W-1/a-2.txt in house now. A new version of it: keep put --under house:W-1 --name a-2.txt FILE. Nothing was stored")
	}
	_, e := w.keep(1, "put", "work", w.p("in/lab/W-1/b.txt"), "--name", "lab/W-1/b.txt") // this one kept its name
	w.has(e, "work/lab has moved to the source house: keep put --under house:W-1 --name b.txt FILE. Nothing was stored")
	w.write("in/more/lab/W-1/b.txt", "b1\n")
	_, e = w.keep(1, "put", "work", w.p("in/more/lab")) // and none was given here
	w.has(e, "work/lab has moved to the source house: keep put --under house:TASK FILE. Nothing was stored")
	out, _ := w.keep(0, "put", w.write("in/other.txt", "b2\n"), "--under", "house:W-1", "--name", "b.txt", "--refs") // what it says to do
	w.has(out, "keep:house/W-1/b.txt sha256:")
}

// A name that begins with a dash: the line to copy has it hanging on its flag, --name=-x.txt. Written apart, keep took the name
// for a flag and refused its own line.
func TestTheLineToCopyTakesANameWithADash(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.write("in/plot/W-9/a.txt", "a\n")
	w.keep(0, "put", "work", w.p("in/plot"))
	w.project("house", "was: [work/plot]", "main", "a")
	w.project("barn", "was: [work/plot]", "main", "a")
	f := w.write("new.txt", "new\n")
	for _, args := range [][]string{{"put", "work", f, "--name", "plot/W-9/-x.txt"}, {"add", "plot/W-9", f, "--source", "work", "--name=-x.txt"}} {
		_, e := w.keep(2, args...) // two projects have the line, so it asks
		for _, project := range []string{"barn", "house"} {
			line := map[string]string{"put": "keep put --under ", "add": "keep add "}[args[0]] + project + ":W-9 --name=-x.txt"
			w.has(e, "\n  "+line+" FILE\n")
			words := append(strings.Fields(strings.TrimPrefix(line, "keep ")), f) // as it stands
			if args[0] == "put" {
				words = append(words, "--refs")
			}
			out, _ := w.keep(0, words...)
			w.has(out, "keep:"+project+"/W-9/-x.txt sha256:")
		}
	}
}

// A file that lay right in the folder that moved, and has another name at the top of the project: the line for a new version of it
// named a folder TASK, and run as it stood it stored a second file, TASK/readme-2.txt. Now the line stores the new version.
func TestANewVersionOfAFileAtTheTopOfAProject(t *testing.T) { // INV-33
	for _, verb := range []string{"put", "add"} {
		w := newWorld(t)
		w.papers()
		w.write("in/lab/readme.txt", "first\n")
		w.keep(0, "put", "work", w.p("in/lab"))
		w.project("house", "was: [work/lab]", "main", "a")
		w.goneTo("house", map[string]string{"lab/readme.txt": "readme-2.txt"})
		w.Chdir(w.p("."))
		f := w.write("v2.txt", "second\n")
		args, line := []string{"put", "work", f, "--name", "lab/readme.txt"}, "keep put house --under . --name readme-2.txt"
		if verb == "add" {
			args, line = []string{"add", "lab", f, "--source", "work", "--name", "readme.txt"}, "keep add . --source house --name readme-2.txt"
		}
		_, e := w.keep(2, args...)
		w.has(e, "work/lab/readme.txt is called readme-2.txt in house now. A new version of it: "+line+" FILE. Nothing was stored")
		w.keep(0, append(strings.Fields(strings.TrimPrefix(line, "keep ")), f)...) // as it stands
		out, _ := w.keep(0, "latest", "house")
		w.has(out, "readme-2.txt")
		w.hasNot(out, "TASK")
		if lines := strings.Count(strings.TrimSpace(out), "\n") + 1; lines != 1 {
			t.Fatalf("%s: house has %d files, want the one:\n%s", verb, lines, out)
		}
		out, _ = w.keep(0, "latest", "house", "readme-2.txt")
		w.want(out, "second\n")
	}
}

// Asked with the name of a source where a project stands, the line to copy has the --name that was given, as the lines for an old
// name have: by the line without it the file was stored under the name it has on the disk.
func TestTheLineForASourceThatIsNoProjectHasTheName(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	for line, args := range map[string][]string{
		"keep put work --under W-2 --name 'c 1.txt'":  {"put", "--under", "work:W-2", "--name", "c 1.txt", f},
		"keep add W-2 --source work --name 'c 1.txt'": {"add", "work:W-2", "--name", "c 1.txt", f},
		"keep put work --under W-3":                   {"put", "--under", "work:W-3", f},
	} {
		_, e := w.keep(2, args...)
		w.has(e, "work is a source, but no project: "+line+" FILE. Nothing was stored.")
		words := strings.Fields(strings.TrimPrefix(strings.ReplaceAll(line, "'c 1.txt'", "c_1.txt"), "keep ")) // as it stands, but for the quotes
		for i := range words {
			words[i] = strings.ReplaceAll(words[i], "c_1.txt", "c 1.txt")
		}
		w.keep(0, append(words, f)...)
	}
	out, _ := w.keep(0, "latest", "work")
	for _, name := range []string{"W-2/c 1.txt", "W-3/a.txt"} {
		w.has(out, name)
	}
	w.hasNot(out, "W-2/a.txt")
}
