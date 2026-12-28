package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// moved makes a project with n arrivals that were moved in, as the script does it that moves them, and nothing stored since.
func (w *world) moved(n int) (keep string) {
	w.Helper()
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	keep = w.p("one/trips/.keep")
	for i := range n {
		w.keep(0, "put", w.write("one/in/"+string(rune('a'+i))+".txt", strings.Repeat("x", i+1)), "--under", "trips:W-1")
	}
	own := w.arrivalOf("one", 1)[:4]
	last, err := os.ReadFile(keep + "/.last-" + own)
	if err != nil {
		w.Fatal(err)
	}
	before := ""
	for i := 1; i <= n; i++ {
		from := w.arrivalOf("one", i)
		to := "1000" + from[4:]
		if err := os.Rename(keep+"/arrivals/"+from, keep+"/arrivals/"+to); err != nil {
			w.Fatal(err)
		}
		p := keep + "/arrivals/" + to + "/record.json"
		b, err := os.ReadFile(p)
		if err != nil {
			w.Fatal(err)
		}
		text := strings.ReplaceAll(string(b), `"`+own+"0", `"10000`)
		text = strings.ReplaceAll(text, `"arrival": `+own, `"arrival": 1000`)
		if old := strings.Index(text, `"previous": "`); old >= 0 {
			text = text[:old+13] + before + text[old+13+64:]
		}
		os.Remove(p)
		if err := os.WriteFile(p, []byte(text), 0o400); err != nil {
			w.Fatal(err)
		}
		sum := sha256.Sum256([]byte(text))
		before = hex.EncodeToString(sum[:])
	}
	os.Remove(keep + "/.last-" + own)
	os.Remove(w.p("one/cfg/computer"))
	w.write("one/trips/.keep/.last-1000", "1000"+string(last)[4:10]+" "+before+"\n")
	w.age("one", 48*time.Hour)
	return keep
}

func hinted(t *testing.T, e, from string) string {
	t.Helper()
	_, line, ok := strings.Cut(e, from)
	line, _, _ = strings.Cut(line, "\n")
	if !ok {
		t.Fatal("no line to mend it by: ", e)
	}
	return line
}

func shell(t *testing.T, line string) {
	t.Helper()
	if out, err := exec.Command("sh", "-c", line).CombinedOutput(); err != nil {
		t.Fatal(line, err, string(out))
	}
}

func TestTheNewestThatWasMovedInIsVouchedFor(t *testing.T) { // INV-34
	const text = "if the newest arrival that was moved in were lost, that would not show"
	for _, c := range []struct{ name, last, is string }{{"gone", "", "is gone"}, {"garbage", "garbage\n", "is damaged"}, {"empty", "\n", "is damaged"}, {"behind", "1000000001 " + strings.Repeat("0", 64) + "\n", "is behind"}, {"no hash", "1000000002\n", "is damaged"}} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			k := w.moved(3)
			w.keep(0, "check")
			os.Rename(k+"/arrivals/1000000003", w.p("aside"))
			out, _ := w.keep(1, "check")
			w.has(out, "arrival 1000000003 is missing")
			os.Remove(k + "/.last-1000")
			if c.last != "" {
				w.write("one/trips/.keep/.last-1000", c.last)
			}
			out, e := w.keep(1, "check")
			w.says(out, text, c.is)
			out, _ = w.keep(0, "ls", "--json")
			w.has(out, `"last-behind"`)
			// put back, the line that was said mends it
			os.Rename(w.p("aside"), k+"/arrivals/1000000003")
			_, e = w.keep(1, "check")
			shell(t, hinted(t, e, "write it again: "))
			w.keep(0, "check")
		})
	}
}

func TestAnEditedRecordThatWasMovedIn(t *testing.T) { // INV-34
	w := newWorld(t)
	w.moved(2)
	p := "one/trips/.keep/arrivals/1000000002/record.json"
	b, _ := os.ReadFile(w.p(p))
	os.Remove(w.p(p))
	w.write(p, strings.Replace(string(b), `"handed": 1`, `"handed": 2`, 1))
	os.Chtimes(w.p("one/trips/.keep/.last-1000"), time.Now(), time.Now()) // it came just now
	out, _ := w.keep(1, "check")
	w.has(out, "arrival 1000000002: its record was changed")
	if strings.Contains(out, "another computer") {
		t.Error(out)
	}
}

