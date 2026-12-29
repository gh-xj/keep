package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

func (w *world) record(source, arrival string) (r store.Record) {
	w.Helper()
	b, err := os.ReadFile(w.p("root/" + source + "/arrivals/" + arrival + "/record.json"))
	if err != nil {
		w.Fatal(err)
	}
	if err := json.Unmarshal(b, &r); err != nil {
		w.Fatal(err)
	}
	return r
}

// toRead takes the reference by which a failed command's output can be read out of what was said about it.
func toRead(said string) string {
	_, ref, _ := strings.Cut(said, "Read it: keep latest '")
	ref, _, _ = strings.Cut(ref, "'")
	return ref
}

func (w *world) sh(want int, source, name, script string) (stdout, stderr string) {
	w.Helper()
	return w.keep(want, "add", "--source", source, ".", "--name", name, "--", "sh", "-c", script)
}

func TestRunStoresWhatTheCommandSaid(t *testing.T) { // INV-30, INV-1
	w := newWorld(t)
	w.set("none")
	out, _ := w.keep(0, "add", "--source", "bank", "q", "--name", "a.txt", "--", "printf", `a\000b\r\n -x`)
	w.has(out, "keep:bank/q/a.txt sha256:")
	got, _ := w.keep(0, "latest", "bank", "q/a.txt")
	if got != "a\x00b\r\n -x" {
		t.Fatalf("stored %q", got)
	}
	r := w.record("bank", "000001")
	if r.Run == nil || strings.Join(r.Run.Command, " ") != `printf a\000b\r\n -x` || r.Run.Exit != 0 || r.Run.Start.IsZero() || r.Run.End.IsZero() || r.Partial || len(r.Set) != 1 || r.Set[0].Origin != "" {
		t.Fatalf("%+v %+v", r.Run, r)
	}
	w.sh(0, "bank", "b.txt", "echo out; echo warning >&2")
	if got, _ := w.keep(0, "latest", "bank", "b.txt.stderr"); got != "warning\n" {
		t.Fatalf("stderr %q", got)
	}
	w.keep(0, "check")
}

func TestRunGivesStandardInputOn(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	c := program("add", "--source", "bank", ".", "--name", "in.txt", "--", "cat")
	c.Stdin = strings.NewReader("from outside\n")
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, b)
	}
	if got, _ := w.keep(0, "latest", "bank", "in.txt"); got != "from outside\n" {
		t.Fatalf("%q", got)
	}
}

func TestRunThatFailsIsKeptAndSaid(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	run := func(want int, script string) (string, string) {
		t.Helper()
		return w.keep(want, "add", "--source", "bank", ".", "--name", "a.txt", "--", "sh", "-c", script)
	}
	run(0, "echo the good and long answer of november")
	out, errs := run(exitMarked, "echo oops; exit 7")
	if out != "" {
		t.Fatalf("a line to cite a failed command by: %q", out)
	}
	w.has(errs, "THE COMMAND FAILED: exit 7")
	ref := toRead(errs)
	if got, _ := w.keep(0, "latest", ref); got != "oops\n" {
		t.Fatalf("by its reference: %q", got)
	}
	got, errs := w.keep(0, "latest", "bank", "a.txt")
	if got != "the good and long answer of november\n" {
		t.Fatalf("latest gives %q", got)
	}
	w.has(errs, "a command for it has failed since (exit 7); what it printed is kept as failed/a.txt")
	r := w.record("bank", "000002")
	if !r.Partial || r.Run.Exit != 7 || len(r.Doubts) > 0 || r.Set[0].Shrunk {
		t.Fatalf("%+v %+v", r.Run, r)
	}
	w.keep(0, "check") // not red by itself

	w.every("bank", "none", "31d")
	w.keep(0, "put", "bank", "--covers", "2026-11", w.write("nov.txt", "november"))

	w.clock("2027-03-01T20:00:00Z") // it was no look and fills no period
	w.every("bank", "31d", "none")
	run(exitMarked, "echo no; exit 1")
	w.every("bank", "none", "31d")
	out, _ = w.keep(exitProblem, "check")
	w.has(out, "nobody looked since 2026-12-26")
	w.keep(0, "put", "bank", "--covers", "2027-02", w.write("feb.txt", "february"))
	out, _ = w.keep(exitProblem, "check")
	w.has(out, "no data from 2026-12-01 to 2027-01-31") // what failed had both months
}

