package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// goneTo puts these files of the first arrival of work into a project, as whoever moves by hand does: each with the name it had.
func (w *world) goneTo(project string, names map[string]string) {
	w.Helper()
	from, to := w.p("root/work/arrivals/000001"), w.p(project+"/.keep/arrivals/1000000001")
	if err := os.CopyFS(to, os.DirFS(from)); err != nil {
		w.Fatal(err)
	}
	b, _ := os.ReadFile(to + "/record.json")
	var r map[string]any
	if err := json.Unmarshal(b, &r); err != nil {
		w.Fatal(err)
	}
	r["arrival"], r["format"] = 1000000001, 2
	set := []any{}
	for _, m := range r["set"].([]any) {
		m := m.(map[string]any)
		if now := names[m["path"].(string)]; now != "" {
			m["was"], m["path"], m["at"] = "work/"+m["path"].(string), now, "1000"+m["at"].(string)
			set = append(set, m)
		}
	}
	r["set"] = set
	b, _ = json.Marshal(r)
	os.Remove(to + "/record.json")
	w.write(project+"/.keep/arrivals/1000000001/record.json", string(b))
}

// tops hands over what lies in a folder, each thing by itself, so that names begin below it.
func (w *world) tops(folder string) (out []string) {
	all, _ := filepath.Glob(w.p(folder) + "/*")
	return all
}

func TestOneFileDoesNotSpeakForItsFolder(t *testing.T) { // INV-33
	for _, c := range []struct {
		names map[string]string
		under string
		to    string   // or
		ask   []string // the places it asks about
	}{
		{map[string]string{"lab/0readme.txt": "W-9/0readme.txt", "lab/W-1/page.txt": "W-1/page.txt"}, "lab/W-1", "W-1", nil},
		{map[string]string{"lab/A-1/page.txt": "old/A-1/page.txt", "lab/B-2/page.txt": "B-2/page.txt"}, "lab/B-2", "B-2", nil},
		{map[string]string{"lab/A-1/page.txt": "old/A-1/page.txt", "lab/B-2/page.txt": "B-2/page.txt"}, "lab/A-1", "old/A-1", nil},
		{map[string]string{"lab/A-1/page.txt": "old/A-1/page.txt", "lab/B-2/page.txt": "B-2/page.txt"}, "lab/C-3", "", []string{"old/C-3", "C-3"}},
		{map[string]string{"lab/index.md": "about/index.md"}, "lab/C-3", "", []string{"about/C-3", "C-3"}},
		{map[string]string{"lab/A-1/a.txt": "old/A-1/a.txt", "lab/B-2/b.txt": "old/B-2/b.txt"}, "lab/C-3", "old/C-3", nil},
	} {
		w := newWorld(t)
		w.papers()
		for old := range c.names {
			w.write("in/"+old, old+"\n")
		}
		w.keep(0, append([]string{"put", "work"}, w.tops("in")...)...)
		w.project("house", "was: [work/lab]", "main", "a")
		w.goneTo("house", c.names)
		f := w.write("new.txt", "new\n")
		if c.to != "" {
			out, _ := w.keep(0, "put", "work", f, "--under", c.under, "--refs")
			w.has(out, "keep:house/"+c.to+"/new.txt ")
			_, e := w.keep(1, "put", "work", f, "--name", c.under+"/z.txt")
			w.has(e, "has moved to the source house: keep put --under house:"+c.to+" --name z.txt FILE. Nothing was stored")
			continue
		}
		for line, args := range map[string][]string{"keep put --under house:%s FILE": {"put", "work", f, "--under", c.under}, "keep put --under house:%s --name z.txt FILE": {"put", "work", f, "--name", c.under + "/z.txt"},
			"keep add house:%s FILE": {"add", c.under, f, "--source", "work"}} {
			_, e := w.keep(2, args...)
			for _, to := range c.ask {
				w.has(e, "\n  "+fmt.Sprintf(line, to)+"\n")
			}
		}
	}
}

func TestTwoProjectsWithOneOldFolder(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("in/lab/W-1/a.txt", "a\n")
	w.keep(0, "put", "work", w.p("in/lab"))
	w.project("alpha", "was: [work/lab]", "main", "a")
	w.project("beta", "was: [work/lab]", "main", "a")
	_, e := w.keep(2, "put", "work", f, "--under", "lab/W-1")
	w.has(e, "\n  keep put --under alpha:W-1 FILE\n  keep put --under beta:W-1 FILE\n")
	w.goneTo("beta", map[string]string{"lab/W-1/a.txt": "W-1/a.txt"})
	for _, task := range []string{"W-1", "W-2"} { // the records say whose they are
		out, _ := w.keep(0, "put", "work", f, "--under", "lab/"+task, "--refs")
		w.has(out, "keep:beta/"+task+"/a.txt ")
	}
}

