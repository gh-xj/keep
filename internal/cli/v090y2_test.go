package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestACommandGoesOnUnderTheNameItHas(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	f := w.write("notes.md", "fee 1\n")
	add := func(folder string) string {
		t.Helper()
		out, _ := w.keep(0, "add", folder, "--source", "work", "--", "grep", "-n", "fee", f)
		return strings.Fields(out)[0]
	}
	name := add("lab")
	m := regexp.MustCompile(`^keep:work/lab/grep-notes\.md(-[0-9a-f]{6}\.txt)$`).FindStringSubmatch(name)
	if m == nil {
		t.Fatal(name)
	}
	old := "grep" + m[1] // as 0.8.0 called it
	w.keep(0, "add", "was", "--source", "work", "--name", old, "--", "grep", "-n", "fee", f)
	w.write("notes.md", "fee 2\n")
	w.want(add("was"), "keep:work/was/"+old)
	w.want(add("lab"), name)
	w.want(first(w.keep(0, "latest", "work", "was/"+old)), "1:fee 2\n")
	out, _ := w.keep(1, "diff", "work", "was/"+old)
	w.has(out, "-1:fee 1\n+1:fee 2\n")
	// also when it only failed there, and when the file asked about is gone
	os.Remove(f)
	w.keep(3, "add", "lab", "--source", "work", "--", "grep", "-n", "fee", f)
	out, _ = w.keep(0, "latest", "work")
	w.has(out, "failed/lab/"+strings.TrimPrefix(name, "keep:work/lab/")+".stderr\n")
}

func TestWhatIsSearchedForIsInNoList(t *testing.T) { // INV-33: SHA256SUMS goes into git
	w := newWorld(t)
	w.project("trips", "", "main", "a")
	words := []string{"Marlowe", "张伟", "4155550123", "plainword"}
	f := w.write("in/notes.md", strings.Join(words, " ")+"\n")
	tool := w.write("bin/sometool", "#!/bin/sh\necho fine\n")
	if err := os.Chmod(tool, 0o755); err != nil {
		t.Fatal(err)
	}
	said := ""
	for _, x := range words {
		for _, command := range [][]string{{"grep", x, f}, {"grep", "-rn", "-e", x, f}, {tool, x}, {tool, "--for", x}, {"sh", "-c", "grep '" + x + "' " + f + " | cat"}, {"python3", "-c", "print('" + x + "')"},
			{"echo", "https://example.org/invite/" + x}, {"sh", "-c", "true https://example.org/" + x + "; cat " + f + " https://example.org/" + x + " || :"}, {"python3", "-c", "print('https://example.org/" + x + "')"}} {
			out, _ := w.keep(0, append([]string{"add", "trips:W-1", "--"}, command...)...)
			said += out
		}
	}
	lists, _ := filepath.Glob(w.p("trips/.keep/arrivals/*/SHA256SUMS"))
	if len(lists) != 9*len(words) {
		t.Fatal(lists)
	}
	for _, l := range lists {
		b, err := os.ReadFile(l)
		if err != nil {
			t.Fatal(err)
		}
		said += string(b)
	}
	w.has(said, "files/W-1/grep-notes.md-")
	for _, x := range words {
		if strings.Contains(said, x) {
			t.Errorf("%s is in a name:\n%s", x, said)
		}
	}
}

func TestTwoCommandsWithOneShortHashStayTwoFiles(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	at, _ := os.Getwd()
	seen, two := map[string]string{}, []string{}
	for i := 0; len(two) == 0; i++ {
		n := strconv.Itoa(i)
		h := sha256.Sum256([]byte(strings.Join([]string{at, "echo", "amount", n}, "\x00")))
		if k := hex.EncodeToString(h[:3]); seen[k] != "" {
			two = []string{seen[k], n}
		} else {
			seen[k] = n
		}
	}
	add := func(n string) string {
		t.Helper()
		out, _ := w.keep(0, "add", "lab", "--source", "work", "--", "echo", "amount", n)
		return strings.Fields(out)[0]
	}
	a, b := add(two[0]), add(two[1])
	if a == b || len(b) != len(a)+6 {
		t.Fatal(a, b)
	}
	w.want(add(two[0]), a)
	w.want(add(two[1]), b)
	odd := func() string { // a record cannot hold these bytes as they are
		out, _ := w.keep(0, "add", "lab", "--source", "work", "--", "echo", "\xff\xfe")
		return strings.Fields(out)[0]
	}
	w.want(odd(), odd())
}