func TestRunThatOnlyEverFailed(t *testing.T) { // INV-30: there is nothing better to give, and a good one takes over
	w := newWorld(t)
	w.set("none")
	w.sh(exitMarked, "bank", "a", "echo first; exit 1")
	w.sh(exitMarked, "bank", "a", "echo second; kill -TERM $$")
	if got, _ := w.keep(0, "latest", "bank", "failed/a"); got != "second\n" {
		t.Fatalf("%q", got)
	}
	if r := w.record("bank", "000002"); r.Run.Signal != "terminated" || r.Run.Exit != -1 {
		t.Fatalf("%+v", r.Run)
	}
	w.sh(0, "bank", "a", "echo x")
	if got, _ := w.keep(0, "latest", "bank", "a"); got != "x\n" {
		t.Fatalf("%q", got)
	}
}

func TestRunSmallerOrSilentIsNormal(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	w.keep(0, "add", "--source", "bank", ".", "--name", "a", "--", "echo", "a long list of many things that are there today")
	w.keep(0, "add", "--source", "bank", ".", "--name", "a", "--", "echo")
	w.keep(0, "add", "--source", "bank", ".", "--name", "a", "--", "true")
	w.keep(0, "latest", "keep:bank/a sha256:e3b0c44298fc1c14")
	if got, _ := w.keep(0, "latest", "bank", "a"); got != "" {
		t.Fatalf("%q", got)
	}
	w.keep(0, "check")
}