// While the folder is still being synced .last-1000 may come last: a note, and a problem a day later. What a later record names is not lost unseen.
func TestLastOfWhatWasMovedInMayStillCome(t *testing.T) { // INV-34, INV-27
	w := newWorld(t)
	k := w.moved(2)
	last, _ := os.ReadFile(k + "/.last-1000")
	os.Remove(k + "/.last-1000")
	at := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	os.Chtimes(k+"/arrivals/1000000002", at, at)
	out, e := w.keep(0, "check")
	w.has(e, "not here yet")
	w.has(out, "trips: ok")
	w.clock("2026-12-28T20:00:00Z")
	out, _ = w.keep(0, "ls", "--json") // not what the check of yesterday found
	w.has(out, `"last-behind"`)
	w.keep(1, "check")
	w.keep(0, "put", w.write("one/in/n.txt", "new\n"), "--under", "trips:W-1")
	_, e = w.keep(0, "check")
	w.has(e, "if the record of the newest arrival that was moved in were changed")
	os.WriteFile(k+"/.last-1000", last, 0o600)
	if _, e = w.keep(0, "check"); strings.Contains(e, "last-1000") {
		t.Error(e)
	}
	// only in the cloud it is neither gone nor to be written over
	end := w.inCloud(k + "/.last-1000")
	os.RemoveAll(k + "/arrivals/" + w.arrivalOf("one", 1))
	l, _ := filepath.Glob(k + "/.last-[2-9]*")
	l2, _ := filepath.Glob(k + "/.last-1[1-9]*")
	l3, _ := filepath.Glob(k + "/.last-10[1-9]*")
	for _, f := range append(append(l, l2...), l3...) {
		os.Remove(f)
	}
	_, e = w.keep(0, "check")
	w.has(e, ".last-1000 is only in the cloud")
	if strings.Contains(e, "echo") {
		t.Error(e)
	}
	end()
}

func TestNothingWasEverMovedIn(t *testing.T) { // INV-34
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
	w.age("one", 48*time.Hour)
	if out, e := w.keep(0, "check"); strings.Contains(out+e, "last-") {
		t.Error(out, e)
	}
	w.write("one/trips/.keep/.last-1000", "garbage\n") // then all of it may be lost
	out, e := w.keep(1, "check")
	w.has(out, ".last-1000 is damaged")
	w.has(e, "delete")
}

func TestARecordChangedWhileItsListIsInTheCloud(t *testing.T) { // INV-37
	for _, n := range []int{1, 2} {
		w := newWorld(t)
		w.computer("one")
		w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
		w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
		w.keep(0, "put", w.write("one/in/b.txt", "b\n"), "--under", "trips:W-1")
		at := "one/trips/.keep/arrivals/" + w.arrivalOf("one", n)
		w.inCloud(w.p(at + "/SHA256SUMS"))
		w.keep(0, "check")
		b, _ := os.ReadFile(w.p(at + "/record.json"))
		os.Remove(w.p(at + "/record.json"))
		w.write(at+"/record.json", string(b)+" \n")
		out, _ := w.keep(1, "check")
		w.has(out, "its record was changed")
		w.has(first(w.keep(1, "check", "--json")), "its record was changed")
	}
}

func TestWhatWasNotComparedIsSaid(t *testing.T) { // INV-37, INV-26
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), w.write("one/in/a2.txt", "a2\n"), "--under", "trips:W-1")
	w.keep(0, "put", w.write("one/in/b.txt", "b\n"), "--under", "trips:W-1")
	at := w.p("one/trips/.keep/arrivals/" + w.arrivalOf("one", 1))
	end := w.inCloud(at + "/record.json")
	const none = "files of these that nothing here could be compared with: "
	if out, _ := w.keep(0, "check"); strings.Contains(out, none) {
		t.Error(out) // the list has their hashes
	}
	end()
	w.inCloud(at+"/record.json", at+"/SHA256SUMS")
	out, _ := w.keep(0, "check")
	w.says(out, "1 arrivals are only in the cloud", none+"2")
	for _, v := range []string{"check", "ls"} {
		out, _ = w.keep(0, v, "--json")
		w.says(out, `"problems":[]`, "note: 1 arrivals are only in the cloud", none+"2")
	}
}

func TestNotHereYetIsSaidBesideAProblem(t *testing.T) { // INV-34, INV-26
	w := newWorld(t)
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	w.keep(0, "put", w.write("one/in/a.txt", "a\n"), "--under", "trips:W-1")
	w.keep(0, "put", w.write("one/in/b.txt", "b\n"), "--under", "trips:W-1")
	second := w.arrivalOf("one", 2)
	w.sync("one", "two", func(p string) bool { return !strings.Contains(p, second+"/files") })
	w.computer("two")
	w.keep(0, "declare", "--here")
	const text = "not here whole yet: 1 arrivals of another computer"
	out, e := w.keep(0, "check")
	w.has(out, text)
	if strings.Contains(e, text) {
		t.Error("said twice", e)
	}
	w.has(first(w.keep(0, "check", "--json")), text)
	w.write("two/trips/.keep/stray", "x")
	_, e = w.keep(1, "check")
	w.has(e, text)
	w.has(first(w.keep(1, "check", "--json")), text)
}

