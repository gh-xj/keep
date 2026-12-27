package cli

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// posts is a source that a look at everything finds 1 November, noon in Los Angeles, and every day after.
func (w *world) posts() {
	w.Helper()
	w.keep(0, "declare", "posts", "--what", "posts", "--who", "people", "--kind", "rows", "--every", "none", "--quiet", "none", "--id", "id", "--time", "ts", "--zone", "UTC")
}

func (w *world) november(d int) { w.clock(fmt.Sprintf("2026-11-%02dT20:00:00Z", d)) }

func (w *world) saw(names ...string) string {
	return "--saw=" + w.write("in/list", strings.Join(names, "\n")+"\n")
}

func (w *world) post(object string, ids ...string) string {
	b := ""
	for _, i := range ids {
		b += fmt.Sprintf(`{"id":%q,"ts":"2026-10-01T00:00:00Z"}`+"\n", i)
	}
	return w.write("in/"+object+".jsonl", b)
}

// gone gives the lines of latest --gone without what is the same in all of them.
func (w *world) gone(args ...string) string {
	w.Helper()
	out, _ := w.keep(0, append([]string{"latest", "posts", "--gone"}, args...)...)
	return strings.NewReplacer("2026-11-", "", "T20:00Z", "", "\t", " ", "\n", "; ").Replace(out)
}

func (w *world) want(got, want string) {
	w.Helper()
	if got != want {
		w.Fatalf("got  %s\nwant %s", got, want)
	}
}

func TestGoneBackAndOwed(t *testing.T) { // INV-23, INV-24
	w := newWorld(t)
	w.posts()
	w.november(1)
	w.keep(0, "put", "posts", w.post("ann", "a", "b"))
	if b, _ := os.ReadFile(w.p("root/posts/arrivals/000001/record.json")); strings.Contains(string(b), "looks") {
		t.Fatal("a put without --saw writes something new")
	}
	if _, e := w.keep(4, "latest", "posts", "--gone"); !strings.Contains(e, "nobody has said yet") { // not an empty answer
		t.Fatal(e)
	}
	w.november(2)
	w.keep(0, "put", "posts", "--nothing", w.saw("ann#a", "ann#b", "ann#c"))
	w.want(w.gone(), "owed 02 ann#c; ")
	w.november(3)
	w.keep(0, "put", "posts", "--nothing", w.saw("ann#a", "ann#c"))
	w.want(w.gone(), "gone 03 ann#b; owed 02 ann#c; ")
	w.november(4)
	w.keep(0, "put", "posts", w.post("ann", "c"), w.saw("ann#a", "ann#b", "ann#c"))
	w.want(w.gone(), "back 04 ann#b; ")
	w.november(5) // the same list again: nothing but the record
	w.keep(0, "put", "posts", "--nothing", w.saw("ann#c", "ann#b", "ann#a", "ann#a", ""))
	if b, err := os.ReadFile(w.p("root/posts/arrivals/000005/SHA256SUMS")); err != nil || len(b) > 0 {
		t.Fatal(string(b), err)
	}
	if out, _ := w.keep(0, "latest", "posts", "ann"); strings.Count(out, "\n") != 3 {
		t.Fatal(out) // what is gone is still given back
	}
}

func TestNamesOfFilesAndFolders(t *testing.T) { // INV-24
	w := newWorld(t)
	w.keep(0, "declare", "posts", "--what", "x", "--who", "x", "--kind", "files", "--every", "none", "--zone", "UTC")
	w.november(1)
	w.write("in/v1/info.json", "1")
	w.write("in/raw__a.csv", "2")
	w.keep(0, "put", "posts", w.p("in/v1"), w.p("in/raw__a.csv"), w.saw("v1", "v2", "v10/x", "raw__a.csv"))
	w.want(w.gone(), "owed 01 v10/x; owed 01 v2; ") // v1 is a folder, and something in it was handed over
	w.november(2)
	w.keep(0, "put", "posts", "--nothing", "--of=v1", "--of=raw__*", w.saw("v1", "raw__b.csv")) // v10 is not in v1
	w.want(w.gone(), "gone 02 raw__a.csv; owed 02 raw__b.csv; owed 01 v10/x; owed 01 v2; ")
	w.want(w.gone("raw__*"), "gone 02 raw__a.csv; owed 02 raw__b.csv; ")
}

