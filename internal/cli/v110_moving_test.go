package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// moveIn does by hand what docs/format.md says under "Moving old arrivals in by hand", with these arrivals of the source notes. Of
// one below zero the files come and are left out of set.
func (w *world) moveIn(rules string, arrivals ...int) {
	w.Helper()
	if _, err := os.Stat(w.p("trips/.keep")); err != nil {
		w.project("trips", rules, "main", "a")
	}
	keep, previous := w.p("trips/.keep"), ""
	for i, old := range arrivals {
		n, whole := 1000000001+i, old > 0
		old = max(old, -old)
		to := fmt.Sprintf("%s/arrivals/%d", keep, n)
		if err := os.CopyFS(to, os.DirFS(w.p(fmt.Sprintf("root/notes/arrivals/%06d", old)))); err != nil {
			w.Fatal(err)
		}
		b, _ := os.ReadFile(to + "/record.json")
		var r map[string]any
		if err := json.Unmarshal(b, &r); err != nil {
			w.Fatal(err)
		}
		r["arrival"], r["format"] = n, 2
		delete(r, "previous")
		if previous != "" {
			r["previous"] = previous
		}
		if !whole { // a slip: step 3 is done by hand
			delete(r, "set")
		}
		if set, ok := r["set"].([]any); ok {
			for _, m := range set {
				m := m.(map[string]any)
				m["path"] = strings.TrimPrefix(m["path"].(string), "trips/")
				m["at"] = fmt.Sprint(n) + m["at"].(string)[6:]
			}
		}
		b, _ = json.Marshal(r)
		os.Remove(to + "/record.json")
		if err := os.WriteFile(to+"/record.json", b, 0o400); err != nil {
			w.Fatal(err)
		}
		previous = fmt.Sprintf("%x", sha256.Sum256(b))
		w.write("trips/.keep/.last-1000", fmt.Sprintf("%d %s\n", n, previous))
	}
}

// The commands of the last step are run as they are written there: keep check passes when an arrival was forgotten, they do not.
func TestMovingByHandShowsWhatDidNotCome(t *testing.T) { // INV-5
	for _, tool := range []string{"bash", "jq", "comm"} {
		if _, err := exec.LookPath(tool); err != nil {
			t.Skip(err)
		}
	}
	b, _ := os.ReadFile("../../docs/format.md")
	_, doc, _ := strings.Cut(string(b), "**Moving old arrivals in by hand.**")
	doc, _, _ = strings.Cut(doc, "**Numbers per computer.**")
	_, commands, found := strings.Cut(doc, "```sh\n")
	commands, _, _ = strings.Cut(commands, "```")
	if !found || !strings.Contains(commands, "OLD=~/.local/share/keep/notes\n") {
		t.Fatal("the commands are gone from docs/format.md")
	}
	sha := func(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }
	for _, c := range []struct {
		come []int
		want []string // the end of each line: a file that did not come, then the times of an arrival
	}{
		{[]int{1, 2, 4}, []string{"2026-12-24T20:00:00Z"}}, // 3 is of another folder
		{[]int{1, 4}, []string{"  files/trips/W-1/a.txt", "2026-12-23T20:00:00Z", "2026-12-24T20:00:00Z", "2026-12-23T20:00:00Z\t" + sha("two\n")}},
		{[]int{-1, 2, 4}, []string{"2026-12-24T20:00:00Z", "2026-12-22T20:00:00Z\t" + sha("one\n")}},
		{[]int{1, 2}, []string{"2026-12-24T20:00:00Z", "2026-12-25T20:00:00Z", "2026-12-25T20:00:00Z\t" + sha("two\n")}},
	} {
		t.Run(fmt.Sprint(c.come), func(t *testing.T) {
			w := newWorld(t)
			w.keep(0, "declare", "notes", "--kind", "files", "--what", "w", "--who", "me", "--every", "none")
			for i, text := range []string{"one\n", "two\n", "of the house\n", "two\n"} {
				folder := "trips/W-1"
				if i == 2 {
					folder = "house/W-1"
				}
				w.clock(fmt.Sprintf("2026-12-%dT20:00:00Z", 22+i))
				w.keep(0, "put", "notes", "--under", folder, w.write("in/a.txt", text))
			}
			w.clock("2026-12-26T20:00:00Z")
			w.moveIn("was: [notes/trips]", c.come...)
			w.keep(0, "check", "trips")
			w.want(first(w.keep(0, "latest", "trips")), "W-1/a.txt\n")
			if err := os.CopyFS(w.p("my disk/notes"), os.DirFS(w.p("root/notes"))); err != nil {
				t.Fatal(err)
			}
			run := exec.Command("bash", "-c", strings.Replace(commands, "~/.local/share/keep/notes", "'"+w.p("my disk/notes")+"'", 1))
			run.Dir = w.p("trips/.keep")
			out, err := run.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) != len(c.want) {
				t.Fatalf("moved %v: %q", c.come, lines)
			}
			for i, l := range lines {
				if !strings.HasSuffix(l, c.want[i]) {
					t.Fatalf("moved %v: %q, want %q", c.come, l, c.want[i])
				}
			}
		})
	}
}

// The days of put --nothing come along, and the line for quiet in step 5 keeps them covered.
func TestMovingByHandKeepsTheQuietDays(t *testing.T) { // INV-32
	b, _ := os.ReadFile("../../docs/format.md")
	line := "{what: quiet, from: 3d, to: none, on: TODAY, why: \"...\"}"
	if !strings.Contains(string(b), line) {
		t.Fatal("the line is gone from docs/format.md")
	}
	w := newWorld(t)
	w.keep(0, "declare", "notes", "--kind", "files", "--what", "w", "--who", "me", "--every", "none", "--quiet", "3d")
	for i, day := range []string{"2026-12-22", "2026-12-23", "2026-12-24"} {
		w.clock(day + "T23:00:00Z")
		if i == 1 {
			w.keep(0, "put", "notes", "--nothing", "--covers", day)
			continue
		}
		w.keep(0, "put", "notes", "--covers", day, w.write("in/"+day+".csv", day))
	}
	w.clock("2026-12-26T20:00:00Z")
	w.moveIn("", 1, 2, 3)
	w.has(first(w.keep(1, "check", "trips")), "only \"nothing\" was said")
	w.rule("trips", "changed:\n  - "+strings.NewReplacer("TODAY", "2026-12-26", "...", "moved").Replace(line))
	w.keep(0, "check", "trips")
}
