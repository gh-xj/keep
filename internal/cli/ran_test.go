package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A command that ran may not be one to run again, so what it printed is never thrown away.
func TestWhatARunPrintedIsNotLost(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	body := "usage\nand more\n"
	f := w.write("said.txt", body)
	run := func(script string, more ...string) (string, string, string) {
		t.Helper()
		out, e := w.unstored("work", append(append([]string{"--name", "r.txt", "--json"}, more...), "--", "sh", "-c", script, "sh", f, w.p("count"))...)
		var j struct {
			Error, Output string
			Ran           bool
		}
		if err := json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[0]), &j); err != nil || !j.Ran || j.Output == "" {
			t.Fatal(err, out, e)
		}
		return j.Output, j.Error, e
	}
	dir, text, _ := run(`echo ran >> "$2"; cat "$1"; echo oops >&2; exit 7`, "--under", "a b")
	for _, want := range []string{"the command did run", "exit 7", "Nothing was stored", "do not run the command again", "keep put work --under='failed/a b' --taken=2026-12-2", " --partial --note='failed-command=exit 7' " + dir, "rm -r " + dir} {
		w.has(text, want)
	}
	if out, _ := w.keep(0, "ls", "work", "--arrivals"); strings.Contains(out, "2026-12-26") {
		t.Fatal("something was stored: " + out)
	}
	if info, _ := os.Stat(dir); info.Mode().Perm() != 0o700 {
		t.Fatal("others can look into the folder")
	}
	held := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if info, e := d.Info(); err != nil || e != nil {
			t.Fatal(err, e)
		} else if !d.IsDir() {
			if info.Mode().Perm() != 0o600 {
				t.Fatal(p, info.Mode())
			}
			b, _ := os.ReadFile(p)
			held[d.Name()] = string(b)
		}
		return nil
	})
	if len(held) != 3 || held["run.json"] == "" || held["r.txt"] != body || held["r.txt.stderr"] != "oops\n" {
		t.Fatal(len(held), "files, not the two that it printed and the one about the run")
	}
	line := func(text, begins string) string { // the command as it is printed, for a shell
		t.Helper()
		_, rest, ok := strings.Cut(text, begins)
		if !ok {
			t.Fatal("no " + begins + " in " + text)
		}
		return begins + strings.SplitN(rest, "\n", 2)[0]
	}
	paste := func(command string) {
		t.Helper()
		c := exec.Command("sh", "-c", `keep() { "$KEEP" "$@"; }; `+command)
		c.Env = append(program().Env, "KEEP="+program().Path)
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", command, err, b)
		}
	}
	paste(line(text, "keep put work"))
	out, _ := w.keep(0, "latest", "work", "failed/a b/r.txt")
	if out != body {
		t.Fatal(out)
	}
	paste(line(text, "rm -r "))
	if left, _ := os.ReadDir(w.p("tmp")); len(left) != 0 {
		t.Fatal("something is left: ", left)
	}
	// refused before it ran, or stored: nothing stays
	w.keep(1, "add", "--source", "work", ".", "--name", "r.txt", "--", "sh", "-c", "exit 0", "--password="+madeUp)
	w.keep(0, "add", "--source", "work", ".", "--name", "fine.txt", "--", "echo", "fine")
	w.keep(3, "add", "--source", "work", ".", "--name", "bad.txt", "--", "sh", "-c", "echo x; exit 3")
	if left, _ := os.ReadDir(w.p("tmp")); len(left) != 0 {
		t.Fatal("something is left: ", left)
	}
	// where it would be copied along, it does not stay, and that is said
	if err := os.MkdirAll(w.p("repo/.git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"root/work", "root", "repo"} {
		t.Setenv("TMPDIR", w.p(in))
		_, e := w.unstored("work", "--name", "r.txt", "--", "cat", f)
		w.has(e, "did run")
		w.has(e, "it is gone")
		if left, _ := filepath.Glob(w.p(in + "/keep-*")); len(left) != 0 {
			t.Fatal("left in ", left)
		}
	}
	t.Setenv("TMPDIR", w.p("tmp"))
	t.Chdir(w.dir)
	_, e := w.unstored("work", "--name", "r.txt", "--", "cat", f)
	w.has(e, "it is gone")

	if err := os.Chmod(w.p("root/work"), 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(w.p("root/work"), 0o700)
	_, e = w.keep(1, "add", "--source", "work", ".", "--name", "ro.txt", "--", "touch", w.p("it-ran"))
	w.has(e, "Nothing was run")
	if _, err := os.Stat(w.p("it-ran")); err == nil {
		t.Fatal("it ran")
	}
}