func TestWhatALookCannotSay(t *testing.T) {
	w := newWorld(t)
	w.posts()
	list := w.saw("ann#a")
	w.keep(2, "put", "posts", "--nothing", "--of=ann")
	w.keep(2, "put", "posts", "--nothing", "--of=", list)
	w.keep(2, "put", "posts", "--nothing", "--of=an", list) // the list has what is in no part
	w.keep(2, "put", "posts", "--nothing", "--taken=2026-01-01", list)
	w.keep(2, "put", "posts", "--nothing", "--partial", list) // one batch of many is not all that is there
	w.keep(2, "put", "posts", "--nothing", "--saw="+w.p("nowhere"))
	if left, _ := os.ReadDir(w.p("root/posts/arrivals")); len(left) > 0 {
		t.Fatal("something was stored")
	}
	c := program("put", "posts", "--nothing", "--saw", "-")
	c.Stdin = strings.NewReader("ann#a\n")
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatal(string(b), err)
	}
	out, _ := w.keep(0, "latest", "posts", "--gone")
	w.want(out, "owed\t2026-12-26T20:00Z\tann#a\n")
	out, _ = w.keep(0, "latest", "posts", "--gone", "--json")
	w.want(out, `{"state":"owed","since":"2026-12-26T20:00:00Z","name":"ann#a"}`+"\n")
	w.keep(2, "latest", "posts", "--gone", "--to", w.p("out"))
	w.keep(2, "latest", "posts", "--gone", "--since", "1")
	w.keep(2, "latest", "keep:posts/ann#a sha256:0123456789abcdef", "--gone")
	w.keep(0, "put", "posts", "--nothing", "--saw", "/dev/null") // nothing at all is a list too
	w.keep(1, "check", "posts")
}

func TestFarLessRingsUntilItIsSettled(t *testing.T) { // INV-25, INV-15, INV-16
	w := newWorld(t)
	w.posts()
	all := []string{"ann#a", "ann#b", "ann#c", "ann#d", "ann#e"}
	put := func(d int, args ...string) {
		w.november(d)
		w.keep(0, append([]string{"put", "posts", "--nothing"}, args...)...)
	}
	put(1, w.saw(all...))
	put(2, w.saw(all[:3]...)) // half or more is an ordinary day
	w.keep(0, "check", "posts")
	line := "posts: arrival 3 saw less than half of what had been there: 0 instead of 3\n"
	for d, n := range []int{0, 1, 0} { // and one line, whatever comes next
		put(3+d, w.saw(all[:n]...))
		out, _ := w.keep(1, "check", "posts")
		w.want(out, line)
		w.want(w.gone(), "owed 01 ann#a; owed 01 ann#b; owed 01 ann#c; gone 02 ann#d; gone 02 ann#e; ")
	}
	put(6, w.saw(all...)) // it sees them again
	w.keep(0, "check", "posts")
	put(7, w.saw("ann#a"))
	w.keep(1, "check", "posts")
	w.edit("posts", "explained:\n  - {arrival: 7, why: he cleared it}\n")
	w.keep(0, "check", "posts")
	w.want(w.gone(), "owed 01 ann#a; gone 07 ann#b; gone 07 ann#c; gone 07 ann#d; gone 07 ann#e; ")
	put(8, w.saw("ann#a"))
	w.keep(0, "check", "posts")

	put(9, "--partial", "--of=ann", w.saw("ann#a")) // part by part, and one that failed says nothing
	put(10, "--partial", "--of=bob", w.saw("bob#a", "bob#b"))
	put(11, "--partial", "--of=bob", "--failed=bob", w.saw())
	out, _ := w.keep(1, "check", "posts")
	w.has(out, "parts not read: 1")
	if strings.Contains(out, "half") {
		t.Fatal(out)
	}
	w.want(w.gone("bob"), "owed 10 bob#a; owed 10 bob#b; ")
	put(12, "--of=ann", "--of=bob", w.saw("ann#a"))
	out, _ = w.keep(1, "check", "posts")
	w.has(out, "arrival 12 saw less than half of what had been there: 0 instead of 2")
	w.edit("posts", "void:\n  - {arrival: 12, why: wrong folder}\n")
	out, _ = w.keep(1, "check", "posts")
	if strings.Contains(out, "half") {
		t.Fatal(out)
	}
}

