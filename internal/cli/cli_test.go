package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

// world is a throwaway home with its own list of sources and its own clock.
type world struct {
	*testing.T
	dir    string
	logins string // what every source is declared with; newWorld says sure, since most tests of the door want one
}

func newWorld(t *testing.T) *world {
	w := &world{T: t, dir: t.TempDir(), logins: "sure"}
	t.Setenv("KEEP_SOURCES", w.p("cfg/sources.yaml"))
	t.Setenv("KEEP_ROOT", w.p("root"))
	store.Localtime = filepath.Join(w.dir, "localtime") // the tests speak of the days of one zone, wherever they run
	if err := os.Symlink("/usr/share/zoneinfo/America/Los_Angeles", store.Localtime); err != nil {
		t.Fatal(err)
	}
	w.clock("2026-12-26T20:00:00Z")
	if err := os.Mkdir(w.p("tmp"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", w.p("tmp")) // what a refused run leaves goes with the test
	for _, v := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(v, "")
		os.Unsetenv(v)
	}
	return w
}

func (w *world) p(s string) string { return filepath.Join(w.dir, s) }
func (w *world) clock(s string)    { w.Setenv("KEEP_NOW", s) }

func (w *world) write(name, body string) string {
	w.Helper()
	p := w.p(name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		w.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		w.Fatal(err)
	}
	return p
}

// strict declares every source from here on with logins: strict, so that what is only named like a login is refused too.
func (w *world) strict() { w.logins = "strict" }

func (w *world) keep(want int, args ...string) (stdout, stderr string) {
	w.Helper()
	if w.logins != "" && args[0] == "declare" {
		defer func() {
			f := w.p("root/" + args[1] + "/source.yaml")
			if b, err := os.ReadFile(f); err == nil && !strings.Contains(string(b), "logins:") {
				w.rewrite("root/"+args[1]+"/source.yaml", "zone: ", "logins: "+w.logins+"\nzone: ")
			}
		}()
	}
	var o, e bytes.Buffer
	if got := Execute(args, &o, &e); got != want {
		w.Fatalf("keep %s: exit %d, want %d\n%s%s", strings.Join(args, " "), got, want, o.String(), e.String())
	}
	return o.String(), e.String()
}

func (w *world) has(text, want string) {
	w.Helper()
	if !strings.Contains(text, want) {
		w.Fatalf("no %q in:\n%s", want, text)
	}
}

func (w *world) edit(source, add string) {
	w.Helper()
	f, err := os.OpenFile(w.p("root/"+source+"/source.yaml"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		w.Fatal(err)
	}
	defer f.Close()
	fmt.Fprint(f, add)
}

func (w *world) chat() {
	w.Helper()
	w.keep(0, "declare", "chat", "--what", "messages", "--who", "people", "--kind", "rows", "--every", "1d", "--quiet", "30h", "--id", "id,ts", "--time", "ts")
}

func (w *world) set(every string) {
	w.Helper()
	w.keep(0, "declare", "bank", "--what", "statements", "--who", "finance", "--kind", "files", "--every", every)
}

// tree gives hash, mode, size and time of every file under a folder.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		i, _ := d.Info()
		h := sha256.Sum256(b)
		m[p] = fmt.Sprint(hex.EncodeToString(h[:]), i.Mode(), i.Size(), i.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func ts(s string) int64 {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

func msg(id int, at, text string) string {
	return fmt.Sprintf(`{"id":%d,"ts":%d,"text":%q}`+"\n", id, ts(at), text)
}

func TestSameBytes(t *testing.T) { // INV-1
	w := newWorld(t)
	w.chat()
	odd := []string{`{"ts":1798300000,"id":1,"b":1.0,"a":1e2,"n":12345678901234567890}`, `{ "id" : 2, "ts":1798300001,  "t":"中 \u4e2d \/ "}`, "{\"id\":3,\"ts\":1798300002,\"t\":\"\xff\xfe\"}"}
	w.keep(0, "put", "chat", w.write("in/a.jsonl", strings.Join(odd, "\n")))
	got, err := os.ReadFile(w.p("root/chat/arrivals/000001/files/a.jsonl"))
	if err != nil || string(got) != strings.Join(odd, "\n")+"\n" {
		t.Fatalf("stored %q (%v)", got, err)
	}
	out, _ := w.keep(0, "latest", "chat", "a")
	if out != string(got) {
		t.Fatalf("latest gave %q", out)
	}
	w.set("31d")
	body := "\x00\x01\xff odd \r\n"
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/x.pdf", body))
	if b, _ := os.ReadFile(w.p("root/bank/arrivals/000001/files/x.pdf")); string(b) != body {
		t.Fatalf("stored %q", b)
	}
}

func TestCreatedOnceAndAgainIsFree(t *testing.T) { // INV-2, INV-7
	w := newWorld(t)
	w.chat()
	w.set("31d")
	a := w.write("in/a.jsonl", msg(1, "2026-12-26T01:00:00Z", "x")+msg(2, "2026-12-26T02:00:00Z", "y"))
	b := w.write("in/x.pdf", "one")
	w.keep(0, "put", "chat", a)
	w.keep(0, "put", "bank", "--covers", "none", b)
	before := tree(t, w.p("root"))
	w.write("in/a.jsonl", msg(2, "2026-12-26T02:00:00Z", "y")+msg(1, "2026-12-26T01:00:00Z", "x")) // other order
	t.Setenv("TZ", "Asia/Shanghai")
	out, _ := w.keep(0, "put", "chat", a)
	w.has(out, "0 new rows, 2 already kept")
	out, _ = w.keep(0, "put", "bank", "--covers", "none", b)
	w.has(out, "0 new files, 1 already kept")
	w.keep(1, "put", "chat", w.write("in/b.txt", "no"))
	w.keep(0, "latest", "chat", "a")
	w.keep(0, "check")
	after := tree(t, w.p("root"))
	for p, h := range before {
		if after[p] != h && filepath.Base(p) != ".last" { // it names the newest arrival, so it moves
			t.Errorf("changed: %s", p)
		}
	}
	kept, _ := filepath.Glob(w.p("root/*/arrivals/*/files/*"))
	if len(kept) != 2 {
		t.Errorf("a second copy was stored: %v", kept)
	}
}

func TestPathSurvives(t *testing.T) { // INV-3
	w := newWorld(t)
	w.set("31d")
	w.write("in/s/a/x", "1")
	w.write("in/s/b/x", "2")
	w.keep(0, "put", "bank", "--covers", "none", w.p("in/s"))
	w.keep(0, "latest", "bank", "--to", w.p("out"))
	for p, want := range map[string]string{"out/s/a/x": "1", "out/s/b/x": "2"} {
		if b, _ := os.ReadFile(w.p(p)); string(b) != want {
			t.Errorf("%s: %q", p, b)
		}
	}
}

func TestAccidentsShow(t *testing.T) { // INV-5
	for name, c := range map[string]struct {
		do   func(w *world) error
		want string
	}{
		"missing file":  {func(w *world) error { return os.Remove(w.p("root/chat/arrivals/000001/files/a.jsonl")) }, "arrival 1: files missing: 1"},
		"extra file":    {func(w *world) error { return os.WriteFile(w.p("root/chat/arrivals/000001/files/z"), nil, 0o600) }, "arrival 1: files not put there by keep: 1"},
		"extra beside":  {func(w *world) error { return os.WriteFile(w.p("root/chat/dump.jsonl"), nil, 0o600) }, "something in its folder was not put there by keep"},
		"whole arrival": {func(w *world) error { return os.RemoveAll(w.p("root/chat/arrivals/000001")) }, "arrival 1 is missing"},
		"changed file": {func(w *world) error {
			p := w.p("root/chat/arrivals/000001/files/a.jsonl")
			_ = os.Chmod(p, 0o600)
			return os.WriteFile(p, []byte("{}\n"), 0o600)
		}, "arrival 1: files changed: 1"},
		"changed record": {func(w *world) error {
			p := w.p("root/chat/arrivals/000001/record.json")
			b, _ := os.ReadFile(p)
			_ = os.Chmod(p, 0o600)
			return os.WriteFile(p, bytes.Replace(b, []byte(`"handed": 1`), []byte(`"handed": 9`), 1), 0o600)
		}, "arrival 1: its record was changed"},
		"folder gone": {func(w *world) error { return os.RemoveAll(w.p("root/chat")) }, "its folder or source.yaml is gone"},
		"off the list": {func(w *world) error {
			return os.WriteFile(w.p("cfg/sources.yaml"), []byte("bank: "+w.p("root/bank")+"\n"), 0o600)
		}, "chat: it is not in the list of sources"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.chat()
			w.set("31d")
			w.keep(0, "put", "bank", "--covers", "none", w.write("in/x.pdf", "1"))
			w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-26T01:00:00Z", "x")))
			w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(2, "2026-12-26T02:00:00Z", "y")))
			w.keep(0, "check")
			if err := c.do(w); err != nil {
				t.Fatal(err)
			}
			code := 1
			if name == "folder gone" {
				code = 4 // there is nothing left to look at
			}
			out, _ := w.keep(code, "check")
			w.has(out, c.want)
			w.has(out, "bank: ok") // INV-14: the other source is still looked at
		})
	}
}

func TestReadableWithoutKeep(t *testing.T) { // INV-6
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a b\\c.jsonl", msg(1, "2026-12-26T01:00:00Z", "x")))
	w.keep(0, "put", "chat", w.write("in/a b\\c.jsonl", msg(2, "2026-12-26T02:00:00Z", "y")))
	sh := func(s string) (string, error) {
		c := exec.Command("/bin/sh", "-c", s)
		c.Dir = w.p("root/chat/arrivals")
		b, err := c.CombinedOutput()
		return string(b), err
	}
	prove := `for a in *; do (cd "$a" && shasum -a 256 -c SHA256SUMS) || exit 1; done; cat */files/*.jsonl | grep -c ts`
	if out, err := sh(prove); err != nil || !strings.HasSuffix(out, "2\n") {
		t.Fatalf("%v\n%s", err, out)
	}
	if out, err := sh(`for f in 000001/files/*; do chmod u+w "$f" && echo z >> "$f"; done; ` + prove); err == nil {
		t.Fatalf("a changed file passed:\n%s", out)
	}
}

func TestVersionsAndTheOneWayOut(t *testing.T) { // INV-8, INV-9, INV-10
	w := newWorld(t)
	w.chat()
	put := func(want int, text string, extra ...string) string {
		out, _ := w.keep(want, append([]string{"put", "chat", w.write("in/a.jsonl", text)}, extra...)...)
		return out
	}
	const at = "2026-12-26T01:00:00Z"
	put(0, msg(1, at, "first")+msg(2, "2026-12-26T00:30:00Z", "other"))
	w.has(put(0, msg(1, at, "second")), "1 new rows (1 are new versions)")
	latest := func(want string) {
		t.Helper()
		out, _ := w.keep(0, "latest", "chat", "a")
		if out != msg(2, "2026-12-26T00:30:00Z", "other")+msg(1, at, want) {
			t.Fatalf("want %q, got:\n%s", want, out)
		}
	}
	latest("second")
	put(0, msg(1, at, "first")) // edited back
	latest("first")
	w.clock("2026-12-26T21:00:00Z")
	put(0, msg(1, at, "from an old export"), "--taken", "2026-12-26T02:00:00Z")
	latest("first")
	put(0, msg(1, at, "wrong"))
	latest("wrong")
	yaml, _ := os.ReadFile(w.p("root/chat/source.yaml"))
	w.edit("chat", "void:\n  - {arrival: 5, why: test}\n")
	latest("first")
	w.keep(0, "check")
	if err := os.WriteFile(w.p("root/chat/source.yaml"), yaml, 0o600); err != nil {
		t.Fatal(err)
	}
	latest("wrong")
	w.has(put(0, `{"text":"wrong", "ts":`+fmt.Sprint(ts(at))+`,"id":1}`), "0 new rows") // only the order of keys differs
}

func TestSetStaysWhole(t *testing.T) { // INV-9
	w := newWorld(t)
	w.set("31d")
	for i := range 7 {
		w.write(fmt.Sprintf("in/s/f%d", i), fmt.Sprint("body ", i))
	}
	w.keep(0, "put", "bank", "--covers", "none", w.p("in/s"))
	w.write("in/s/f3", "changed body")
	out, _ := w.keep(0, "put", "bank", "--covers", "none", w.p("in/s"))
	w.has(out, "1 new files (1 are new versions), 6 already kept")
	w.keep(0, "latest", "bank", "--to", w.p("out"))
	got, _ := filepath.Glob(w.p("out/s/*"))
	if b, _ := os.ReadFile(w.p("out/s/f3")); len(got) != 7 || string(b) != "changed body" {
		t.Fatalf("%d files, f3 = %q", len(got), b)
	}
}

func TestEveryFileOnce(t *testing.T) { // INV-9: a statement a month, each handed over alone
	w := newWorld(t)
	w.set("400d")
	for _, m := range []string{"2026-08", "2026-09", "2026-11", "2026-10"} {
		w.keep(0, "put", "bank", w.write("in/"+m+".pdf", "statement "+m), "--covers", m)
	}
	out, _ := w.keep(0, "latest", "bank")
	if out != "2026-08.pdf\n2026-09.pdf\n2026-10.pdf\n2026-11.pdf\n" {
		t.Fatalf("listed:\n%s", out)
	}
	if out, _ = w.keep(0, "latest", "bank", "2026-09.pdf"); out != "statement 2026-09" {
		t.Fatalf("got %q", out)
	}
	out, _ = w.keep(0, "check")
	w.has(out, "bank: ok; every day is covered, 2026-08-01 to 2026-11-30")
}

func TestShrunkFileIsKeptAndMarked(t *testing.T) { // belief 6
	w := newWorld(t)
	w.set("31d")
	big := strings.Repeat("row\n", 864)
	w.write("in/s/daily.csv", big)
	w.write("in/s/other.csv", "one")
	w.keep(0, "put", "bank", "--covers", "none", w.p("in/s"))
	w.write("in/s/daily.csv", "row\n")
	w.write("in/s/other.csv", "two")
	_, e := w.keep(3, "put", "bank", "--covers", "none", w.p("in/s"))
	w.has(e, "less than half")
	w.keep(3, "put", "bank", "--covers", "none", w.p("in/s")) // the same bad file again must not slip through as nothing new
	out, e := w.keep(0, "latest", "bank", "s/daily.csv")
	if out != big {
		t.Fatalf("latest gave %d bytes", len(out))
	}
	w.has(e, "is doubtful (marked")
	if out, _ = w.keep(0, "latest", "bank", "s/other.csv"); out != "two" {
		t.Fatalf("a good file next to a doubtful one: %q", out)
	}
	out, _ = w.keep(1, "check")
	if strings.Count(out, "is marked") != 1 {
		t.Fatalf("one problem, more than one line:\n%s", out)
	}
	w.edit("bank", "explained:\n  - {arrival: 2, why: the bank really did reset it}\n")
	w.keep(0, "check")
	if out, _ = w.keep(0, "latest", "bank", "s/daily.csv"); out != "row\n" {
		t.Fatalf("accepted, but latest gave %d bytes", len(out))
	}
}

func TestThreeSilences(t *testing.T) { // INV-11, INV-12
	w := newWorld(t)
	w.chat()
	a := w.write("in/a.jsonl", msg(1, "2026-12-26T19:00:00Z", "x"))
	w.keep(0, "put", "chat", a)
	w.keep(0, "check")
	w.clock("2026-12-28T10:00:00Z")
	out, _ := w.keep(1, "check")
	w.has(out, "chat: nobody looked since 2026-12-26T")
	for _, d := range []string{"27", "28"} { // the collector runs, its source is frozen
		w.clock("2026-12-" + d + "T20:00:00Z")
		w.keep(0, "put", "chat", a)
	}
	out, _ = w.keep(1, "check")
	w.has(out, "chat: silent from 2026-12-26T")
	if strings.Contains(out, "nobody looked") {
		t.Fatalf("wrong kind of silence:\n%s", out)
	}
	w.keep(0, "put", "chat", w.write("in/b.jsonl", msg(9, "2026-12-28T19:00:00Z", "back")), "--failed", "c1", "--failed", "c2")
	out, _ = w.keep(1, "check")
	w.has(out, "parts not read: 2")
	w.has(out, "chat: silent from 2026-12-26T")
	w.keep(0, "put", "chat", "--nothing", "--partial") // a look at one chat does not clear it
	out, _ = w.keep(1, "check")
	w.has(out, "parts not read: 2")
	w.keep(0, "put", "chat", "--nothing")
	out, _ = w.keep(1, "check")
	if strings.Contains(out, "parts") {
		t.Fatalf("still failing:\n%s", out)
	}
	w.keep(0, "put", "chat", w.write("in/c.jsonl", msg(5, "2020-01-01T00:00:00Z", "old")))
	out, _ = w.keep(1, "check")
	w.has(out, "chat: silent from 2026-12-26T")
	w.keep(0, "put", "chat", w.write("in/c.jsonl", msg(6, "2026-12-27T19:00:00Z", "found")))
	out, _ = w.keep(1, "check")
	w.has(out, "chat: silent from 2019-12-31T") // six years between the old row and the next are a hole too, until from says otherwise
	if strings.Contains(out, "from 2026-12-26T") {
		t.Fatalf("filled, but still red:\n%s", out)
	}
}

func TestGreenCannotBeBought(t *testing.T) { // INV-13
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-10T00:00:00Z", "a")+msg(2, "2026-12-14T00:00:00Z", "b")+msg(3, "2026-12-20T00:00:00Z", "c")+msg(4, "2026-12-26T19:00:00Z", "d")))
	out, hints := w.keep(1, "check")
	if strings.Count(out, "silent from") != 3 {
		t.Fatalf("want three holes:\n%s", out)
	}
	src := w.p("root/chat/source.yaml")
	was, _ := os.ReadFile(src)
	_, line, _ := strings.Cut(hints, "source.yaml:") // the hint can be pasted as it is
	line, _, _ = strings.Cut(line, "\n")
	w.edit("chat", "explained:\n"+strings.Replace(line, "...", "phone was off", 1)+"\n")
	out, _ = w.keep(1, "check")
	if strings.Count(out, "silent from") != 2 {
		t.Fatalf("one hole explained, want two left:\n%s", out)
	}
	_ = os.WriteFile(src, append(was, "explained:\n  - {from: 2026-01-01, to: 2030-01-01, why: whatever}\n"...), 0o600)
	out, _ = w.keep(1, "check")
	w.has(out, "covers more than one hole")
	_ = os.WriteFile(src, append(was, "from: 2026-12-26\n"...), 0o600) // the shortcut a first user found
	out, _ = w.keep(1, "check")
	w.has(out, "from went from none to 2026-12-26 without")
	loose := bytes.Replace(was, []byte("quiet: 30h"), []byte("quiet: 30d"), 1)
	_ = os.WriteFile(src, loose, 0o600)
	out, _ = w.keep(1, "check")
	w.has(out, "quiet went from 30h to 30d without")
	_ = os.WriteFile(src, append(loose, "changed:\n  - {what: quiet, from: 30h, to: 30d, on: 2026-12-26, why: a test}\n"...), 0o600)
	out, _ = w.keep(1, "check")
	if strings.Count(out, "silent from") != 2 { // allowing more from today on does not erase what was a hole before
		t.Fatalf("got:\n%s", out)
	}
	_ = os.WriteFile(src, append(loose, "changed:\n  - {what: quiet, from: 30h, to: 30d, on: 2026-12-01, why: a test}\n"...), 0o600)
	_, e := w.keep(0, "check")
	w.has(e, "quiet was changed from 30h to 30d")
}

func TestPeriods(t *testing.T) { // INV-11 for files
	w := newWorld(t)
	w.set("400d")
	_, e := w.keep(2, "put", "bank", w.write("in/jan.pdf", "jan"))
	w.has(e, "--covers")
	for _, m := range []string{"2026-01", "2026-02", "2026-04..2026-11", "2026-12"} {
		w.keep(0, "put", "bank", w.write("in/"+m+".pdf", m), "--covers", m)
	}
	out, _ := w.keep(1, "check")
	if strings.Count(out, "no data") != 1 {
		t.Fatalf("want one hole:\n%s", out)
	}
	w.has(out, "bank: no data from 2026-03-01 to 2026-03-31")
	w.keep(0, "put", "bank", w.p("in/2026-02.pdf"), "--covers", "2026-03") // the same statement as another month
	w.keep(1, "check")
	w.edit("bank", "explained:\n  - {from: 2026-03-01, to: 2026-03-31, why: the bank has none}\n")
	out, _ = w.keep(0, "check")
	w.has(out, ", but for 1 known holes")
	w.keep(0, "put", "bank", w.write("in/2026-03.pdf", "march"), "--covers", "2026-03")
	w.keep(0, "check")
}

func TestMonthNotOverYetIsNoHole(t *testing.T) {
	w := newWorld(t)
	w.set("31d")
	w.keep(0, "put", "bank", w.write("in/nov.pdf", "nov"), "--covers", "2026-11")
	w.keep(0, "check")
	w.clock("2027-01-05T20:00:00Z")
	w.keep(0, "put", "bank", "--nothing")
	out, _ := w.keep(1, "check")
	w.has(out, "no data from 2026-12-01")
}

func TestSameProblemSameLine(t *testing.T) { // INV-16
	w := newWorld(t)
	w.chat()
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-20T00:00:00Z", "a")))
	one, _ := w.keep(1, "check")
	w.clock("2026-12-27T19:00:00Z")
	t.Setenv("TZ", "Asia/Shanghai")
	if two, _ := w.keep(1, "check"); one != two {
		t.Fatalf("%s\nis not\n%s", one, two)
	}
}

func TestNothingPrivateIsPrinted(t *testing.T) { // INV-15
	w := newWorld(t)
	w.chat()
	w.set("31d")
	var all strings.Builder
	add := func(a, b string) { all.WriteString(a + b) }
	add(w.keep(0, "put", "chat", w.write("in/SECRETNAME.jsonl", msg(1, "2026-12-01T00:00:00Z", "SECRETTEXT")), "--failed", "SECRETPART"))
	add(w.keep(3, "put", "chat", w.write("in/SECRETNAME.jsonl", "SECRETTEXT\n")))
	named := func(a, b string) { // put gives back the names it was just given, in the line to cite them by
		all.WriteString(strings.ReplaceAll(a, "keep:bank/SECRETFILE.pdf ", "") + b)
	}
	named(w.keep(0, "put", "bank", "--covers", "none", w.write("in/SECRETFILE.pdf", strings.Repeat("SECRETTEXT", 9))))
	named(w.keep(3, "put", "bank", "--covers", "none", w.write("in/SECRETFILE.pdf", "SECRETTEXT")))
	_ = os.Remove(w.p("root/chat/arrivals/000001/files/SECRETNAME.jsonl"))
	add(w.keep(1, "check"))
	add(w.keep(0, "ls"))
	if strings.Contains(all.String(), "SECRET") {
		t.Fatalf("private text printed:\n%s", all.String())
	}
}

func TestCredentials(t *testing.T) { // INV-17
	w := newWorld(t)
	w.strict()
	w.chat()
	w.set("31d")
	value := strings.Repeat("z9", 8)
	for i, body := range []string{
		`{"rows":[1],"session":{"accessToken":"` + value + `"}}`, `[{"name":"Cookie","value":"` + value + `"}]`, `{"cookies":[{"n":1}]}`,
		"# Netscape HTTP Cookie File\n.example.org\tTRUE\t/\tTRUE\t0\tsid\t" + value + "\n", "GET /\nSet-Cookie: " + value + "\n", "export API_KEY=" + value + "\n", "title,username,password\nx,y,z\n",
	} {
		_, e := w.keep(1, "put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/%d", i), body))
		w.has(e, "login")
		if strings.Contains(e, value) {
			t.Fatalf("the value was printed: %s", e)
		}
	}
	for i, v := range []string{`$2b$10$` + value, "your" + value, "hunter2.hunter2", value + "(", "xx" + value, "<" + value, value + "+" + value, "'" + value + "' + x"} {
		w.keep(1, "put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/v%d", i), "# a manual\npassword = "+v+"\n"))
	}
	w.keep(1, "put", "chat", w.write("in/a.jsonl", `{"id":1,"ts":1798300000,"refresh_token":"`+value+`"}`))
	if got, _ := filepath.Glob(w.p("root/*/arrivals/*")); len(got) != 0 {
		t.Fatalf("something was stored: %v", got)
	}
	w.keep(0, "put", "chat", w.write("in/a.jsonl", msg(1, "2026-12-26T19:00:00Z", `my password: `+value+` and "token":"`+value+`"`)))
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/ok.json", `{"next_page_token":"`+value+`","token":3,"password":""}`))
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/book.md", "# a book about programs\n"+ // what stands for a login and is none
		"    client_secret=os.getenv('CLIENT_SECRET'),\n    client_secret=client_secret)\n  api_key=self.openai_api_key)\n"+
		"export API_KEY=${MY_API_KEY}\nTOKEN=$MY_TOKEN\nAPI_KEY='your_key_here'\ntoken: <your-token-here>\napi_key=os.environ[\"KEY\"])\nsecret: xxxxxxxxxxxx\n"+
		"  cookie = settings.read()\n  cookie = theName + '=' + theValue + '; expires=' + when + '; path=/'\n  cookie = theName + '=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/'\n"))
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/page.html", "api_key = 'xxxx-xxx-xxx'\nTOKEN: XXXXXXXX-XXXX-XXXX\n"))
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/page.json", `{"api_key":"xxxx-xxx-xxx","headers":[{"name":"Cookie","value":"xxxxxxxx"}]}`))
	for i, v := range []string{"xxxx-xxx-xx7", "xxxx-" + value, "sk-xxxx-abcdefgh"} { // one other character, and it may be real
		w.keep(1, "put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/x%d.md", i), "api_key = '"+v+"'\n"))
		w.keep(1, "put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/x%d.json", i), `{"api_key":"`+v+`"}`))
	}
	w.keep(1, "put", "bank", "--covers", "none", w.write("in/book2.md", "client_secret=os.getenv('CLIENT_SECRET')\nclient_secret="+value+"\n"))
}

