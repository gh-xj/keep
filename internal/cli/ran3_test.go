package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Handing over what a failed command printed does not put it in the place of the good answer from before.
func TestAFailedAnswerIsNotTheNewestVersion(t *testing.T) { // INV-30
	w := newWorld(t)
	w.strict()
	w.papers()
	f := w.write("said.txt", "tok"+"en="+madeUp+"\nERROR 500 half a page\n")
	w.keep(0, "run", "work", "--name", "sub/rep.txt", "--", "echo", "total 42")
	out, _ := w.keep(1, "run", "work", "--json", "--name", "sub/rep.txt", "--", "sh", "-c", `cat "$1"; exit 3`, "sh", f)
	j := sayRan(t, out)
	pasted(t, j.Put)
	out, _ = w.keep(0, "latest", "work", "sub/rep.txt")
	if out != "total 42\n" {
		t.Error("the failed output is what one gets now: ", len(out))
	}
	out, _ = w.keep(0, "latest", "work", "failed/sub/rep.txt")
	w.has(out, "ERROR 500")

	out, _ = w.keep(1, "run", "work", "--json", "--name", "c.txt", "--", "sh", "-c", `echo '{"cookies":[{"n":1}]}'; exit 7`) // that field is never let through
	j = sayRan(t, out)
	w.has(j.Put, "--partial")
	w.has(j.Put, "--under=./failed")
	w.has(j.Error, "never let through")
	if strings.Contains(j.Put, "--not-a-login") {
		t.Error(j.Put)
	}
}

// What was read in the middle of a month does not show all of it, whenever it is handed over.
func TestHandedOverLaterItIsAsOldAsItWas(t *testing.T) { // INV-30
	w := newWorld(t)
	w.strict()
	w.set("31d")
	f := w.write("said.txt", "tok"+"en="+madeUp+"\n")
	out, _ := w.keep(1, "run", "bank", "--json", "--name", "dec.txt", "--covers", "2026-12", "--", "cat", f)
	j := sayRan(t, out)
	w.has(j.Put, "--taken=2026-12-2")
	t.Setenv("KEEP_NOW", "2027-02-02T10:00:00Z")
	pasted(t, j.Put)
	w.keep(0, "put", "bank", "--covers", "2027-01", w.write("jan.txt", "january"))
	out, _ = w.keep(1, "check", "bank")
	w.has(out, "no data from 2026-12-2")
}

