package cli

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The lines that bring a lost config.yaml back are run as they are printed: none writes the text of the source that was moved in,
// and that text hides no record of the project itself, also when the source went on after the project had begun.
func TestALostRuleComesBackFromTheProjectItself(t *testing.T) { // INV-5
	if _, err := exec.LookPath("jq"); err != nil {
		t.Skip(err)
	}
	for name, c := range map[string]struct {
		own, git bool
		want     int // lines to run
	}{"only moved in": {}, "only moved in, committed": {git: true, want: 1}, "own arrival": {own: true, want: 1}} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.keep(0, "declare", "notes", "--kind", "files", "--what", "old notes", "--who", "me", "--every", "none")
			w.keep(0, "put", "notes", "--under", "trips/W-1", w.write("in/a.txt", "one\n"))
			w.project("trips", "was: [notes/trips]", "main", "a")
			if c.own { // the clock of what is moved in after it is ahead of this one
				w.clock("2026-12-20T20:00:00Z")
				w.keep(0, "add", "trips:W-2", w.write("in/b.txt", "two\n"))
				w.clock("2026-12-26T20:00:00Z")
			}
			w.moveIn("", 1)
			config := w.p("trips/.keep/config.yaml")
			if c.git {
				w.git(w.p("trips"), "add", "-A")
				w.git(w.p("trips"), "commit", "-qm", "x")
			}
			had, _ := os.ReadFile(config)
			t.Chdir(w.p("trips"))
			for _, args := range [][]string{{"check", "trips"}, {"declare", "trips", "--here"}} {
				os.Remove(config) // the line before has brought it back
				want := 4
				if args[0] == "declare" {
					want = 1
				}
				out, note := w.keep(want, args...)
				ran := 0
				for _, l := range strings.Split(out+note, "\n") {
					for _, start := range []string{"jq -j ", "git -C "} {
						if _, line, found := strings.Cut(l, ": "+start); found {
							ran++
							if b, err := exec.Command("sh", "-c", start+line).CombinedOutput(); err != nil {
								t.Fatalf("%s%s: %v %s", start, line, err, b)
							}
							if got, _ := os.ReadFile(config); string(got) != string(had) {
								t.Fatalf("%s%s wrote:\n%s", start, line, got)
							}
						}
					}
				}
				if ran != c.want {
					t.Fatalf("%d lines to run, want %d:\n%s%s", ran, c.want, out, note)
				}
			}
		})
	}
}

// Git and a record both have the text: the newer comes first, and the other is no second step.
func TestTheNewerTextOfALostRuleComesFirst(t *testing.T) { // INV-5
	w := newWorld(t)
	w.checkout("trips")
	w.rule("trips", "closed: moved")
	w.git(w.p("trips"), "commit", "-qam", "y") // the clock of git is the real one
	config := w.p("trips/.keep/config.yaml")
	for _, c := range []struct{ now, first, second string }{
		{"2026-12-26T20:00:00Z", " checkout HEAD ", "jq -j "}, {"2099-01-01T20:00:00Z", "jq -j ", " checkout HEAD "},
	} {
		w.clock(c.now)
		b, _ := os.ReadFile(config)
		w.write("trips/.keep/config.yaml", strings.Replace(string(b), "closed: moved\n", "", 1))
		w.keep(0, "add", "trips:W-1", w.write("in/"+c.now[:4]+".txt", c.now))
		os.Remove(config)
		out, note := w.keep(4, "check", "trips")
		_, lines, _ := strings.Cut(out+note, "trips: to have ")
		one, two, found := strings.Cut(lines, "trips: or, only if that does not work, to have ")
		if !found || !strings.Contains(one, c.first) || !strings.Contains(two, c.second) {
			t.Fatalf("at %s:\n%s%s", c.now, out, note)
		}
		w.write("trips/.keep/config.yaml", string(b))
	}
}
