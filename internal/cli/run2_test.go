package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunMustSay(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	run := func(want int, script string, more ...string) (string, string) {
		w.Helper()
		return w.keep(want, append(append([]string{"run", "bank", "--name", "a.txt", "--refs"}, more...), "--", "sh", "-c", script)...)
	}
	out, _ := run(0, "echo 'rows: 12 | done'", "--must-say", "rows: ", "--must-say", "done")
	w.has(out, "keep:bank/a.txt sha256:")
	out, e := run(3, "echo 'rows: 12 | Done, a, b'; echo done >&2", "--must-say", "rows: ", "--must-say", "done", "--must-say", "a,b")
	if strings.Contains(out, "keep:bank/a.txt sha256:") {
		t.Fatalf("a line to cite it by: %s", out)
	}
	w.has(e, `does not have "done" and "a,b"`)
	w.has(e, "Read it: keep latest 'keep:bank/a.txt sha256:")
	r := w.record("bank", "000002")
	if !r.Partial || strings.Join(r.Run.MustSay, "|") != "rows: |done|a,b" || strings.Join(r.Run.NotSaid, "|") != "done|a,b" {
		t.Fatalf("%+v", r.Run)
	}
	if got, _ := w.keep(0, "latest", "bank", "a.txt"); got != "rows: 12 | done\n" {
		t.Fatalf("the good version was replaced: %q", got)
	}
	run(0, "head -c 65530 /dev/zero | tr '\\0' .; echo needle", "--must-say", ".needle") // over the edge of a block
	run(0, "printf 'a\\nb'", "--must-say", "a\nb")
	run(3, ":", "--must-say", "x")
	run(2, "touch "+w.p("ran"), "--must-say", "")
	_, e = run(1, "touch "+w.p("ran"), "--must-say", "pass"+"word=hunter2hunter2")
	w.has(e, "nothing was run")
	if _, err := os.Stat(w.p("ran")); err == nil {
		t.Fatal("it ran")
	}
}

func TestRunOkCodes(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	run := func(want int, script string, more ...string) (string, string) {
		w.Helper()
		return w.keep(want, append(append([]string{"run", "bank", "--name", "a.txt", "--refs"}, more...), "--", "sh", "-c", script)...)
	}
	run(3, "echo differs; exit 1")
	out, e := run(0, "echo differs; exit 1", "--ok", "1")
	w.has(out, "keep:bank/a.txt sha256:")
	w.has(e, "exit 1, which --ok takes for an answer")
	r := w.record("bank", "000002")
	if r.Partial || len(r.Run.OK) != 2 || r.Run.OK[0] != 0 || r.Run.OK[1] != 1 || r.Run.Exit != 1 {
		t.Fatalf("%+v", r.Run)
	}
	_, e = run(0, "exit 1", "--ok", "0,1")
	w.has(e, "it printed nothing at all")
	run(0, "echo x", "--ok", "1")                        // 0 is always one
	run(3, "echo x; exit 2", "--ok", "0,1")              // another code
	run(3, "echo no such file >&2; exit 1", "--ok", "1") // only standard error
	run(3, "kill -9 $$", "--ok", "0,1,137")
	run(3, "sleep 9", "--ok", "0,1,137", "--timeout", "100ms")
	run(3, "echo x; exit 1", "--ok", "1", "--must-say", "y")
	for _, bad := range []string{"-1", "256", "x"} {
		run(2, "true", "--ok="+bad)
	}
	out, _ = w.keep(0, "check")
	w.has(out, "bank: ")
}

