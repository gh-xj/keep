package cli

import (
	"os"
	"testing"
)

func TestAWasThatLeadsNothingHere(t *testing.T) { // INV-33
	const note = "leads no old name here"
	for name, c := range map[string]struct{ was, says string }{
		"right":                       {"work/lab", ""},
		"a folder below":              {"work/lab/W-1", ""},
		"only of what failed":         {"work/broken", ""},
		"misspelt":                    {"work/lba", "was: work/lba " + note + ": work never had anything in that folder"},
		"beside a right one":          {"work/lab, work/lba", "was: work/lba " + note},
		"other capitals":              {"work/Lab", "was: work/Lab " + note},
		"a file":                      {"work/lab/W-1/a.txt", "was: work/lab/W-1/a.txt " + note},
		"of rows":                     {"chat/lab", "was: chat/lab " + note + ": chat keeps rows"},
		"a source not on the list":    {"wrok/lab", ""}, // it may have had that name once
		"a source with nothing in it": {"empty/lab", ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.papers()
			w.chat()
			w.keep(0, "declare", "empty", "--kind", "files", "--what", "x", "--who", "me", "--every", "none")
			w.write("in/lab/W-1/a.txt", "a\n")
			w.keep(0, "put", "work", w.p("in/lab"))
			w.keep(0, "put", "work", w.write("in/b.txt", "b\n"), "--under", "failed/broken")
			w.project("house", "was: ["+c.was+"]", "main", "a")
			out, e := w.keep(0, "check", "house")
			if out += e; c.says == "" {
				w.hasNot(out, note)
				return
			}
			w.has(out, c.says)
			w.hasNot(out, "was: work/lab leads")
			if name != "misspelt" {
				return
			}
			// not all of the old source is here: nobody knows
			if err := os.Rename(w.p("root/work/arrivals/000002"), w.p("away")); err != nil {
				t.Fatal(err)
			}
			out, e = w.keep(0, "check", "house")
			w.hasNot(out+e, note)
		})
	}
	w := newWorld(t) // what came along says that the line is right, whatever the old source has now
	w.papers()
	w.write("in/lab/W-1/a.txt", "a\n")
	w.keep(0, "put", "work", w.p("in/lab"))
	w.project("house", "was: [work/lba]", "main", "a")
	w.goneTo("house", map[string]string{"lab/W-1/a.txt": "W-1/a.txt"})
	w.rewrite("house/.keep/arrivals/1000000001/record.json", "work/lab/", "work/lba/")
	out, e := w.keep(0, "check", "house")
	w.hasNot(out+e, note)
}