func TestPlainTextInGit(t *testing.T) { // INV-18
	w := newWorld(t)
	repo := w.p("root")
	_ = os.MkdirAll(repo, 0o755)
	if b, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	w.set("31d")
	x := w.write("in/x.pdf", "1")
	_, e := w.keep(1, "put", "bank", "--covers", "none", x)
	w.has(e, "plain text")
	w.write("root/.gitattributes", "bank/** filter=git-crypt diff=git-crypt\n")
	w.keep(0, "put", "bank", "--covers", "none", x)
	w.keep(0, "check")
	w.write("root/.gitattributes", "")
	out, _ := w.keep(1, "check")
	w.has(out, "git would hold its files in plain text")
	w.write("root/.gitignore", "bank/\n")
	w.keep(0, "check")
	t.Setenv("PATH", t.TempDir()) // git cannot answer
	w.keep(1, "check")
	w.keep(1, "put", "bank", "--covers", "none", w.write("in/y.pdf", "2"))
}

func TestWholeOrNothing(t *testing.T) { // INV-4: refused halfway, and what a killed run leaves behind
	w := newWorld(t)
	w.set("31d")
	w.write("in/s/a", "fine")
	if err := os.Symlink("/etc/hosts", w.p("in/s/b")); err != nil {
		t.Fatal(err)
	}
	w.keep(1, "put", "bank", "--covers", "none", w.p("in/s"))
	if got, _ := filepath.Glob(w.p("root/bank/arrivals/*")); len(got) != 0 {
		t.Fatalf("half stored: %v", got)
	}
	w.write("root/bank/.incoming/000001/files/half", "x")
	w.keep(1, "check") // nobody looked yet, and no crash
	_ = os.Remove(w.p("in/s/b"))
	w.keep(0, "put", "bank", "--covers", "none", w.p("in/s"))
	w.keep(0, "check")
}