func TestTheCommandToHandOverCanBePasted(t *testing.T) { // INV-30
	w := newWorld(t)
	w.strict()
	w.papers()
	f := w.write("said.txt", `{"-token":"`+madeUp+`"}`)
	out, _ := w.keep(1, "run", "work", "--json", "--name", "r.txt", "--under=-x", "--by=-me", "--", "cat", f)
	pasted(t, sayRan(t, out).Put)
	w.keep(0, "latest", "work", "--", "-x/r.txt")

	if err := os.MkdirAll(w.p("here"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(w.p("here"))
	t.Setenv("TMPDIR", "../tmp")
	out, _ = w.keep(1, "run", "work", "--json", "--name", "r.txt", "--", "cat", f)
	j := sayRan(t, out)
	t.Chdir("/")
	if !filepath.IsAbs(j.Output) {
		t.Fatal(j.Output, " is another place from elsewhere")
	}
	pasted(t, j.Put)
	pasted(t, j.Delete)
	if _, err := os.Stat(j.Output); err == nil {
		t.Error("it was not deleted")
	}
	_, e := w.keep(2, "run", "work", "--name", ".DS_Store", "--", "touch", w.p("it-ran")) // put would pass it over
	w.has(e, "Nothing was run")
}

// Folders have more than one path, and most Macs take WORK for work.
func TestTheFolderByAnotherPath(t *testing.T) { // INV-30
	w := newWorld(t)
	w.strict()
	w.papers()
	f := w.write("said.txt", "tok"+"en="+madeUp+"\n")
	if err := os.MkdirAll(w.p("here/below"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(w.p("here"))
	real, err := filepath.EvalSymlinks(w.dir)
	if err != nil {
		t.Fatal(err)
	}
	tried := 0
	for _, in := range []string{w.p("HERE/below"), "/System/Volumes/Data" + real + "/here/below", w.p("ROOT/work"), w.p("root/WORK")} {
		if _, err := os.Stat(in); err != nil {
			continue
		}
		tried++
		t.Setenv("TMPDIR", in)
		_, e := w.keep(1, "run", "work", "--name", "r.txt", "--", "cat", f)
		w.has(e, "it is gone")
		if left, _ := filepath.Glob(in + "/keep-*"); len(left) != 0 {
			t.Error("left in ", left)
		}
	}
	if tried == 0 {
		t.Skip("here every folder has one path")
	}
}

// Whoever quits keep with Ctrl-\ is told where the output lies too, and that there is none.
func TestQuitting(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	lock, err := os.OpenFile(w.p("root/work/.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	for i, script := range []string{`echo precious; touch "$1"`, `touch "$1"`} {
		ran := w.p("ran" + string(rune('0'+i)))
		c := exec.Command(program().Path, "run", "work", "--name", "l.txt", "--", "sh", "-c", script, "sh", ran)
		c.Env = program().Env
		var said strings.Builder
		c.Stderr = &said
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		for range 200 {
			if _, err := os.Stat(ran); err == nil {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond)
		_ = c.Process.Signal(syscall.SIGQUIT)
		_ = c.Wait()
		if i == 0 {
			w.has(said.String(), "is set aside in")
			continue
		}
		w.has(said.String(), "It printed nothing")
		if strings.Contains(said.String(), "keep put") || strings.Contains(said.String(), "set aside") {
			t.Error(said.String())
		}
	}
	if left, _ := filepath.Glob(w.p("tmp/keep-*")); len(left) != 1 {
		t.Error("what printed nothing left a folder: ", left)
	}
}

// A name can have in it what a format uses for its escapes; a form writes a blank as +.
func TestCitingANameThatLooksEscaped(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	found := func(args ...string) string {
		var o, e bytes.Buffer
		Execute(args, &o, &e)
		return o.String()
	}
	for _, name := range []string{"page=10.html", "list&page=20.html", "a%20b.html", "x%2520y=3D.html", "t=C3=A9.html", "ch 1.txt", "plain.txt", `b\101c.txt`} {
		w.keep(0, "put", "work", w.write("in/"+name, "body of "+name))
		cite := "keep:work/" + name
		html := strings.ReplaceAll(cite, "&", "&amp;")
		link := strings.NewReplacer("%", "%25", ":", "%3A", "/", "%2F", " ", "%20", "&", "%26", "=", "%3D", `\`, "%5C").Replace(cite)
		js := func(s string) string { return `{"m":"see ` + strings.ReplaceAll(s, `\`, `\\`) + `\nNext"}` }
		for _, text := range []string{cite, js(cite), "<p>" + html + "</p>", js("<p>" + html + "</p>"), "https://x/?q=" + link, js("https://x/?q=" + link), "https://x/?q=" + strings.ReplaceAll(link, "%20", "+") + "+is+wrong"} {
			out := found("check", "--citing", cite, "--refs-in", w.write("r.md", "one\n"+text+"\n"))
			if !strings.Contains(out, ":2: [without a hash]") {
				t.Errorf("%s in %s: %q", name, text, out)
			}
		}
	}
	out := found("check", "--citing", "keep:work/plain.txt", "--refs-in", w.write("r.md", "foo\x1b[31mkeep:work/plain.txt\x1b[0m\n"))
	w.has(out, "[without a hash]")
}

// A hidden file that has a name for everybody is read under that one.
func TestCitingThroughALink(t *testing.T) { // INV-20
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("a.txt", "one"))
	w.write("d/.notes.md", "keep:work/a.txt\n")
	if err := os.Symlink(".notes.md", w.p("d/notes.md")); err != nil {
		t.Fatal(err)
	}
	out, _ := w.keep(0, "check", "--citing", "keep:work/a.txt", "--refs-in", w.p("d"))
	w.has(out, "d/notes.md:1:")
}

func TestALoginThatBeginsLikeAPath(t *testing.T) { // INV-17
	_, put := doorOf(t)
	for _, v := range []string{"/x9Kq2LmZ81pQ" + "==", "/aB3dE5fG7h" + "J9kL1m", "a://Zk3" + "9xQp"} {
		put(1, "txt", "x\ndb_password: "+v+"\n")
	}
	for _, v := range []string{"/run/secrets/db1", "/etc/ssl/k1.pem", "/Users/ann/key1", "https://x.example/reset/1", "/opt/app2/key1,"} {
		put(0, "txt", "x\ndb_password: "+v+"\n")
	}
	put(1, "csv", "user, token, valid?\n1, 2, 3\n")
	put(0, "txt", "Did you change the password, token, and key?\nmore\n")
}
