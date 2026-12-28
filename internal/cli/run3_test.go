package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Found by a review of 0.5.2 before it was released.

func TestDataIsNeverTheScript(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	data, code, bin := w.write("data.csv", "data"), w.write("x.sh", "echo x"), w.p("bin")
	os.MkdirAll(bin, 0o700)
	for _, n := range []string{"python3", "perl", "ruby", "node", "uv", "Rscript"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\necho ran\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	run := func(command ...string) bool {
		out, _ := w.keep(0, append([]string{"run", "bank", "--json", "--name", "o", "--"}, command...)...)
		return strings.Contains(out, `"script"`)
	}
	for _, c := range [][]string{
		{"python3", "-mjson.tool", data}, {"python3", "-cprint(1)", data}, {"python3", "-Im", "json.tool", data}, {"perl", "-pes/a/b/", data}, {"perl", "-neprint if /a/", data}, {"perl", "-i.bak", "-pe", "s/a/b/", data},
		{"ruby", "-eputs 1", data}, {"ruby", "-rjson", "-eputs 1", data}, {"node", "--eval=1", data}, {"node", "--print=1", data}, {"bash", "-s", data}, {"sh", "-s", "--", data}, {"Rscript", "-e", "1", data},
		{"ruby", "-C", w.dir, data}, {"ruby", "-C" + w.dir, data}, {"uv", "run", "--directory", w.dir, data + ".py"}, {"uv", "run", "--directory=" + w.dir, "python3", data},
	} {
		if run(c...) {
			t.Errorf("taken for a script: %q", c)
		}
	}
	for _, c := range [][]string{{"bash", "-euo", "pipefail", code}, {"bash", "-eu", code}, {"perl", "-Mstrict", code}, {"python3", "-IW", "ignore", code}, {"perl", "-w", code}} {
		if !run(c...) {
			t.Errorf("missed: %q", c)
		}
	}
	for _, c := range []string{`"$0" run bank --name s -- bash /dev/stdin < "$1"`, `"$0" run bank --name s -- bash /dev/fd/0 < "$1"`} {
		p := program()
		p.Args = []string{"sh", "-c", c, os.Args[0], code}
		p.Path = "/bin/sh"
		if b, err := p.CombinedOutput(); err != nil {
			t.Errorf("%s: %v %s", c, err, b)
		}
		if got, _ := w.keep(0, "latest", "bank", "s"); got != "x\n" {
			t.Errorf("%s: %q", c, got)
		}
	}
}

func TestTheScriptHasNoLoginThatACommandLineMayNot(t *testing.T) { // INV-9
	w := newWorld(t)
	w.strict()
	w.set("none")
	p := "Hunter2" + "x9Kq"
	for _, l := range []string{"cu" + "rl -u joe:" + p + " https://h/", "mysql -p" + p, "PGPASS" + "WORD=" + p + " true", "export API2_TO" + "KEN=" + p + "7Lm2", "http http://joe:" + p + "@h/", "x --pass" + "word " + p, "connect(pass" + `word="` + p + `")`, `h = {"Authorization": "Bearer abcd1234` + `efgh5678ijkl"}`} {
		s := w.write("lg.sh", "true || {\n"+l+"\n}\n")
		out, e := w.keep(1, "run", "bank", "--name", "a", "--", "sh", s)
		w.has(e, "Nothing was run")
		if strings.Contains(out+e, p) {
			t.Fatal("it was printed")
		}
		_, after, ok := strings.Cut(e, "--not-a-login '")
		field, _, _ := strings.Cut(after, "=WHY")
		if !ok {
			t.Fatalf("%s: no way through: %s", l, e)
		}
		if out, e := w.keep(3, "run", "bank", "--name", "a", "--not-a-login", field+"=made up for a test", "--", "sh", w.write("lg.sh", "exit 1\n"+l+"\n")); strings.Contains(out+e, p) {
			t.Fatal("it was printed")
		}
	}
	w.keep(0, "run", "bank", "--name", "ok", "--", "sh", w.write("ok.sh", "PASS"+"WORD=$(security find-generic-password -w -s x)\ncurl -u \"$USER:$PASS\" file:///dev/null\ndocker=1\npg -p 5432\necho x\nexit 0\n"+`token = client.get(name, "x")`+"\n"+`h = {"Author"+"ization": authorization}`+"\nif 'to"+"ken=' in url: pass\ndate -u '+%Y-%m-%dT%H:%M:%SZ'\n"))
}

func TestMustSayInAnyBytes(t *testing.T) {
	w := newWorld(t)
	w.set("none")
	w.keep(0, "run", "bank", "--name", "n", "--must-say", "caf\xe9", "--must-say=\xe9\n", "--", "printf", "%s\n", "caf\xe9")
	if got, _ := w.keep(0, "latest", "bank", "n"); got != "caf\xe9\n" {
		t.Fatalf("%q", got)
	}
}

func TestCitationsTheReviewFound(t *testing.T) { // INV-20
	w := newWorld(t)
	line, sum := w.kept()
	zero, whole := strings.Repeat("0", 16), strings.Repeat("ab", 32)
	check := func(text string, more ...string) (int, string) {
		var out, e strings.Builder
		code := Execute(append([]string{"check", "--refs-in", w.write("r.md", line+"\n\n"+text+"\n")}, more...), &out, &e)
		return code, out.String() + e.String()
	}
	for _, bad := range []string{"keep:WORK/a.txt sha256:" + zero, "keep:SOURCE/a.txt sha256:" + zero, "keep work/a.txt (sha256:" + zero + ")"} {
		if code, all := check(bad); code != 1 || !strings.Contains(all, "r.md:3: ") {
			t.Errorf("%q: %d %s", bad, code, all)
		}
	}
	for _, told := range []string{"keep:work/a.txt sha256:TODO", "keep:work/a.txt sha256:xyzxyz", "keep:work/a.txt sha256:...", "keep:work/（草稿）.md"} {
		if code, all := check(told); code != 0 || !strings.Contains(all, "line 3") {
			t.Errorf("%q: %d %s", told, code, all)
		}
	}
	for _, fine := range []string{
		"Please keep docs/readme.md as is; the tarball has sha256: " + whole, "We keep src/main.go (sha256 " + whole + ")", "keep library/nginx@sha256:" + whole, "keep: library/nginx@sha256:" + whole,
		"保持keep 照片/视频 sha256：" + whole, "keep:SOURCE/NAME sha256:HASH", "keep:notes/a.md sha256:<hash>", "keep:... sha256:...",
	} {
		if code, all := check(fine); code != 0 {
			t.Errorf("%q: %d %s", fine, code, all)
		}
	}
	if _, all := check("keep:work/a.txt sha256", "--json"); !strings.Contains(all, `"without_hash":[3]`) {
		t.Error(all)
	}
	start := time.Now()
	check(strings.Repeat("- sha256:"+sum[:12]+"\n", 20000))
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("20000 lines took %s", d)
	}
}