func TestRunTimeout(t *testing.T) { // INV-30: the whole group goes
	w := newWorld(t)
	w.set("none")
	child := w.p("child")
	start := time.Now()
	_, errs := w.keep(exitMarked, "add", "--source", "bank", ".", "--name", "a", "--timeout", "300ms", "--", "sh", "-c", "echo begun; sleep 30 & echo $! > "+child+"; wait")
	w.has(errs, "timeout")
	if time.Since(start) > 10*time.Second {
		t.Fatal("it waited")
	}
	if r := w.record("bank", "000001"); !r.Run.TimedOut || r.Run.Signal != syscall.SIGKILL.String() {
		t.Fatalf("%+v", r.Run)
	}
	b, _ := os.ReadFile(child)
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	for syscall.Kill(pid, 0) == nil { // it is gone when init has collected it
		if time.Since(start) > 10*time.Second {
			t.Fatal("a child of the command went on")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRunThatCannotStart(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	before := tree(t, w.p("root"))
	w.keep(exitUnreached, "add", "--source", "bank", ".", "--name", "a", "--", w.p("no-such-program"))
	if len(tree(t, w.p("root"))) != len(before) {
		t.Fatal("something was stored")
	}
}

func TestRunRefusedBeforeItRuns(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("31d")
	w.chat()
	w.keep(0, "declare", "free", "--what", "w", "--who", "w", "--kind", "files", "--every", "none")
	mark := w.p("ran")
	for _, args := range [][]string{
		{"add", "--source", "bank", ".", "--name", "a", "--"},    // needs a period
		{"add", "--source", "free", ".", "--name", "../a", "--"}, // outside
		{"add", "--source", "chat", ".", "--name", "a", "--"},    // rows
		{"add", "--source", "free", ".", "--name", "a", "--timeout", "0s", "--"},
		{"add", "--source", "free", ".", "--name", "a", "--note", "token=x", "--"},
	} {
		w.keep(exitUsage, append(args, "touch", mark)...)
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("it ran")
	}
}

func TestRunLoginOnTheCommandLine(t *testing.T) { // INV-30, INV-17
	w := newWorld(t)
	w.set("none")
	mark := w.p("ran")
	const v = "s3cr3tvalue99"
	for _, args := range [][]string{
		{"TOKEN=" + v},
		{"--password=" + v},
		{"--api-key", v},
		{"-H", "X-Api-Key: " + v},
		{"-H", "Authorization: Bearer " + v},
		{"Authorization: Bearer " + v},
		{"--header=Cookie: a=1; session=" + v},
		{"https://example.org/x?page=1&access_token=" + v},
		{`{"client_secret": "` + v + `"}`},
		{"curl --token " + v + " https://example.org"},
		{"https://alice:" + v + "@example.org/x"}, {"postgres://u:" + v + "@h/db"}, {"-u", "alice:" + v}, {"-b", "session=" + v},
		{`curl -d "{\"password\":\"` + v + `\"}"`}, {`{"password":"my long pass phrase"}`}, {"Authorization: ApiKey " + v},
		{"https://tok_" + v + "abcdef@example.org/x"}, {"-ualice:" + v}, {"--proxy-user", "alice:" + v}, {"--user=alice:" + v}, {"http", "-a", "alice:" + v},
	} {
		out, errs := w.keep(exitProblem, append([]string{"add", "--source", "bank", ".", "--name", "a", "--", "touch", mark}, args...)...)
		w.has(errs, "nothing was run")
		if strings.Contains(out+errs, v) {
			t.Fatalf("the value was printed for %q", args)
		}
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("it ran")
	}
	for _, args := range [][]string{
		{"TOKEN=${TOKEN}"}, {"-H", "Authorization: Bearer $TOKEN"}, {"--password", "********"}, {"--token", "--verbose-output"},
		{"--token=next_page_cursor"}, {"--max-token", "123456789"}, {"password=short"},
		{"--cookie", "cookies.txt"}, {"--token", w.write("tokenfile", "x")}, {"--secret", "id=npm,src=/x"}, {"-u", "1000:1000"}, {"https://example.org:8080/a@b"},
		{"sh", "-c", "TOKEN=$(security find-generic-password -w x) curl y"}, {"-H", "Authorization: Bearer $(cat file of mine)"}, {"-u", "postgres:postgres"},
		{"-u", "https://example.org/long/path"}, {"rsync", "-a", "host:backups-of-2026"}, {"ssh://git@example.org/x"},
	} {
		w.keep(0, append([]string{"add", "--source", "bank", ".", "--name", "a", "--", "true"}, args...)...)
	}
}

func TestWhatAFailedCommandPrintedIsCalledThat(t *testing.T) { // INV-30: whoever cites, reads or lists it is told
	w := newWorld(t)
	w.set("none")
	_, e := w.sh(exitMarked, "bank", "a", "echo half; exit 7")
	ref := toRead(e)
	w.has(e, "exit 7")
	w.has(e, "arrival 1")
	w.has(e, "keep latest '"+ref+"'")
	_, e = w.keep(exitMarked, "add", "--source", "bank", ".", "--name", "a", "--", "sh", "-c", "echo half; exit 7") // also without --refs
	w.has(e, "keep latest 'keep:")
	_, e = w.keep(0, "latest", ref)
	w.has(e, "a command that failed: exit 7")
	_, e = w.keep(0, "check", "--refs-in", w.write("r.md", ref))
	w.has(e, "r.md:1: note: printed by a command that failed: exit 7")
	w.has(first(w.keep(0, "check", "--json", "--refs-in", w.p("r.md"))), `"failed_command":true`)
	w.has(first(w.keep(0, "latest", "bank", "failed/a", "--json")), `"exit":7`)
	w.has(first(w.keep(0, "ls", "bank", "--arrivals")), "the command failed: exit 7")
	out, _ := w.sh(0, "bank", "a", "echo half") // the same bytes from one that did not fail
	if _, e = w.keep(0, "latest", strings.TrimSpace(out)); strings.Contains(e, "failed") {
		t.Fatal(e)
	}
}

func TestFailedOutputIsNeverTheBetterOne(t *testing.T) { // INV-30, INV-9
	w := newWorld(t)
	w.set("none")
	w.sh(exitMarked, "bank", "a.txt", `printf "%0200d\n" 7; exit 1`)
	_, e := w.keep(0, "latest", "bank", "failed/a.txt") // given, and said
	w.has(e, "printed by a command that failed")
	_, e = w.keep(0, "latest", "bank", "--to", w.p("all"))
	w.has(e, "printed by a command that failed")
	w.keep(0, "put", "bank", w.write("in/a.txt", "good")) // far smaller, and no loss
	w.want(first(w.keep(0, "latest", "bank", "a.txt")), "good")
	w.keep(0, "check")

	w.sh(exitMarked, "bank", "b", "echo accepted; exit 1")
	w.edit("bank", "explained:\n  - {arrival: 3, why: grep found nothing}\n")
	w.sh(exitMarked, "bank", "b", "echo garbage; exit 1")
	w.want(first(w.keep(0, "latest", "bank", "failed/b")), "accepted\n")

	w.sh(exitMarked, "bank", "c", "echo half; exit 7")
	w.sh(0, "bank", "c", "echo whole")
	_, e = w.keep(exitUnreached, "diff", "bank", "c") // the failed run is no version of it
	w.has(e, "there is only one version")
}

func TestRunIsNotRunForNothing(t *testing.T) { // INV-30: what would be refused anyway is refused before
	w := newWorld(t)
	w.set("none")
	w.edit("bank", "void:\n  - {arrival: 9, why: x}\n")
	_, e := w.keep(exitProblem, "add", "--source", "bank", ".", "--name", "a", "--", "touch", w.p("ran"))
	w.has(e, "Nothing was run")
	if _, err := os.Stat(w.p("ran")); err == nil {
		t.Fatal("it ran")
	}
}

func TestRunListedWithoutItsCommandLine(t *testing.T) { // INV-15
	w := newWorld(t)
	w.set("none")
	w.keep(0, "add", "--source", "bank", ".", "--name", "x", "--", "echo", "/etc/SECRET.pdf")
	out, _ := w.keep(0, "ls", "bank", "--arrivals", "--json")
	w.has(out, `"exit":0`)
	if strings.Contains(out, "SECRET") {
		t.Fatal(out)
	}
	if r := w.record("bank", "000001"); len(r.Run.Command) != 2 {
		t.Fatalf("%+v", r.Run)
	}
}

func TestRunToldToStop(t *testing.T) { // INV-30: half an answer from a command that ends politely
	w := newWorld(t)
	w.set("none")
	c := program("add", "--source", "bank", ".", "--name", "a", "--", "sh", "-c", "trap 'exit 0' TERM; echo half; touch "+w.p("up")+"; while :; do sleep 0.05; done")
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if _, err := os.Stat(w.p("up")); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	_ = c.Process.Signal(syscall.SIGTERM)
	_ = c.Wait()
	if c.ProcessState.ExitCode() != exitMarked {
		t.Fatalf("exit %d", c.ProcessState.ExitCode())
	}
	if r := w.record("bank", "000001"); r.Run.Exit != 0 || r.Run.Stopped != "terminated" || !r.Partial {
		t.Fatalf("%+v", r.Run)
	}
}

func TestRunWithoutAnAnswer(t *testing.T) { // INV-30: exit 0, no output, and something on standard error
	w := newWorld(t)
	w.set("none")
	w.sh(0, "bank", "q.csv", "echo the good answer")
	for _, script := range []string{"echo no such ledger >&2", "echo; echo no such ledger >&2"} {
		_, e := w.sh(exitMarked, "bank", "q.csv", script)
		w.has(e, "exit 0, but it printed nothing, only something on standard error")
		w.has(e, "no such ledger")
		w.want(first(w.keep(0, "latest", "bank", "q.csv")), "the good answer\n")
	}
	if r := w.record("bank", "000002"); !r.Partial || !r.Run.NoAnswer || r.Run.Exit != 0 {
		t.Fatalf("%+v", r.Run)
	}
	// 0.5.0 took it for an answer; its record is read as what it was
	p := w.p("root/bank/arrivals/000002/record.json")
	b, _ := os.ReadFile(p)
	old := strings.NewReplacer(`"no_answer": true,`, "", `"no_answer":true,`, "", `"partial": true,`, "", `"partial":true,`, "").Replace(string(b))
	if old == string(b) {
		t.Fatal("nothing to take out")
	}
	w.keep(0, "declare", "old", "--what", "w", "--who", "w", "--kind", "files", "--every", "none")
	w.keep(0, "add", "--source", "old", ".", "--name", "q.csv", "--", "echo", "good")
	w.keep(exitMarked, "add", "--source", "old", ".", "--name", "q.csv", "--", "sh", "-c", "echo no >&2")
	p = w.p("root/old/arrivals/000002/record.json")
	b, _ = os.ReadFile(p)
	_ = os.Chmod(p, 0o600)
	old = strings.Replace(regexp.MustCompile(`\s*"(no_answer|partial)": ?true,`).ReplaceAllString(string(b), ""), "keep "+version, "keep 0.5.0", 1)
	if err := os.WriteFile(p, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	last := w.p("root/old/.last")
	_ = os.Chmod(last, 0o600)
	h := sha256.Sum256([]byte(old))
	_ = os.WriteFile(last, []byte("2 "+hex.EncodeToString(h[:])+"\n"), 0o600)
	w.want(first(w.keep(0, "latest", "old", "q.csv")), "good\n")

	w.keep(0, "add", "--source", "bank", ".", "--name", "blank", "--", "sh", "-c", "echo >&2")
	if out, _ := w.keep(0, "ls", "bank", "--arrivals"); strings.Count(out, "failed") != 2 {
		t.Fatalf("called failed later, and not at once: %s", out)
	}
	_, e := w.keep(0, "add", "--source", "bank", ".", "--name", "quiet", "--", "true") // nothing at all: a success, and said
	w.has(e, "it printed nothing at all")
}

func TestRunSaysHowMuchItPrinted(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	secret := "s3cr3t" + "value99"
	out, e := w.keep(0, "add", "--source", "bank", ".", "--name", "q", "--", "sh", "-c", "echo header; printf 'cannot find it\\nsecond\\nthird\\nfourth\\n' >&2")
	if strings.Count(out, "\n") != 2 || !strings.HasPrefix(out, "keep:bank/q ") {
		t.Fatal(out)
	}
	w.has(e, "1 line, 7 bytes")
	w.has(e, "standard error: cannot find it")
	w.has(e, "third")
	if strings.Contains(e, "fourth") {
		t.Fatal(e)
	}
	f := w.write("s.sh", "echo ok; echo 'mys"+"ql -p"+secret+" failed' >&2") // a shape that the door for files does not know
	_, e = w.keep(0, "add", "--source", "bank", ".", "--name", "r", "--", "sh", "-c", `. "$0"`, f)
	if strings.Contains(e, secret) {
		t.Fatal("a login was printed")
	}
	w.has(first(w.keep(0, "add", "--source", "bank", ".", "--name", "j", "--json", "--", "printf", "a\\nb")), `"output":{"bytes":3,"lines":2}`)
}

func TestRunGivesNoLineForNothing(t *testing.T) { // INV-30: an empty file is no evidence to copy
	w := newWorld(t)
	w.set("none")
	out, e := w.sh(exitMarked, "bank", "a", "echo why >&2; exit 2")
	if out != "" || !strings.HasPrefix(toRead(e), "keep:bank/failed/a.stderr ") {
		t.Fatal(out, e)
	}
	out, _ = w.sh(0, "bank", "b", "true")
	if strings.Contains(out, "keep:") {
		t.Fatal(out)
	}
	out, _ = w.keep(exitMarked, "add", "--source", "bank", ".", "--name", "c", "--json", "--", "sh", "-c", "echo why >&2; exit 2")
	if strings.Contains(out, "keep:bank/failed/c ") {
		t.Fatal(out)
	}
	_, e = w.keep(0, "latest", "bank", "--refs")
	w.has(e, "printed by a command that failed (exit 2): failed/a.stderr")
}

func TestRunWritesDownWhere(t *testing.T) { // INV-30: a relative path means something only from there
	w := newWorld(t)
	w.set("none")
	w.keep(0, "add", "--source", "bank", ".", "--name", "a", "--", "echo", "x")
	here, _ := os.Getwd()
	if r := w.record("bank", "000001"); r.Run.Cwd != here {
		t.Fatalf("%q", r.Run.Cwd)
	}
	w.has(first(w.keep(0, "latest", "bank", "a", "--json")), `"cwd":"`+here)
	if out, _ := w.keep(0, "ls", "bank", "--arrivals", "--json"); strings.Contains(out, here) {
		t.Fatal(out)
	}
}

func TestRunFailedInPlainWords(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	out, e := w.sh(exitMarked, "bank", "a", "echo half; exit 7")
	w.has(e, "THE COMMAND FAILED: exit 7")
	w.has(e, "there is no good version of it yet")
	if strings.Contains(out+e, "new files") || strings.Contains(e, "no look") || strings.Contains(e, "period") {
		t.Fatal(out + e)
	}
	w.sh(0, "bank", "a", "echo good")
	_, e = w.sh(exitMarked, "bank", "a", "echo worse; exit 7")
	w.has(e, "the good version from before is still there, and is what you get from: keep latest bank 'a'")
}

func TestRunIsCitedByItsOwnName(t *testing.T) { // INV-30, INV-20
	w := newWorld(t)
	w.set("none")
	w.keep(0, "put", "bank", "--under", "old", w.write("in/x.txt", "same\n"))
	out, _ := w.keep(0, "add", "--source", "bank", "new", "--name", "y.txt", "--", "echo", "same")
	w.has(out, "keep:bank/new/y.txt sha256:")
	w.keep(0, "latest", strings.TrimSpace(out[strings.Index(out, "keep:"):]))
	w.has(first(w.keep(0, "put", "bank", "--under", "third", "--refs", w.p("in/x.txt"))), "keep:bank/third/x.txt ")
}

func TestRunHasNoDryRun(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	_, e := w.keep(exitUsage, "add", "--source", "bank", ".", "--name", "a", "--dry-run", "--", "touch", w.p("ran"))
	w.has(e, "--dry-run is for files")
	if _, err := os.Stat(w.p("ran")); err == nil {
		t.Fatal("it ran")
	}
}

func TestRunMoreShapesOfALogin(t *testing.T) { // INV-30, INV-17: as common tools take them
	w := newWorld(t)
	w.set("none")
	mark := w.p("ran")
	v := "Zq7mK2p" + "Rt9wXv4b"
	for _, args := range [][]string{
		{"curl", "-su", "alice:" + v, "https://example.org"}, {"curl", "-sSu", "alice:" + v}, {"curl", "-sb", "session=" + v}, {"curl -su alice:" + v + " https://example.org"},
		{"curl", "-u", v + ":", "https://example.org"}, {"curl", "-u", v + ":x"}, {"https://" + v + ":@example.org/"},
		{"mysql", "-u", "root", "-p" + v}, {"sshpass", "-p", v, "ssh", "h"}, {"docker", "login", "-u", "me", "-p", v}, {"redis-cli", "-a", v, "ping"},
		{"PGPASSWORD=" + v, "psql"}, {"GITHUB_TOKEN=" + v}, {"AWS_SECRET_ACCESS_KEY=" + v}, {"-H", "PRIVATE-TOKEN: " + v}, {"--oauth2-bearer", v}, {"--gitlab-token", v},
		{"-H", "Authorization: Bot " + v}, {"-H", "Authorization: OAuth " + v},
		{"--password", "hunter(" + v}, {"password=Ab.cd(" + v},
	} {
		_, e := w.keep(exitProblem, append([]string{"add", "--source", "bank", ".", "--name", "a", "--", "touch", mark}, args...)...)
		w.has(e, "nothing was run")
		if strings.Contains(e, v) {
			t.Fatalf("the value was printed for %q", args)
		}
	}
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("it ran")
	}
	for _, args := range [][]string{
		{"--page-token", v}, {"next_token=" + v}, {"--max-tokens", "123456789"}, {"PGPASSWORD=$PGPASSWORD", "psql"}, {"mysql", "-p"}, {"mkdir", "-p", "folder2026/of/mine"},
		{"docker", "run", "-p", "8080:80800000"}, {"cp", "-a", "archive2026old"}, {"sort", "-ru", "a2:bbbbbbbbb1"}, {"python3", "-c", "my_token = get_token(x); password = os.environ['P']"},
		{"bash", "-c", "export PGPASSWORD=$DB_PASS; psql"}, {"GH_TOKEN=$GH_TOKEN_2", "gh"}, {"https://example.org/?pagination_token=" + v + "&cursor_token=" + v},
		{"python3", "-c", "tokenizer.pad_token = tokenizer.eos_token"}, {"jq", "{api_token: .api_token}"}, {"sqlite3", "x", "select 1 from s join u on s.user_token=u.user_token"},
		{"rsync", "-u", "backup-host-01:data/", "."}, {"bash", "-c", "curl https://example.org | grep -ob key=something1"}, {"bash", "-c", "curl -s x && grep -ob key=something1 f"},
		{"jq", "{user_password: .settings.pw}"}, {"bash", "-c", "PGPASSWORD=$db_pass2; psql"}, {"docker", "compose", "-p", "myproject-1", "up", "login"},
		{"curl", "-u", "me@example.org2026:"}, {"--token-file", "tokens2026.txt"}, {"-H", "Authorization: Bearer $GITHUB_TOKEN"}, {"grep", "-c", "token expires_at 2026"},
	} {
		w.keep(0, append([]string{"add", "--source", "bank", ".", "--name", "a", "--", "true"}, args...)...)
	}
}