// Whole looks, looks at parts, broken and void ones at random: what latest --gone says is what comes out
// of the lists themselves, and the last list can be put together again without keep.
func TestTheListsAddUp(t *testing.T) { // INV-23, INV-24, INV-10
	type look struct {
		parts  []string
		list   map[string]bool
		failed bool
		had    []string
	}
	within := func(part, name string) bool { return part == "" || strings.HasPrefix(name, part+"#") }
	for seed := range int64(6) {
		rnd := rand.New(rand.NewSource(seed))
		w := newWorld(t)
		w.posts()
		there := map[string]bool{}
		var names []string
		for _, o := range []string{"ann", "bob"} {
			for _, i := range "abcde" {
				names = append(names, o+"#"+string(i))
				there[names[len(names)-1]] = rnd.Intn(3) > 0
			}
		}
		var looks []look
		for d := 1; d <= 10; d++ {
			for range 3 {
				n := names[rnd.Intn(len(names))]
				there[n] = !there[n]
			}
			l := look{parts: [][]string{{""}, {""}, {"ann"}, {"bob"}, {"ann", "bob"}}[rnd.Intn(5)], list: map[string]bool{}, failed: rnd.Intn(6) == 0}
			broken := rnd.Intn(5) == 0 && d < 10
			var args, list []string
			for _, n := range names {
				if there[n] && !broken && slices.ContainsFunc(l.parts, func(p string) bool { return within(p, n) }) {
					l.list[n] = true
					list = append(list, n)
				}
			}
			for _, p := range l.parts {
				if p != "" {
					args = append(args, "--of="+p)
				}
			}
			if l.failed {
				args = append(args, "--failed=something")
			}
			if len(list) > 0 && rnd.Intn(2) == 0 {
				l.had = list[:1]
				o, i, _ := strings.Cut(list[0], "#")
				args = append(args, w.post(o, i))
			} else {
				args = append(args, "--nothing")
			}
			w.november(d)
			w.keep(0, append([]string{"put", "posts", w.saw(list...)}, args...)...)
			looks = append(looks, l)
		}
		void := map[int]bool{}
		for round := range 3 {
			last, since, state, held := map[string]int{}, map[string]int{}, map[string]string{}, map[string]bool{}
			for d, l := range looks {
				if void[d+1] {
					continue
				}
				for _, n := range l.had {
					held[n] = true
				}
				for _, p := range l.parts {
					seen := 0
					for n := range l.list {
						if within(p, n) {
							seen++
						}
					}
					if l.failed || seen*2 < last[p] {
						continue
					}
					last[p] = seen
					for _, n := range names {
						if was := state[n]; within(p, n) && l.list[n] != (was == "here" || was == "back") {
							state[n] = map[string]string{"": "here", "gone": "back", "here": "gone", "back": "gone"}[was]
							if was == "" && !l.list[n] {
								state[n] = ""
							}
							since[n] = d + 1
						}
					}
				}
			}
			want := ""
			for _, n := range names {
				if state[n] == "gone" || state[n] == "back" {
					want += fmt.Sprintf("%s %02d %s; ", state[n], since[n], n)
				}
				if !held[n] && (state[n] == "here" || state[n] == "back") {
					want += fmt.Sprintf("owed %02d %s; ", since[n], n)
				}
			}
			if want != "" {
				w.want(w.gone(), want)
			}
			if round == 0 {
				void[1+rnd.Intn(9)], void[1+rnd.Intn(9)] = true, true
				line := "void:\n"
				for n := range void {
					line += fmt.Sprintf("  - {arrival: %d, why: x}\n", n)
				}
				w.edit("posts", line)
			}
			if round == 1 { // one more look, compared with the lists of void arrivals too
				l := look{parts: []string{""}, list: map[string]bool{"ann#a": true, "ann#b": true, "ann#c": true, "ann#d": true, "bob#e": true}}
				w.november(11)
				w.keep(0, "put", "posts", "--nothing", w.saw(slices.Collect(func(yield func(string) bool) {
					for n := range l.list {
						yield(n)
					}
				})...))
				looks = append(looks, l)
				c := exec.Command("/bin/sh", "-c", `cat root/posts/arrivals/*/saw.txt | awk '{n = substr($0, 3); there[n] = /^\+/} END {for (n in there) if (there[n]) print n}' | sort`)
				c.Dir = w.dir
				b, err := c.CombinedOutput()
				if err != nil {
					t.Fatal(err)
				}
				w.want(string(b), "ann#a\nann#b\nann#c\nann#d\nbob#e\n")
			}
		}
	}
}

// A list that is lost makes the next one say more, not something else.
func TestALostListIsMadeUpFor(t *testing.T) { // INV-23
	w := newWorld(t)
	w.posts()
	for d, l := range [][]string{{"ann#a", "ann#b"}, {"ann#a", "ann#b", "ann#c"}} {
		w.november(d + 1)
		w.keep(0, "put", "posts", "--nothing", w.saw(l...))
	}
	if err := os.Chmod(w.p("root/posts/arrivals/000002"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(w.p("root/posts/arrivals/000002")); err != nil {
		t.Fatal(err)
	}
	w.keep(1, "latest", "posts", "--gone") // nobody can say
	w.edit("posts", "void:\n  - {arrival: 2, why: lost}\n")
	w.november(3)
	w.keep(0, "put", "posts", "--nothing", w.saw("ann#b", "ann#c"))
	w.want(w.gone(), "gone 03 ann#a; owed 01 ann#b; owed 03 ann#c; ")
}

// A big file is handed over when it is due and is at the source every day. The list has all that is there.
func TestWhatIsNotDueIsStillThere(t *testing.T) { // INV-25
	w := newWorld(t)
	w.keep(0, "declare", "posts", "--what", "x", "--who", "x", "--kind", "files", "--every", "none", "--zone", "UTC")
	w.november(1)
	w.write("in/a.db", "1")
	w.write("in/b.db", "2")
	w.keep(0, "put", "posts", w.p("in/a.db"), w.p("in/b.db"), w.saw("a.db", "b.db"))
	for d := 2; d < 5; d++ {
		w.november(d)
		w.keep(0, "put", "posts", "--nothing", w.saw("a.db", "b.db"))
		w.keep(0, "check", "posts")
		w.want(w.gone(), "")
	}
	w.november(5)
	w.keep(0, "put", "posts", "--nothing", w.saw())
	out, _ := w.keep(1, "check", "posts")
	w.has(out, "arrival 5 saw less than half of what had been there: 0 instead of 2")
}
