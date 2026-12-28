package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

type ranJSON struct {
	Error, Output, Put, Delete string
	Ran                        bool
}

func sayRan(t *testing.T, out string) (j ranJSON) {
	t.Helper()
	if err := json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[0]), &j); err != nil || !j.Ran || j.Output == "" {
		t.Fatal(err, out)
	}
	return j
}

func pasted(t *testing.T, command string) {
	t.Helper()
	c := exec.Command("sh", "-c", `keep() { "$KEEP" "$@"; }; `+strings.Replace(command, "=WHY'", "=made up for a test'", 1))
	c.Env = append(program().Env, "KEEP="+program().Path)
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v %s", command, err, b)
	}
}

// The command that is printed must not make an answer of what a failed command said.
func TestAFailedCommandStaysOneWhenItsOutputIsHandedOver(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("1d")
	folder := w.p("root/bank")
	out, _ := w.keep(1, "run", "bank", "--json", "--name", "sub/dir/st.txt", "--under", "x", "--covers", "2026-11", "--by", "ann", "--note", "from=https://ann:"+madeUp+"@example.org/p", "--",
		"sh", "-c", `echo half a page; chmod 500 "$1"; exit 7`, "sh", folder)
	if err := os.Chmod(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	j := sayRan(t, out)
	if strings.Contains(out, madeUp) {
		t.Fatal("the login in the address was printed")
	}
	pasted(t, j.Put)
	out, _ = w.keep(1, "check", "bank")
	w.has(out, "nobody has looked")
	out, _ = w.keep(0, "ls", "bank", "--arrivals")
	w.has(out, "partial")
	w.has(out, "ann")
	out, _ = w.keep(0, "latest", "bank", "failed/x/sub/dir/st.txt")
	w.has(out, "half a page")
	pasted(t, j.Delete)
	w.keep(2, "run", "bank", "--name", strings.Repeat("n", 250), "--covers", "none", "--", "touch", w.p("it-ran"))
	if _, err := os.Stat(w.p("it-ran")); err == nil {
		t.Fatal("it ran, and its output had no place")
	}
}

// A full disk: what could be written stays, and the command comes to its end.
func TestOutputThatDoesNotFit(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	c := exec.Command("sh", "-c", `ulimit -f 100; exec "$0" "$@"`, program().Path, "run", "work", "--json", "--name", "p.txt", "--timeout", "20s", "--",
		"sh", "-c", `yes | head -c 3000000; echo finished > "$1"`, "sh", w.p("end"))
	c.Env = program().Env
	b, err := c.Output()
	if err == nil {
		t.Fatal("it was called stored")
	}
	j := sayRan(t, string(b))
	w.has(j.Error, "not all of its output could be written down")
	w.has(j.Put, "cut short")
	w.has(j.Put, "--partial")
	if _, err := os.Stat(w.p("end")); err != nil {
		t.Fatal("the command was held up")
	}
	if p, _ := filepath.Glob(j.Output + "/*/p.txt"); len(p) != 1 {
		t.Fatal("what was written down is gone")
	}
}

// Whoever stops keep while it waits for another one is told where the output lies.
func TestStoppedWhileItWaits(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	f, err := os.OpenFile(w.p("root/work/.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	c := exec.Command(program().Path, "run", "work", "--json", "--name", "l.txt", "--", "sh", "-c", `echo precious; touch "$1"`, "sh", w.p("ran"))
	c.Env = program().Env
	var said strings.Builder
	c.Stdout = &said
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if _, err := os.Stat(w.p("ran")); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(300 * time.Millisecond)
	_ = c.Process.Signal(syscall.SIGTERM)
	if c.Wait() == nil {
		t.Fatal("it was called stored")
	}
	j := sayRan(t, said.String())
	w.has(j.Error, "told to stop")
	f.Close()
	pasted(t, j.Put)
	out, _ := w.keep(0, "latest", "work", "l.txt")
	w.has(out, "precious")
}

// A damaged source, a hidden file and a very long line are no reason to say "nowhere".
func TestCitingWhereSomethingIsWrong(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.mail()
	var row string
	for _, n := range []string{"ann", "bob", "carl"} {
		r := strings.TrimSpace(firstRef(w.keep(0, "put", "mail", "--refs", w.write(n+".jsonl", `{"id":7,"n":"`+n+`"`+stamp))))
		if n == "bob" {
			row = r
		}
	}
	one := strings.TrimSpace(firstRef(w.keep(0, "put", "work", "--refs", w.write("a.txt", "one"))))
	two := strings.TrimSpace(firstRef(w.keep(0, "put", "work", "--refs", w.write("a.txt", "two"))))
	_, sum, _ := strings.Cut(two, " ")
	out, _ := w.keep(0, "check", "--citing", two, "--refs-in", w.write("v.md", "keep:work/a.txt (as of 3 May, "+sum+")"))
	if strings.Contains(out, "[") {
		t.Error(out)
	}
	w.keep(0, "put", "work", "--under", "dir", w.write("x.txt", "x"))
	out, _ = w.keep(0, "check", "--citing", "keep:work/dir/", "--refs-in", w.write("v.md", "keep:work/dir/x.txt and "+two))
	w.has(out, "[without a hash]")
	w.write("d/plain.md", "nothing")
	w.write("d/.notes.md", "Keep：work/a.txt")
	w.write("d/.sums", strings.TrimPrefix(sum, "sha256:"))
	w.write("d/.other", "nothing")
	if err := syscall.Mkfifo(w.p("d/pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, e := w.keep(1, "check", "--citing", two, "--refs-in", w.p("d"))
	for _, want := range []string{"NOT everything", "/.notes.md", "/.sums", "/pipe"} {
		w.has(e, want)
	}
	if strings.Contains(e, ".other") {
		t.Error(e)
	}
	_, e = w.keep(1, "check", "--refs-in", w.p("d"))
	if strings.Contains(e, "pipe") || strings.Contains(e, ".sums") {
		t.Error(e)
	}
	long := w.write("long.md", strings.Repeat("see keep:work/a.txt ; ", 20000))
	began := time.Now()
	w.keep(0, "check", "--citing", one, "--refs-in", long)
	if took := time.Since(began); took > 20*time.Second {
		t.Error("a long line took ", took)
	}
	for _, p := range []string{"root/mail/arrivals/000003", "root/work/arrivals/000002"} {
		_ = exec.Command("chmod", "-R", "u+w", w.p(p)).Run()
		if err := os.Remove(w.p(p + "/record.json")); err != nil {
			t.Fatal(err)
		}
	}
	out, e = w.keep(4, "check", "--citing", "keep:mail/ann", "--refs-in", w.write("r.md", "see keep:mail/ann and "+row))
	w.has(out, "r.md:1: ")
	w.has(e, "damaged or missing")
	_, e = w.keep(4, "check", "--citing", "keep:work/a.txt", "--refs-in", w.write("r.md", "keep:work/other.txt "+sum))
	w.has(e, "a version may be left out")
}

// What a password can look like by chance does not make it a place, a type or a piece of a program.
func TestALoginThatLooksLikeSomethingElse(t *testing.T) { // INV-17
	_, put := doorOf(t)
	for _, first := range []string{"email,pass" + "word,How did you hear about us?", "No.,user,pass" + "word,Remarks etc.", "id;tok" + "en;OK?"} {
		put(1, "csv", first+"\n1,2,3,4\n")
	}
	for _, v := range []string{"`" + madeUp, "a1?." + madeUp + "+", "./" + madeUp + "!", "~/" + madeUp + "?", madeUp + "...!x", "a1****" + madeUp + "!", madeUp + "xxxx", "env:" + madeUp + "!", "$env:" + madeUp + "!", `C:\` + madeUp + "!", "Vec<" + madeUp + "!"} {
		put(1, "txt", "x\ndb_pass"+"word: "+v+"\n")
	}
	put(1, "txt", "x\nservice_api"+"_key: "+"ABCDE-12"+"-34-FGHIJ-56\n")
}