func TestANeighbourIsNoNewerVersion(t *testing.T) { // INV-20: nobody said that W-2 moved
	w := newWorld(t)
	w.papers()
	w.write("in/lab/W-1/a.txt", "one\n")
	w.write("in/lab/W-2/a.txt", "two\n")
	w.keep(0, "put", "work", w.p("in/lab"))
	line, _ := w.keep(0, "latest", "work", "lab/W-2/", "--refs")
	w.project("house", "", "main", "a")
	w.goneTo("house", map[string]string{"lab/W-1/a.txt": "lab/W-1/a.txt"})
	w.clock("2026-12-28T20:00:00Z")
	w.keep(0, "put", "house", w.write("in/a.txt", "its own\n"), "--under", "lab/W-2")
	out, _ := w.keep(0, "check", "--refs-in", w.write("r.md", line), "--json")
	w.has(out, `"older":false`)
	_, e := w.keep(0, "latest", "work", "lab/W-2/a.txt")
	w.hasNot(e, "house")
}

func TestARenamedFileIsNotStoredBesideItself(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("in/lab/W-1/a.txt", "a\n")
	w.write("in/lab/W-1/b.txt", "b\n")
	w.keep(0, "put", "work", w.p("in/lab"))
	w.project("house", "was: [work/lab]", "main", "a")
	w.goneTo("house", map[string]string{"lab/W-1/a.txt": "W-1/a-2.txt", "lab/W-1/b.txt": "W-1/b.txt"})
	_, e := w.keep(2, "put", "work", f, "--under", "lab/W-1")
	w.has(e, "work/lab/W-1/a.txt is called W-1/a-2.txt in house now. A new version of it: keep put --under house:W-1 --name a-2.txt FILE.")
	w.keep(0, "put", "work", w.p("in/lab/W-1/b.txt"), "--under", "lab/W-1")
}

func TestAProjectOffTheListIsNoFolder(t *testing.T) { // INV-33
	w := newWorld(t)
	w.project("trips", "", "main", "a")
	w.project("house", "", "main", "a")
	w.write("cfg/sources.yaml", "look-in: ["+w.dir+"]\nhouse: "+w.p("house/.keep")+"\n")
	f := w.write("in/a.txt", "a\n")
	for _, under := range []string{"trips/W-7", "trips:W-7"} {
		_, e := w.keep(2, "put", "house", f, "--under", under)
		w.has(e, "house or trips?")
		w.has(e, ". There is a project of that name in "+w.real("trips/.keep"))
	}
}