func TestAHashThatIsTooShort(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "one\n")
	ref := strings.TrimSpace(first(w.keep(0, "put", "work", f, "--refs")))
	short := ref[:len(ref)-8]
	for _, args := range [][]string{{"latest", short}, {"latest", short, "--json"}, {"diff", short, ref}, {"diff", ref, short}} {
		_, e := w.keep(2, args...)
		w.has(e, "the hash is too short: 8 characters, and it takes 16 to 64. It matches: "+ref)
	}
	_, e := w.keep(2, "latest", "keep:work/b.txt sha256:"+ref[len(ref)-16:len(ref)-8])
	w.has(e, "nothing kept under that name has a hash that begins so")
}

func TestOnlyTheNamesOfColumns(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	const says = "looks like the names of columns"
	for text, header := range map[string]bool{
		"id,name,day\n": true, "id\tday\n": true, `"id","first name"`: true,
		"id,name\n1,ann\n": false, "1,2,3\n": false, "Hello, world\n": false, "done\n": false, "M\tsrc/main.go\n": false, "ann,31\n": false,
	} {
		f := w.write("out", text)
		out, e := w.keep(0, "add", ".", "--source", "work", "--", "cat", f)
		if strings.Contains(e, says) != header || !strings.HasPrefix(out, "keep:work/") {
			t.Errorf("%q: %s%s", text, out, e)
		}
	}
}

func TestManyFilesSayHowToCiteThem(t *testing.T) { // INV-33
	w := newWorld(t)
	w.papers()
	for _, n := range []string{"1", "2", "3", "4"} {
		w.write("many/"+n, n)
	}
	for _, c := range []struct{ under, line string }{{"a b", "keep latest work 'a b/' --refs"}, {"", "keep latest work --refs"}} {
		args := []string{"put", "work"}
		if c.under != "" {
			args = append(args, "--under", c.under)
		}
		_, e := w.keep(0, append(args, w.p("many"))...)
		w.has(e, "work: the lines to cite them by: "+c.line+"\n")
	}
	out, _ := w.keep(0, "latest", "work", "a b/", "--refs")
	if strings.Count(out, "keep:work/a b/") != 4 {
		t.Error(out)
	}
	if _, e := w.keep(0, "put", "work", w.p("many"), "--refs"); strings.Contains(e, "to cite them by") {
		t.Error(e)
	}
}

func TestTakingOriginalsOutOfGitLeavesTheLists(t *testing.T) { // INV-17
	for _, state := range []string{"a list is gone", "the project ignores .keep/", "ignored, edited and one more"} {
		w := newWorld(t)
		w.checkout("trips")
		p := w.p("trips")
		w.git(p, "add", "-f", ".keep")
		w.git(p, "commit", "-qm", "all of it")
		lists, _ := filepath.Glob(p + "/.keep/arrivals/*/SHA256SUMS")
		if len(lists) != 1 {
			t.Fatal(lists)
		}
		switch state {
		case "a list is gone":
			os.Remove(lists[0])
		default:
			w.write("trips/.gitignore", ".keep/\n")
			if state != "the project ignores .keep/" {
				w.keep(0, "put", w.write("in/b.txt", "b\n"), "--under", "trips:W-2")
				w.rule("trips", "# edited")
			}
		}
		_, e := w.keep(1, "check", "trips")
		shell(t, hinted(t, e, "copy them first. "))
		w.onlyLists("trips")
		if gone := w.gitSays(p, "diff", "--cached", "--name-only", "--diff-filter=D"); strings.Contains(gone, "SHA256SUMS") || !strings.Contains(gone, "files/") {
			t.Error(state, gone)
		}
	}
}

func TestAProjectInAFolderThatBeginsWithAColon(t *testing.T) { // INV-18
	w := newWorld(t)
	w.write("repo/:x/f", "f\n")
	w.git(w.p("repo"), "init", "-q", "-b", "main")
	w.Chdir(w.p("repo/:x"))
	_, e := w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	shell(t, hinted(t, e, "to commit: "))
	_, e = w.keep(0, "put", w.p("repo/:x/f"), "--under", "trips:W-1")
	shell(t, hinted(t, e, "to commit: "))
	if held := w.gitSays(w.p("repo"), "ls-files"); strings.Count(held, "\n") != 4 {
		t.Error(held)
	}
}