func TestRunKeepsTheScript(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	old, _ := os.Getwd()
	if err := os.Chdir(w.dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(old)
	script := w.write("find.sh", "echo one; echo gone > find.sh\n")
	w.write("fees.db", "the data")
	_, e := w.keep(0, "run", "bank", "--under", "q", "--name", "a.txt", "--", "bash", "-o", "pipefail", "-e", "find.sh", "fees.db")
	w.has(e, "q/a.txt.script/find.sh, as it was before the run")
	r := w.record("bank", "000001")
	s := r.Run.Script
	if s == nil || s.Path != "q/a.txt.script/find.sh" || !strings.HasSuffix(s.Origin, "/find.sh") || !filepath.IsAbs(s.Origin) || len(r.Set) != 1 || r.Handed != 1 || r.Kept != 1 {
		t.Fatalf("%+v %+v", s, r)
	}
	const was = "echo one; echo gone > find.sh\n"
	if got, _ := w.keep(0, "latest", "bank", "q/a.txt.script/find.sh"); got != was {
		t.Fatalf("%q", got)
	}
	line, _ := w.keep(0, "latest", "bank", "q/a.txt.script/find.sh", "--refs")
	line = strings.TrimSpace(line)
	if got, _ := w.keep(0, "latest", line); got != was {
		t.Fatalf("%q", got)
	}
	out, _ := w.keep(0, "latest", line, "--json")
	w.has(out, `"script_of"`)
	w.has(first(w.keep(0, "check", "--refs-in", w.write("r.md", line))), "ok; references: 1,")
	if out, _ := w.keep(0, "latest", "bank"); out != "q/a.txt\n" {
		t.Fatalf("the list: %q", out)
	}
	out, _ = w.keep(0, "latest", "bank", "q/", "--to", w.p("to"))
	w.has(out, "1 files in")
	// the same script once more: no second copy; put gives it a name of its own
	w.write("find.sh", was)
	w.keep(0, "run", "bank", "--under", "q", "--name", "b.txt", "--", "bash", "find.sh")
	if got := w.record("bank", "000002").Run.Script.At; !strings.HasPrefix(got, "000001/") {
		t.Fatalf("stored twice: %s", got)
	}
	w.write("find.sh", was)
	out, _ = w.keep(0, "put", "bank", "--refs", script)
	w.has(out, "keep:bank/find.sh sha256:")
	// a failed run has it too, and a damaged one is seen
	w.keep(3, "run", "bank", "--name", "c.txt", "--", "sh", w.write("bad.sh", "echo half; exit 1"))
	w.keep(0, "latest", "bank", "c.txt.script/bad.sh")
	w.keep(0, "check", "--full")
	p := w.p("root/bank/arrivals/000004/files/c.txt.script/bad.sh")
	os.Chmod(p, 0o600)
	os.WriteFile(p, []byte("other"), 0o600)
	w.keep(1, "check", "--full")
}

func TestRunWhichIsTheScript(t *testing.T) {
	w := newWorld(t)
	w.set("none")
	py, data := w.write("x.py", "print(1)"), w.write("data.txt", "data")
	exe := w.write("tool", "#!/bin/sh\necho tool\n")
	os.Chmod(exe, 0o700)
	bin := w.p("bin/")
	os.MkdirAll(bin, 0o700)
	for _, n := range []string{"python3.12", "uv", "node", "perl", "ruby", "Rscript", "other"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\necho ran\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for i, c := range []struct {
		line string
		want string
	}{
		{exe, "tool"}, {"python3.12 -I " + py + " " + data, "x.py"}, {"python3.12 -W ignore -X dev " + py, "x.py"}, {"uv run --with yaml python3.12 " + py, "x.py"}, {"uv run " + py, "x.py"},
		{"env A=1 python3.12 " + py, "x.py"}, {"node -r mod " + w.write("x.js", "1"), "x.js"}, {"Rscript --vanilla " + py, "x.py"},
		{"python3.12 -c " + py, ""}, {"python3.12 -Im mod " + data, ""}, {"node -e 1 " + data, ""}, {"perl -ne print " + data, ""}, {"ruby -e 1 " + data, ""}, {"bash -lc true " + data, ""},
		{"python3.12 - " + data, ""}, {"other " + data, ""}, {"cat " + data, ""}, {"uv pip list " + data, ""}, {"python3.12 none.py " + data, ""}, {"/bin/echo x", ""},
	} {
		out, e := w.keep(0, append([]string{"run", "bank", "--json", "--name", "n" + string(rune('a'+i)), "--"}, strings.Fields(c.line)...)...)
		if got := strings.Contains(out, `"script"`); got != (c.want != "") || !strings.Contains(out, ".script/"+c.want) && got {
			t.Errorf("%s: %s %s", c.line, out, e)
		}
	}
}

func TestRunScriptAtTheDoor(t *testing.T) { // INV-9
	w := newWorld(t)
	w.strict()
	w.set("none")
	ran := w.p("ran")
	s := w.write("x.sh", "touch "+ran+"\necho '{\"to"+"ken\": \"'abcd1234efgh5678'\"}' > /dev/null\npass"+"word=Qx7vT2mK9pLw\n")
	_, e := w.keep(1, "run", "bank", "--name", "a", "--", "sh", s)
	w.has(e, "x.sh")
	w.has(e, "Nothing was run")
	w.has(e, "--not-a-login 'pass"+"word=WHY'")
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("it ran")
	}
	_, e = w.keep(2, "run", "bank", "--name", "a", "--not-a-login", "pass"+"word=it is Qx7vT2mK9pLw", "--", "sh", s)
	w.has(e, "repeats")
	w.keep(0, "run", "bank", "--name", "a", "--not-a-login", "pass"+"word=of a test account that is gone", "--", "sh", s)
	if r := w.record("bank", "000001"); len(r.NotALogin) != 1 || r.Run.Script == nil {
		t.Fatalf("%+v", r)
	}
	// only for the script, never for what it prints
	_, e = w.keep(1, "run", "bank", "--name", "b", "--not-a-login", "pass"+"word=made up", "--", "sh", "-c", "tr a a < "+s)
	w.has(e, "standard output")
	_, e = w.keep(0, "run", "bank", "--name", "c", "--not-a-login", "to"+"ken=a page", "--", "echo", "x")
	w.has(e, "was not needed")
	// too large: only where it is, and its hash
	big := w.write("big.sh", "echo big\nexit 0\n"+strings.Repeat("# filler\n", 130000))
	_, e = w.keep(0, "run", "bank", "--name", "d", "--", "sh", big)
	w.has(e, "too large to keep")
	if x := w.record("bank", "000003").Run.Script; x == nil || x.Path != "" || x.At != "" || len(x.SHA256) != 64 || x.Bytes < 1<<20 {
		t.Fatalf("%+v", x)
	}
	w.keep(0, "check")
}

// An agent sees standard output and standard error as one; a picture has no place there.
func TestLatestKeepsBinaryOffTheScreen(t *testing.T) {
	w := newWorld(t)
	w.kept()
	w.keep(0, "put", "work", w.write("a.png", "\x89PNG\r\n\x1a\n\x00\x00"), w.write("b.pdf", "%PDF-1.4\nplain"), w.write("latin.txt", "caf\xe9 \x1b[1mbold\x1b[0m\r\n"))
	one := func(to *os.File, name string) (int, string) {
		c := program("latest", "work", name)
		c.Stdout, c.Stderr = to, to
		_ = c.Run()
		b, _ := os.ReadFile(to.Name())
		return c.ProcessState.ExitCode(), string(b)
	}
	for i, name := range []string{"a.png", "b.pdf"} {
		f, _ := os.Create(w.p("both" + string(rune('0'+i))))
		code, said := one(f, name)
		if code != 2 || strings.Contains(said, "PNG\r") || !strings.Contains(said, "> FILE") || !strings.Contains(said, " bytes") {
			t.Errorf("%s: %d %q", name, code, said)
		}
	}
	f, _ := os.Create(w.p("text"))
	if code, said := one(f, "latin.txt"); code != 0 || !strings.Contains(said, "caf\xe9 \x1b") {
		t.Errorf("text: %d %q", code, said)
	}
	null, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if code, _ := one(null, "a.png"); code != 0 {
		t.Errorf("/dev/null: %d", code)
	}
	if b, err := program("latest", "work", "a.png").Output(); err != nil || !strings.HasPrefix(string(b), "\x89PNG") { // two pipes
		t.Errorf("%v %q", err, b)
	}
	c := exec.Command("sh", "-c", `"$0" latest work a.png > "$1" && "$0" latest work a.png | cat > "$1.2" && cmp "$1" "$1.2"`, os.Args[0], w.p("out.png"))
	c.Env = append(os.Environ(), "KEEP_AS_PROGRAM=1")
	if b, err := c.CombinedOutput(); err != nil {
		t.Errorf("%v %s", err, b)
	}
}

func TestToSaysWhereThePointedAre(t *testing.T) {
	w := newWorld(t)
	w.kept()
	here, gone := w.write("here.img", "here"), w.write("gone.img", "gone")
	w.keep(0, "put", "work", "--under", "p", "--pointer", "made again", "--until", "2099-01-31", here, gone)
	w.keep(0, "put", "work", "--under", "p", w.write("kept.txt", "kept"))
	os.Remove(gone)
	_, e := w.keep(1, "latest", "work", "p/", "--to", w.p("to"))
	w.has(e, "/here.img, until 2099-01-31")
	w.has(e, "p/gone.img was at ")
	w.has(e, "/gone.img: only a pointer")
}

func TestGuessedCommand(t *testing.T) {
	w := newWorld(t)
	for _, verb := range []string{"search", "find", "grep"} {
		_, e := w.keep(2, verb, "word")
		w.has(e, "keep latest SOURCE --to EMPTY-FOLDER, then: rg WORD EMPTY-FOLDER")
	}
	if _, e := w.keep(2, "frobnicate"); strings.Contains(e, "rg WORD") {
		t.Fatal(e)
	}
}

func TestHiddenFoldersAreNamed(t *testing.T) { // INV-20
	w := newWorld(t)
	line, _ := w.kept()
	w.write("d/ok.md", line)
	w.write("d/a/b/.deep/x.md", "nothing")
	w.write("d/.work/bad.md", "keep:work/a.txt sha256:"+strings.Repeat("0", 16))
	w.write("d/.git/x", "nothing")
	out, e := w.keep(0, "check", "--refs-in", w.p("d"))
	w.has(out, "ok; references: 1,")
	last := strings.Split(strings.TrimSpace(e), "\n")
	w.has(last[len(last)-1], "hidden folders and files were NOT looked into: 2: ")
	if at, deep := strings.Index(e, "/.work"), strings.Index(e, "/.deep"); at < 0 || deep < at || strings.Contains(e, ".git") {
		t.Fatal(e)
	}
	out, _ = w.keep(0, "check", "--json", "--refs-in", w.p("d"))
	w.has(out, `"hidden_not_read":["`)
	w.keep(1, "check", "--refs-in", w.p("d"), w.p("d/.work"))
	_, e = w.keep(1, "check", "--refs-in", w.p("d/a")) // nothing cited, and that may be why
	w.has(e, "/.deep")
	if _, e = w.keep(1, "check", "--refs-in", w.p("d/.work")); strings.Contains(e, "hidden") {
		t.Fatal(e)
	}
}

func TestANoteThatWillNotShow(t *testing.T) { // INV-21
	w := newWorld(t)
	w.papers()
	a, b := w.write("a.txt", "one"), w.write("b.txt", "two")
	w.keep(0, "put", "work", "--note", "model=whisper", a, b)
	if _, e := w.keep(0, "put", "work", "--note", "model=whisper", a); strings.Contains(e, "note") {
		t.Fatal(e)
	}
	if _, e := w.keep(0, "put", "work", a); strings.Contains(e, "note") {
		t.Fatal(e)
	}
	_, e := w.keep(0, "put", "work", "--note", "model=qwen", a)
	w.has(e, "latest goes on showing the notes of arrival 1")
	w.has(e, "a.txt")
	_, e = w.keep(0, "put", "work", "--note", "model=qwen", w.write("new.txt", "three"))
	if strings.Contains(e, "goes on") {
		t.Fatal(e)
	}
	w.edit("work", "void:\n  - {arrival: 1, why: wrong model}\n")
	_, e = w.keep(0, "put", "work", "--note", "model=qwen", a, b)
	w.has(e, "notes of arrival 2") // the same mistake once more
	w.edit("work", "  - {arrival: 2, why: wrong model}\n  - {arrival: 3, why: no model}\n")
	w.keep(0, "put", "work", "--note", "model=qwen", a, b)
	out, _ := w.keep(0, "latest", "work", "a.txt", "--json")
	w.has(out, `"model":"qwen"`)
}