// The second look at 0.5.2.

func TestScriptLinesAreReadAsAProgram(t *testing.T) { // INV-9
	w := newWorld(t)
	w.strict()
	w.set("none")
	p, word := "Hunter2"+"x9KqLm", "pass"+"word"
	for _, l := range []string{
		"mysql \\\n  -p" + p + " \\\n  db", "curl \\\n  -su joe:" + p + " \\\n  https://h/", "sshpass \\\n -p " + p + " ssh h", `login("joe", ` + word + `="Sw0rd[fish9")`, "x " + word + `="Sw0rd(fish9"`, "x " + word + `="in ` + p + `"`,
		`cmd = ["x", "--` + word + `", "` + p + `"]`, word + ": " + p, word + " = " + p, "export " + strings.ToUpper(word) + "=" + p, `x = '` + word + "=" + p + `'`,
	} {
		_, e := w.keep(1, "run", "bank", "--name", "a", "--", "sh", w.write("lg.sh", l+"\n"))
		_, after, _ := strings.Cut(e, "--not-a-login '")
		field, _, ok := strings.Cut(after, "=WHY")
		if !ok || strings.HasPrefix(field, "-") || strings.Contains(e, p) {
			t.Errorf("%s: %s", l, e)
		}
	}
	for _, l := range []string{
		"self." + word + " = " + word, word + " = args." + word, word + " = self." + word, "const " + word + " = req.body." + word + ";", `read -s -p "Pass` + `word: " PASSWORD`, `curl "https://h/?token=$TOKEN&x=1"`, `print("token=" + token)`,
		`f"https://h/?api_key={api_key}&x=1"`, `sed -e 's/token=[^&]*/token=REDACTED/' f`, `if "token=" in url:`, "date -u '+%Y-%m-%dT%H:%M:%SZ'", `token = client.get(name, "x")`, "headers = {\"Author" + "ization\": authorization}", "connect(user=user, " + word + "=" + word + ")",
	} {
		if code := Execute([]string{"run", "bank", "--name", "a", "--", "sh", "-n", w.write("ok.sh", ": <<'E'\n"+l+"\nE\n")}, &strings.Builder{}, &strings.Builder{}); code != 0 {
			t.Errorf("refused, %d: %s", code, l)
		}
	}
}