func TestALargeFileWhoseRecordIsInTheCloud(t *testing.T) { // INV-37
	for _, name := range []string{"record.json", "SHA256SUMS"} {
		w := newWorld(t)
		w.write("disk/keep/x", "")
		w.write("at/x", "")
		at := w.p("disk/keep")
		w.filmAt(at)
		w.keep(0, "put", w.write("one/in/small.txt", "s\n"), "--under", "trips:W-1")
		w.inCloud(w.p("one/trips/.keep/arrivals/" + w.arrivalOf("one", 1) + "/" + name))
		w.keep(0, "check")
		back := w.detach("disk", "disk/keep")
		out, _ := w.keep(0, "check")
		w.has(out, "the disk is not attached")
		back()
		w.keep(0, "check")
		if err := os.RemoveAll(at + "/arrivals"); err != nil { // the disk is there, and the film is not
			t.Fatal(err)
		}
		out, _ = w.keep(1, "check")
		w.has(out, "files missing: 1")
	}
}

func TestListsThatAreNotInGit(t *testing.T) { // INV-18
	w := newWorld(t)
	w.write("one/trips/x", "x")
	w.git(w.p("one/trips"), "init", "-q")
	w.computer("one")
	w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
	for _, n := range []string{"a", "b"} {
		w.keep(0, "put", w.write("one/in/"+n+".txt", n+"\n"), "--under", "trips:W-1")
	}
	const text = "lists of hashes that are not in git after more than a day. "
	quiet := func() {
		t.Helper()
		if _, e := w.keep(0, "check"); strings.Contains(e, text) {
			t.Error(e)
		}
	}
	quiet() // somebody is at work on it
	w.age("one", 25*time.Hour)
	_, e := w.keep(0, "check")
	w.has(e, text)
	w.has(first(w.keep(0, "check", "--json")), text)
	w.Chdir(w.dir)
	shell(t, hinted(t, e, "To add them: "))
	quiet()
	w.git(w.p("one/trips"), "commit", "-qm", "x")
	if left := w.status(w.p("one/trips")); left != "" {
		t.Error(left)
	}
	quiet()
	// a list that is gone, as after git clean, is written again by the line that is said
	w.keep(0, "put", w.write("one/in/it's.txt", "c\n"), "--under", "trips:W 1")
	w.git(w.p("one/trips"), "clean", "-fdq")
	_, e = w.keep(1, "check")
	w.has(e, "SHA256SUMS of arrival "+w.arrivalOf("one", 3)+" is gone")
	shell(t, hinted(t, e, "proves it by the record: "))
	w.keep(0, "check")
	// where git cannot be asked, nothing
	w.age("one", 25*time.Hour)
	os.Rename(w.p("one/trips/.git"), w.p("git"))
	w.write("one/trips/.git", "gitdir: /nowhere/on/this/computer\n")
	quiet()
}

func TestASparseMainCheckout(t *testing.T) { // INV-33
	for _, v := range []string{"3", "4"} {
		w := newWorld(t)
		w.write("x/f", "")
		for _, d := range []string{"b", "c", "d", "e"} {
			w.write("trips/"+d+"/f", d)
		}
		w.git(w.p("trips"), "init", "-q", "-b", "main")
		w.Chdir(w.p("trips"))
		w.keep(0, "declare", "trips", "--here", "--what", "x", "--who", "me")
		w.git(w.p("trips"), "add", ".")
		w.git(w.p("trips"), "commit", "-qm", "x")
		w.git(w.p("trips"), "worktree", "add", "-qb", "W-2", w.p("wt"))
		w.git(w.p("trips"), "sparse-checkout", "set", "--no-cone", "/.keep/")
		w.git(w.p("trips"), "update-index", "--index-version", v)
		there(t, false, w.p("trips/b"))
		w.write("cfg/sources.yaml", "")
		w.Chdir(w.p("wt"))
		w.keep(0, "put", w.write("in/a.txt", "a\n"), "--under", "trips:W-2")
		there(t, true, w.p("trips/.keep/arrivals"))
		there(t, false, w.p("wt/.keep/arrivals"))
	}
}

func TestAProjectThatWasCalledFailedBefore(t *testing.T) { // INV-35
	w := newWorld(t)
	w.write("lab/x", "")
	w.Chdir(w.p("lab"))
	w.keep(0, "declare", "lab", "--here", "--what", "x", "--who", "me")
	b, _ := os.ReadFile(w.p("lab/.keep/config.yaml"))
	w.write("lab/.keep/config.yaml", strings.Replace(string(b), "name: lab", "name: failed", 1))
	w.write("cfg/sources.yaml", "")
	os.RemoveAll(w.p("root"))
	w.keep(0, "declare", "--here")
	out, _ := w.keep(0, "check")
	w.has(out, "failed: ok")
}
