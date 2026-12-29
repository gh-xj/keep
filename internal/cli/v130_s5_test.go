package cli

import (
	"os"
	"testing"
)

// parted has plot/ of work moved: the rest into house, with the line for it, and the task W-10 into barn, which has no line.
func (w *world) parted(house, barn map[string]string) (file string) {
	w.Helper()
	w.papers()
	for _, f := range []string{"plot/W-9/a.txt", "plot/W-9/b.txt", "plot/W-10/a.txt", "plot/W-10/b.txt"} {
		w.write("in/"+f, f+"\n")
	}
	w.keep(0, "put", "work", w.p("in/plot"))
	w.project("barn", "", "main", "a")
	w.goneTo("barn", barn)
	w.project("house", "was: [work/plot]", "main", "a")
	if house != nil {
		w.goneTo("house", house)
	}
	return w.write("new.txt", "new\n")
}

func TestATaskThatWentToAnotherProject(t *testing.T) { // INV-33
	rest := map[string]string{"plot/W-9/a.txt": "W-9/a.txt", "plot/W-9/b.txt": "W-9/b.txt"}
	task := map[string]string{"plot/W-10/a.txt": "W-10/a.txt", "plot/W-10/b.txt": "W-10/b.txt"}
	for name, house := range map[string]map[string]string{"recorded": rest, "only the line": nil} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			f := w.parted(house, task)
			for _, args := range [][]string{{"put", "work", f, "--under", "plot/W-10"}, {"put", "work", f, "--under", "plot/W-10/raw"},
				{"put", "work", f, "--name", "plot/W-10/new.txt"}, {"add", "plot/W-10", f, "--source", "work"},
				{"put", "work", f, "--under", "plot/w-10"}, {"put", "work", f, "--under", "Plot/w-10/raw"}} { // the old folder in other capitals
				_, e := w.keep(2, args...)
				w.has(e, " house:W-10")
				w.has(e, " barn:W-10")
				w.has(e, "\nNothing was stored.\n") // once
			}
			for _, args := range [][]string{{"put", "work", f, "--name", "plot/W-10/c 1.txt"}, {"put", "work", f, "--under", "plot/W-10", "--name", "c 1.txt"},
				{"add", "plot/W-10", f, "--source", "work", "--name", "c 1.txt"}} { // the line to copy stores it under that name too
				_, e := w.keep(2, args...)
				w.has(e, " house:W-10 --name 'c 1.txt' FILE\n")
				w.has(e, " barn:W-10 --name 'c 1.txt' FILE\n")
			}
			for _, d := range []string{"W-9", "W-11"} { // nothing says that these went along
				out, _ := w.keep(0, "put", "work", f, "--under", "plot/"+d, "--refs")
				w.has(out, "keep:house/"+d+"/new.txt ")
			}
		})
	}
}

func TestOneFileOfATaskElsewhereDoesNotTakeTheTask(t *testing.T) { // INV-33
	w := newWorld(t)
	f := w.parted(map[string]string{"plot/W-10/a.txt": "W-10/a.txt"}, map[string]string{"plot/W-10/b.txt": "W-10/b.txt"})
	out, _ := w.keep(0, "put", "work", f, "--under", "plot/W-10", "--refs")
	w.has(out, "keep:house/W-10/new.txt ")
	_, e := w.keep(2, "put", "work", w.p("in/plot/W-10/b.txt"), "--under", "plot/W-10") // that very file is in the other one
	w.has(e, "work/plot/W-10/b.txt is called W-10/b.txt in barn now. A new version of it: keep put --under barn:W-10 --name b.txt FILE.")

	// moved before records had old names: the project has that folder, and only its line says from where
	w = newWorld(t)
	f = w.parted(nil, map[string]string{"plot/W-10/b.txt": "W-10/b.txt"})
	w.keep(0, "put", "house", w.write("own.txt", "own\n"), "--under", "W-10")
	out, _ = w.keep(0, "put", "work", f, "--under", "plot/W-10", "--refs")
	w.has(out, "keep:house/W-10/new.txt ")
	if _, err := os.Stat(w.p("barn/.keep/arrivals/1000000001")); err != nil {
		t.Fatal(err)
	}
}