func TestFirstCallSaysHowToDeclare(t *testing.T) {
	w := newWorld(t)
	_, e := w.keep(4, "put", "alipay", w.write("in/x.csv", "1"))
	w.has(e, "keep declare alipay --kind files")
	w.keep(4, "check") // nothing declared is not green
}

// A first pass goes object by object. What came in shows at once, and a last put without --partial says
// that all of it was looked at.
func TestOnlyPartsSoFar(t *testing.T) {
	w := newWorld(t)
	w.clock("2026-12-27T10:00:00-08:00")
	w.keep(0, "declare", "list", "--what", "w", "--who", "w", "--kind", "rows", "--every", "none", "--quiet", "none", "--id", "id", "--time", "t")
	out, _ := w.keep(0, "ls")
	w.has(out, "list    rows  w    -")
	for n, day := range []string{"2026-12-01", "2026-12-20"} {
		w.keep(0, "put", "list", "--partial", w.write(fmt.Sprintf("in/%d.jsonl", n), fmt.Sprintf(`{"id":"v%d","t":"%sT08:00:00-08:00"}`+"\n", n, day)))
	}
	out, _ = w.keep(0, "ls")
	w.has(out, "part 2026-12-27 10:00  2026-12-20 08:00  2 ")
	out, _ = w.keep(0, "check")
	w.has(out, "list: ok; only parts were handed over so far")
	w.keep(0, "put", "list", "--nothing")
	out, _ = w.keep(0, "check")
	if strings.Contains(out, "only parts") {
		t.Fatal(out)
	}
}