func TestMoreOfWhichIsTheScript(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	bin, js, py, env := w.p("bin"), w.write("x.js", "1"), w.write("x.py", "1"), w.write("my.env", "A=1")
	os.MkdirAll(bin, 0o700)
	for _, n := range []string{"node", "uv"} {
		if err := os.WriteFile(filepath.Join(bin, n), []byte("#!/bin/sh\necho ran\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, c := range []struct{ line, want string }{
		{"node --env-file-if-exists " + env + " " + js, "x.js"}, {"node --unknown " + env + " " + js, ""}, {"uv run --script " + py, "x.py"}, {"uv run -s " + py, "x.py"}, {"uv run -w requests " + py, "x.py"}, {"node " + js, "x.js"},
	} {
		out, _ := w.keep(0, append([]string{"run", "bank", "--json", "--name", "n", "--"}, strings.Fields(c.line)...)...)
		if strings.Contains(out, "my.env\",\"origin") || strings.Contains(out, `"script"`) != (c.want != "") || !strings.Contains(out, "n.script/"+c.want) && c.want != "" {
			t.Errorf("%s: %s", c.line, out)
		}
	}
}

func TestSmallThingsOfTheSecondLook(t *testing.T) {
	w := newWorld(t)
	line, sum := w.kept()
	w.keep(3, "run", "work", "--name", "q.txt", "--", "sh", "-c", "echo zz; exit 3")
	if _, e := w.keep(0, "put", "work", "--note", "a=2", w.write("q.txt", "zz\n")); strings.Contains(e, "goes on") { // the failed one gives way to this
		t.Error(e)
	}
	w.write("d/r.md", line)
	w.write("d/.gitignore", "x")
	w.write("d/.notes.md", "keep:work/a.txt sha256:"+strings.Repeat("0", 16))
	w.write("d/.work/ok.md", line)
	_, e := w.keep(0, "check", "--refs-in", w.p("d"))
	w.has(e, "/.notes.md")
	w.has(e, "/.work")
	if strings.Contains(e, "gitignore") {
		t.Error(e)
	}
	out, _ := w.keep(0, "check", "--json", "--refs-in", w.p("d"), w.p("d/.work"))
	if _, last, _ := strings.Cut(out, "hidden_not_read"); strings.Contains(last, ".work") || !strings.Contains(last, ".notes.md") {
		t.Error(out)
	}
	for _, text := range []string{strings.Repeat("- sha256:"+sum+"\n", 100000), "keep:work/a.txt\n" + strings.Repeat("sha256 x.y\n", 20000)} {
		start := time.Now()
		Execute([]string{"check", "--refs-in", w.write("long.md", line+"\n"+text)}, &strings.Builder{}, &strings.Builder{})
		if d := time.Since(start); d > 4*time.Second {
			t.Errorf("%.20q took %s", text, d)
		}
	}
}
