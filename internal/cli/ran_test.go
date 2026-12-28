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
	w.strict()
	w.papers()
	body := "usage\ntok" + "en=" + madeUp + "\n"
	f := w.write("said.txt", body)
	run := func(want int, script string, more ...string) (string, string, string) {
		t.Helper()
		out, e := w.keep(want, append(append([]string{"run", "work", "--name", "r.txt", "--json"}, more...), "--", "sh", "-c", script, "sh", f, w.p("count"))...)
		var j struct {
			Error, Output string
			Ran           bool
		}
		if err := json.Unmarshal([]byte(strings.SplitN(out, "\n", 2)[0]), &j); err != nil || !j.Ran || j.Output == "" {
			t.Fatal(err, out, e)
		}
		if strings.Contains(out+e, madeUp) {
			t.Fatal("the value was printed")
		}
		return j.Output, j.Error, e
	}
	dir, text, _ := run(1, `echo ran >> "$2"; cat "$1"; echo oops >&2; exit 7`, "--under", "a b", "--refs")
	for _, want := range []string{"the command did run", "exit 7", "Nothing was stored", "may have a login", `"token" in its standard output`, "do not run the command again", "keep put work --under='failed/a b' --taken=2026-12-2", " --partial --note='failed-command=exit 7' --not-a-login='token=WHY' " + dir, "rm -r " + dir} {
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
		c := exec.Command("sh", "-c", `keep() { "$KEEP" "$@"; }; `+strings.Replace(command, "=WHY'", "=made up for a test'", 1))
		c.Env = append(program().Env, "KEEP="+program().Path)
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v %s", command, err, b)
		}
	}
	w.keep(2, "put", "work", "--not-a-login", "token=WHY", w.p("said.txt")) // pasted without a reason
	paste(line(text, "keep put work"))
	out, _ := w.keep(0, "latest", "work", "failed/a b/r.txt")
	if out != body {
		t.Fatal(out)
	}
	paste(line(text, "rm -r "))
	if left, _ := os.ReadDir(w.p("tmp")); len(left) != 0 {
		t.Fatal("something is left: ", left)
	}
	dir, text, _ = run(1, `echo '{"cookies":[{"n":1}]}'`)
	if strings.Contains(text, "--not-a-login") { // that field is never let through
		t.Fatal(text)
	}
	paste(line(text, "rm -r "))

	// refused before it ran, or stored: nothing stays
	w.keep(1, "run", "work", "--name", "r.txt", "--", "sh", "-c", "exit 0", "--password="+madeUp)
	w.keep(0, "run", "work", "--name", "fine.txt", "--", "echo", "fine")
	w.keep(3, "run", "work", "--name", "bad.txt", "--", "sh", "-c", "echo x; exit 3")
	if left, _ := os.ReadDir(w.p("tmp")); len(left) != 0 {
		t.Fatal("something is left: ", left)
	}
	// where it would be copied along, it does not stay, and that is said
	if err := os.MkdirAll(w.p("repo/.git"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, in := range []string{"root/work", "root", "repo"} {
		t.Setenv("TMPDIR", w.p(in))
		_, e := w.keep(1, "run", "work", "--name", "r.txt", "--", "cat", f)
		w.has(e, "did run")
		w.has(e, "it is gone")
		if left, _ := filepath.Glob(w.p(in + "/keep-*")); len(left) != 0 {
			t.Fatal("left in ", left)
		}
	}
	t.Setenv("TMPDIR", w.p("tmp"))
	t.Chdir(w.dir)
	_, e := w.keep(1, "run", "work", "--name", "r.txt", "--", "cat", f)
	w.has(e, "it is gone")

	imp := w.write("imp.py", "import os\ntok"+"en='"+madeUp+"'\nprint('library%d,x' % 1)\n") // the reason is about the script, not the output
	w.keep(0, "run", "work", "--name", "i.txt", "--not-a-login", "token=of library1 in a manual", "--", "python3", imp)

	if err := os.Chmod(w.p("root/work"), 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(w.p("root/work"), 0o700)
	_, e = w.keep(1, "run", "work", "--name", "ro.txt", "--", "touch", w.p("it-ran"))
	w.has(e, "Nothing was run")
	if _, err := os.Stat(w.p("it-ran")); err == nil {
		t.Fatal("it ran")
	}
}

// What stands beside a longer name of a login and is none.
func TestBesideALongerNameThatIsNoLogin(t *testing.T) { // INV-17
	_, put := doorOf(t)
	for _, l := range []string{
		"ansible-playbook --private-key ~/.ssh/id_ed25519 site.yml", "x --private-key /Users/ann/key1", "x --private-key $HOME/.ssh/id_ed25519", "ansible_ssh_private_key: ~/.ssh/id_ed25519", `ssl_private_key: C:\certs\k1.pem`,
		"x --token arn:aws:secretsmanager:us-east-1:123456789012:secret:app", "db_password: vault:secret/data/app1#password", "db_password: file:/run/secrets/db1", "db_password: env:DB1_PASSWORD", "x --token $env:GH_TOKEN2", "x --token %GH_TOKEN2%", "openai_api_key: OPENAI_API_KEY_2",
		"x --api-key sk-ant-api03-...", "openai_api_key: sk-ant-api03-xxxx", "openai_api_key: sk-************a1B2",
		"sessionPrivateKey: Uint8Array;", "ServerPrivateKey: [32]byte{},", "wallet_private_key: Option<[u8;32]>,", "refresh_access_token: Vec<u8>,", "privateKey: Uint8Array;", "PrivateKey: [32]byte{},",
		"accessKey: opts?.v2.accessKey,", "user_password: `x${a1}abcdef`,", "x --password string32", "curl -u elastic:changeme1 http://localhost:9200",
	} {
		put(0, "txt", "a manual\n"+l+"\n")
	}
	for _, first := range []string{"import os, token", "Password, address and phone were changed.", "from x import a, token"} {
		put(0, "txt", first+"\nmore, of it\n")
	}
	for _, first := range []string{"from,to,password", "import date,token", "Amount (USD);password", "from address,password"} {
		put(1, "csv", first+"\n1,2,3\n")
	}
	put(1, "json", `["{\"tok`+`en\":\"`+madeUp+`\"}"]`)
	put(1, "json", `{"a":["{\"tok`+`en\":\"`+madeUp+`\"}"]}`)
	for _, name := range []string{"token_", "PASSWORD_", "token-"} { // the name that is printed is taken
		body := "x\n" + name + " = " + madeUp + "\n"
		if e := put(1, "h", body); !strings.Contains(e, "--not-a-login '"+name+"=WHY'") {
			t.Error(e)
		}
		put(0, "h", body, "--not-a-login", name+"=a member of a class")
	}
}