// Files and folders move at random, and the model knows where each went. keep may ask, or say that it is not sure; what it says or
// does without a doubt has to be what the model knows.
func TestOldNamesAgainstAModel(t *testing.T) { // INV-20, INV-33
	stored, asked := 0, 0
	for round := range 4 {
		r := rand.New(rand.NewPCG(12, uint64(round)))
		t.Run(fmt.Sprint(round), func(t *testing.T) {
			w := newWorld(t)
			w.papers()
			// lab/, two folders of tasks in it, and one more level
			folders := []string{"lab", "lab/A-1", "lab/B-2", "lab/A-1/raw", "lab/C-3"}
			if round%3 == 2 {
				folders = append(folders, "lab/deep", "lab/deep/D-4")
			}
			var files []string
			for _, d := range folders {
				for i := range 1 + r.IntN(3) {
					f := fmt.Sprintf("%s/%s.txt", d, []string{"page", "index", "0readme"}[i])
					files = append(files, f)
					w.write("in/"+f, "old "+f+"\n")
				}
			}
			w.keep(0, "put", "work", w.p("in/lab"))
			// the model: the folder nearest above a file that was moved by itself takes it along
			went := map[string]string{"lab": []string{"", "", "lab", "attic/lab"}[r.IntN(4)]}
			if slices.Contains(folders, "lab/deep") {
				went["lab/deep"] = "" // a was line of its own
			}
			for i, d := range folders[1:5] {
				if r.IntN(3) == 0 {
					went[d] = fmt.Sprintf("moved%d/%s", i, path.Base(d))
				}
			}
			var place func(d string) string
			place = func(d string) string {
				if to, ok := went[d]; ok {
					return to
				}
				return path.Join(place(path.Dir(d)), path.Base(d))
			}
			truth, recorded, taken := map[string]string{}, map[string]string{}, map[string]bool{}
			for i, f := range files {
				truth[f] = path.Join(place(path.Dir(f)), path.Base(f))
				if r.IntN(5) == 0 { // filed by itself
					truth[f] = fmt.Sprintf("alone%d/%s", i, path.Base(f))
				}
				for taken[truth[f]] {
					truth[f] = fmt.Sprintf("again%d/%s", i, path.Base(f))
				}
				taken[truth[f]] = true
				if r.IntN(6) > 0 {
					recorded[f] = truth[f]
				}
			}
			if len(recorded) == 0 {
				return
			}
			rules := "was: [work/lab]"
			if went["lab/deep"] == "" && slices.Contains(folders, "lab/deep") {
				rules = "was: [work/lab, work/lab/deep]"
			}
			said := round%4 != 3 // or only the records say it
			if !said {
				rules = ""
			}
			w.project("house", rules, "main", "a")
			w.goneTo("house", recorded)
			// new versions, and files of the project's own that have the names an old file would have elsewhere
			w.clock("2026-12-28T20:00:00Z")
			newer, next := map[string]bool{}, map[string][]string{}
			comes := func(at, text string) bool { // nothing is stored at the top of a project
				d := path.Dir(at)
				if d != "." {
					next[d] = append(next[d], w.write("next/"+at, text))
				}
				return d != "."
			}
			for _, f := range files {
				if recorded[f] != "" && r.IntN(2) == 0 {
					newer[f] = comes(truth[f], "new "+f+"\n")
				}
				for _, own := range []string{f, strings.TrimPrefix(f, "lab/")} {
					if !taken[own] && r.IntN(3) == 0 {
						taken[own] = true
						comes(own, "of the house\n")
					}
				}
			}
			for _, d := range slices.Sorted(maps.Keys(next)) {
				w.keep(0, append([]string{"put", "house", "--under", d}, next[d]...)...)
			}
			lines, _ := w.keep(0, "latest", "work", "--refs")
			out, _ := w.keep(0, "check", "--refs-in", w.write("r.md", lines), "--json")
			var j struct {
				Refs []struct {
					Line  int
					Older bool
				}
			}
			if err := json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[0]), &j); err != nil {
				t.Fatal(err)
			}
			name := regexp.MustCompile(`^keep:work/(.*) sha256:`)
			for i, l := range strings.Split(strings.TrimSpace(lines), "\n") {
				f := name.FindStringSubmatch(l)[1]
				if j.Refs[i].Older && !newer[f] || newer[f] && !j.Refs[i].Older {
					t.Errorf("%s: older is %v, new version is %v; it went to %s\nrecords: %v", f, j.Refs[i].Older, newer[f], truth[f], recorded)
				}
				if r.IntN(6) > 0 {
					continue
				}
				_, e := w.keep(0, "latest", "work", f)
				if at := regexp.MustCompile(`which has another version, read \S+: keep:house/(.*) sha256:`).FindStringSubmatch(e); newer[f] != (at != nil) || at != nil && at[1] != truth[f] {
					t.Errorf("latest %s: %s\nit went to %s", f, e, truth[f])
				}
			}
			shown := func(d string) bool { // a folder that moved apart, and no record of it: nobody can know
				for ; d != "."; d = path.Dir(d) {
					if to, ok := went[d]; ok {
						for f, now := range recorded {
							if strings.HasPrefix(f, d+"/") && now == path.Join(to, strings.TrimPrefix(f, d+"/")) {
								return true
							}
						}
						return false
					}
				}
				return false
			}
			for _, d := range append(folders, "lab/E-5") {
				if !shown(d) {
					continue
				}
				var o, e strings.Builder
				code := Execute([]string{"put", "work", w.write("in/new.txt", "x\n"), "--under", d, "--dry-run", "--refs"}, &o, &e)
				at := regexp.MustCompile(`would be cited as keep:(\S+)/new.txt|keep put --under (\S+) FILE\. Nothing`).FindStringSubmatch(o.String() + e.String())
				switch {
				case code == 2:
					if asked++; !strings.Contains(e.String(), "Say it yourself") {
						t.Errorf("%s: %s", d, e.String())
					}
				case at == nil:
					t.Errorf("%s: exit %d: %s%s", d, code, o.String(), e.String())
				default:
					stored++
					want := path.Join("house", place(d))
					if !said {
						want = "work/" + d
					}
					if got := strings.TrimSuffix(strings.Replace(at[1]+at[2], ":", "/", 1), "/TASK"); got != want {
						t.Errorf("%s goes to %s, and not to %s\nrecords: %v", d, got, want, recorded)
					}
				}
			}
		})
	}
	t.Logf("%d stored, %d asked for", stored, asked)
	if stored < 12 || asked < 5 {
		t.Errorf("%d were stored and %d asked for: this shows little", stored, asked)
	}
}