// Only the line says that plot moved to house: no record of a project has a folder of it yet, which is how it is right after the
// line was written. An old name in other capitals then got a line to copy in the capitals as they were typed, and what was
// stored by it lay in a folder of its own (w-9 beside W-9), where neither latest nor check --refs-in by the old name found it.
func TestTheLineToCopyIsSpelledAsTheOldSourceHasIt(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	for _, f := range []string{"plot/W-9/a.txt", "plot/W-1/a.txt"} {
		w.write("in/"+f, "first\n")
	}
	w.keep(0, "put", "work", w.p("in/plot"))
	cited, _ := w.keep(0, "latest", "work", "plot/W-9/a.txt", "--refs")
	cite := w.write("cite.md", "see "+cited)
	w.project("house", "was: [work/plot]", "main", "a")
	w.Chdir(w.p("."))
	f := w.write("v2.txt", "second\n")
	for typed, say := range map[string]string{"plot/w-9": "house:W-9", "Plot/w-9/raw": "house:W-9/raw", "plot/w-11": "house:w-11", "plot/W-9": "", "PLOT/W-9/Raw": ""} {
		if out, e := w.keep(b2i(say != ""), "put", "work", f, "--under", typed, "--dry-run"); say != "" {
			w.has(e, "work/plot has moved to the source house: keep put --under "+say+" FILE. Nothing was stored.")
		} else {
			w.has(out+e, "house: folder W-9") // the task as it was written: it goes there
			w.has(out+e, "(plot in work has moved to the source house")
		}
	}
	_, e := w.keep(1, "add", "plot/w-9", f, "--source", "work", "--name", "a.txt")
	w.has(e, "work/plot has moved to the source house: keep add house:W-9 --name a.txt FILE. Nothing was stored")
	_, e = w.keep(1, "put", "work", f, "--name", "plot/w-9/a.txt")
	w.has(e, "work/plot has moved to the source house: keep put --under house:W-9 --name a.txt FILE. Nothing was stored.")
	w.clock("2026-12-28T20:00:00Z")
	out, _ := w.keep(0, "put", "--under", "house:W-9", "--name", "a.txt", f, "--refs") // as it stands
	w.has(out, "keep:house/W-9/a.txt sha256:")
	_, note := w.keep(0, "latest", "work", "plot/W-9/a.txt")
	w.has(note, "work/plot has moved to the project house, which has another version")
	out, e = w.keep(0, "check", "--refs-in", cite)
	w.has(out+e, "a newer version of what is cited came in since, in the project house")

	w.project("barn", "was: [work/plot]", "main", "a") // two have the line: the question is spelled the same way
	w.Chdir(w.p("."))
	_, e = w.keep(2, "add", "plot/w-1", f, "--source", "work", "--name", "out.txt")
	w.has(e, "\n  keep add barn:W-1 --name out.txt FILE\n  keep add house:W-1 --name out.txt FILE\n")
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// What docs/format.md says under "was." of the old command and capitals: the folder before a task is read as the name of a
// project is, in small letters. So any capitals of an old folder in small letters store into the project, and the old command for
// a folder with a capital letter of its own is refused, with the line to say. Nothing goes to a wrong place either way.
func TestTheOldCommandAndTheCapitalsOfItsFolder(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	w.write("in/plot/W-9/a.txt", "a\n")
	w.write("in/Barn/W-9/a.txt", "b\n")
	w.keep(0, "put", "work", w.p("in/plot"), w.p("in/Barn"))
	w.project("house", "was: [work/plot]", "main", "a")
	w.project("shed", "was: [work/Barn]", "main", "a")
	w.Chdir(w.p("."))
	f := w.write("new.txt", "new\n")
	for _, typed := range []string{"plot/W-9", "Plot/W-9", "PLOT/W-9"} {
		_, e := w.keep(0, "put", "work", f, "--under", typed, "--dry-run")
		w.has(e, "house: folder W-9 (plot in work has moved to the source house")
	}
	for _, typed := range []string{"Barn/W-9", "barn/W-9"} {
		_, e := w.keep(1, "put", "work", f, "--under", typed, "--dry-run")
		w.has(e, "work/Barn has moved to the source shed: keep put --under shed:W-9 FILE. Nothing was stored.")
	}
	_, e := w.keep(1, "put", "work", f, "--under", "plot/w-9", "--dry-run") // a task in other capitals
	w.has(e, "work/plot has moved to the source house: keep put --under house:W-9 FILE. Nothing was stored.")
}