func TestHalfATrial(t *testing.T) { // a trial must not end up among the real sources
	for _, name := range []string{"KEEP_SOURCES", "KEEP_ROOT"} {
		w := newWorld(t)
		t.Setenv("HOME", w.p("home"))
		t.Setenv(name, "")
		_, e := w.keep(2, "declare", "x", "--what", "w", "--who", "w", "--kind", "files", "--every", "none")
		w.has(e, "set both KEEP_SOURCES and KEEP_ROOT")
		if _, err := os.Stat(w.p("home")); err == nil {
			t.Fatal("something was written")
		}
	}
}

// A reference made today opens the same bytes after a later version, a void, and a new name and folder,
// with the commands that docs/format.md prints. Its example cannot change.
func TestAReferenceStaysGood(t *testing.T) { // INV-6
	const row, rowHash = `{"id":"v1","title":"Café \"one\"","n":1.0}`, "4a67fd15069347440c1cf43fc82ecf1aaf70290fb4b398d63b16ff357299ee04"
	const text, textHash = "first edition\n", "b9206f47fe7c8d5d6aaa0ffc1c50fd19403d7f9d69a48d3a0cd7a23f0b14ae1d"
	b, _ := os.ReadFile("../../docs/format.md")
	_, doc, _ := strings.Cut(string(b), "## Pointing at something kept")
	doc, _, _ = strings.Cut(doc, "\n## ")
	if !strings.Contains(doc, "`"+row+"`") {
		t.Fatal("the example row is gone")
	}
	_, commands, _ := strings.Cut(doc, "```sh\n")
	commands, _, _ = strings.Cut(commands, "```")
	w := newWorld(t)
	w.keep(0, "declare", "talks", "--what", "w", "--who", "w", "--kind", "rows", "--every", "none", "--quiet", "none", "--id", "id", "--time", "at")
	w.keep(0, "declare", "books", "--what", "w", "--who", "w", "--kind", "files", "--every", "none")
	for _, n := range []string{"b/ch 1.txt", "b/same.txt", "b/back\\slash.txt"} {
		w.write("in/"+n, text)
	}
	w.keep(0, "put", "books", w.p("in/b"))
	w.keep(3, "put", "talks", w.write("in/ann.jsonl", row+"\n")) // it has no time, so it is marked
	w.write("in/b/ch 1.txt", "second edition\n")
	w.keep(0, "put", "books", w.p("in/b"))
	w.keep(3, "put", "talks", w.write("in/ann.jsonl", strings.Replace(row, "1.0", "1", 1)+"\n"))
	w.edit("books", "void:\n  - {arrival: 1, why: test}\n")
	if err := os.Rename(w.p("root"), w.p("elsewhere")); err != nil {
		t.Fatal(err)
	}
	run := func(commands string) string {
		c := exec.Command("/bin/sh", "-c", strings.ReplaceAll(commands, "<folder>", "*"))
		c.Dir = w.p("elsewhere")
		out, _ := c.Output()
		return string(out)
	}
	files, rows := 0, 0
	for _, l := range strings.Split(strings.TrimSpace(run(commands)), "\n") {
		if l == rowHash+"  "+row {
			rows++
			continue
		}
		sums, rest, _ := strings.Cut(l, ":")
		found, path, _ := strings.Cut(rest, "  ")
		b, err := os.ReadFile(filepath.Join(w.p("elsewhere"), filepath.Dir(sums), strings.ReplaceAll(path, `\\`, `\`)))
		if err != nil || string(b) != text || strings.TrimPrefix(found, `\`) != textHash {
			t.Fatalf("%v: %q", err, l)
		}
		files++
	}
	if files != 3 || rows != 1 {
		t.Fatalf("%d files, %d rows", files, rows)
	}
	if out := run(strings.NewReplacer("'v1'", "''", "ann.jsonl", "*.jsonl").Replace(commands)); !strings.Contains(out, "\n"+rowHash+"  "+row+"\n") {
		t.Fatalf("trying every row: %q", out)
	}
	if out := run(strings.NewReplacer(rowHash[:16], strings.Repeat("0", 16), textHash[:16], strings.Repeat("0", 16)).Replace(commands)); out != "" {
		t.Fatalf("a wrong hash found %q", out)
	}
}

func TestOnlineOnlyFileSaysWhatToDo(t *testing.T) {
	err := onlineOnly(fmt.Errorf("%w. Nothing was stored.", &os.PathError{Op: "read", Path: "a.pdf", Err: syscall.EDEADLK}))
	if !strings.Contains(err.Error(), "only in the cloud") || !strings.Contains(err.Error(), "Nothing was stored.") {
		t.Fatal(err)
	}
	if other := errors.New("x"); onlineOnly(other) != other || onlineOnly(nil) != nil {
		t.Fatal("other errors stay as they are")
	}
}

// What stands in the place of a login is no login, in text and in JSON alike; what may be one still is.
func TestNoLoginAfterAll(t *testing.T) { // INV-17
	w := newWorld(t)
	w.strict()
	w.set("31d")
	for i, l := range []string{
		"password: changeme", "password: CHANGE_ME", "password: ********", "token: ••••••••••••", "token: xxxxxxxx...", "token: sk-xxxxxxxxxxxx",
		"secret: REDACTED", "secret: [redacted]", "password: required,", "token: q3_cross_pane_collaboration", "token: next-page-cursor",
	} {
		w.keep(0, "put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/%d.md", i), l+"\n"))
		name, v, _ := strings.Cut(l, ": ")
		w.keep(0, "put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/%d.json", i), fmt.Sprintf(`{%q:%q,"headers":[{"name":%q,"value":%q}]}`, name, v, name, v)))
	}
	w.keep(0, "put", "bank", "--covers", "none", w.write("in/code.json", `{"token":"${API_TOKEN}","password":"<your password>","secret":"{{ vault.secret }}","api_key":"your_key_here"}`))
	for i, l := range []string{
		"pass" + "word: correct-horse-battery-staple", "secret: q3_cross_pane_collaboration", // words can be a password
		"tok" + "en: Zq_16C7e42F292c6912E7710c838347Ae", "tok" + "en: a8f3k2_q9x7m1", "tok" + "en: 123e4567-e89b-12d3-a456-426614174000",
		"pass" + "word: changeme2026!", "pass" + "word: redacted-Zx81pq", "tok" + "en: sk-xxxx9fQ2", "tok" + "en: abcdefghijklmnop",
	} {
		w.keep(1, "put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/real%d.md", i), l+"\n"))
		name, v, _ := strings.Cut(l, ": ")
		w.keep(1, "put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/real%d.json", i), fmt.Sprintf(`{%q:%q}`, name, v)))
	}
}

// A login in a header: its scheme, or a short cookie before it, does not hide it.
func TestLoginInAHeader(t *testing.T) { // INV-17
	w := newWorld(t)
	w.strict()
	w.set("31d")
	v := strings.Repeat("Zq7", 8) // made up
	put := func(want int, i int, body string) {
		t.Helper()
		_, e := w.keep(want, "put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/%d-%d", want, i), body))
		if strings.Contains(e, v) {
			t.Fatalf("the value was printed: %s", e)
		}
	}
	for i, l := range []string{
		"Authorization: Bearer " + v, "authorization: bearer " + v, "> Authorization: Bearer " + v, "Authorization: Basic " + v + "==", "Authorization: token " + v,
		`"Authorization": "Bearer ` + v + `",`, "Proxy-Authorization: Basic " + v, "x-api-key: " + v, "> x-api-key: " + v, "Cookie: a=1; sid=" + v, "> cookie: sid=" + v,
		"< Set-Cookie: s=" + v + "; Path=/",
	} {
		put(1, i, "GET / HTTP/1.1\n"+l+"\n")
	}
	put(1, 90, `{"headers":{"Authorization":"Bearer `+v+`"}}`)
	for i, l := range []string{
		"Authorization: Bearer authentication is what most services use.", "Authorization: Bearer <access token>", "Authorization: Bearer ${ACCESS_TOKEN}",
		"Authorization: Bearer $ACCESS_TOKEN", "Authorization: Bearer YOUR_ACCESS_TOKEN", "Authorization: Bearer xxxxxxxxxxxxxxxx", "Authorization: Bearer [REDACTED]",
		`"Authorization": f"Bearer {access_token}",`, `"Authorization": "Bearer {access_token}"`, `'Authorization': 'Bearer ' + accessToken,`, "Authorization: Bearer",
		"The header Authorization: Bearer " + "carries the token.", "Cookie: a small file that a site leaves behind; see page=12",
		"> Authorization: a quoted remark about it", "Authorization: Basic ESTA/visa-waiver", "authorization: basic 2026-03-01", "Authorization: Bearer (JWT-based)",
		"Authorization: Bearer eyJhbGci...", "Cookie: used for x; duration=13 months; purpose=analytics", "Cookie: a=b; expires=2026-12-31",
	} {
		put(0, i, "# how it works\n"+l+"\n")
	}
	for i, l := range []string{ // in JSON a value is a value, not prose
		`{"authorization":"Bearer correcthorsebattery"}`, `{"name":"Authorization","value":"Bearer abcdefghijklmnop"}`, `{"password":"your_real_pw_99"}`,
		`{"password":"${not a placeholder}hunter2"}`, `{"Authorization":"ApiKey ` + v + `"}`,
	} {
		put(1, 200+i, l)
	}
	put(0, 90, `{"headers":{"Authorization":"Bearer <access token>","X":1},"more":[{"authorization":"Bearer {access_token}"}]}`)
}

func TestLoginsInMoreFiles(t *testing.T) { // INV-17
	w := newWorld(t)
	w.strict()
	w.papers()
	v := "Zq7mK2p" + "Rt9wXv4b"
	n := 0
	put := func(want int, text string) {
		t.Helper()
		n++
		out, e := w.keep(want, "put", "work", w.write(fmt.Sprintf("in/%d.txt", n), text))
		if strings.Contains(out+e, v) {
			t.Fatal("the value was printed")
		}
	}
	long := strings.Repeat("Ab1+", 16)
	for _, text := range []string{
		"HTTP/2 200\r\ncontent-type: application/json\r\n\r\n{\"access_token\":\"" + v + "\"}\n", // curl -i
		"\ufeff{\"password\":\"" + v + "\"}",
		"{\"n\":1}\n{broken\n{\"a\":{\"password\":\"" + v + "\"}}\n",
		"{'user': 'me', 'password': '" + v + "'}\n",
		"users:\n  - password: " + v + "\n",
		`{"header":[{"key":"Authorization","value":"Bearer ` + v + `"}]}`,
		"Authorization: Bot " + v + "\n", `{"name":"password","key":"f1","value":"` + v + `"}`,
		"notes\n-----BEGIN RSA PRIVATE" + " KEY-----\n" + long + "\n",
		"https://me:" + v + "@example.org\n",
	} {
		put(1, text)
	}
	for _, text := range []string{
		"- Token: 每百万0.5美元\n- cookie: 有效期30天\n- password: 6-20位，区分大小写\n- password: 2026-12-27 changed\n- password: 2026-12-27T10:00\n- token: 1,234,567\n- cookie: https://example.org/2024/policy\n- secret: db-creds-v2\n- secret: /etc/app1/secret.txt\n- cookie: cookies-2026.txt\n",
		"<p>\n{\"cookie\":{\"consent\":true},\"a\":1}\n{\"cookies\":[\"necessary\",\"stats\"]}\n{\"password\":\"Enter your password\"}\n{\"level\":\"info\",\"token\":\"next page 12\"}\n</p>\n",
		"<script>var t={\"password\":\"Enter your password\",\"csrfToken\":\"" + v + "\"}</script>\n", // a saved page
		"- Password: something you know\n- Cookies: necessary\n",
		"-----BEGIN RSA PRIVATE" + " KEY-----\n...\n", "-----BEGIN CERTIFICATE-----\n" + long + "\n",
		`{"list":[{"key":"token","value":"next_page_cursor"}]}`,
		"see https://user:password@example.org for the form\n", "https://user:password@example.org\n",
		"{'password': get_password(x)}\n", "{\"n\":1}\n{broken\n{\"password\":\"${PASSWORD_OF_ALL}\"}\n",
	} {
		put(0, text)
	}
	cells := w.write("in/cells.csv", "id,password\n1,correct horse battery staple\n")
	w.keep(2, "put", "work", "--not-a-login", "password=correct horse battery staple is a famous example", cells)
	w.keep(0, "put", "work", "--not-a-login", "password=the password column has the example of a comic", cells)
}
