package cli

import (
	"encoding/json"
	"os"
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

func (w *world) sh(want int, source, name, script string) (stdout, stderr string) {
	w.Helper()
	return w.keep(want, "run", source, "--name", name, "--refs", "--", "sh", "-c", script)
}

func TestRunStoresWhatTheCommandSaid(t *testing.T) { // INV-30, INV-1
	w := newWorld(t)
	w.set("none")
	out, _ := w.keep(0, "run", "bank", "--name", "a.txt", "--under", "q", "--refs", "--", "printf", `a\000b\r\n -x`)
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
	c := program("run", "bank", "--name", "in.txt", "--", "cat")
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
	w.set("31d")
	run := func(want int, covers, script string) (string, string) {
		t.Helper()
		return w.keep(want, "run", "bank", "--name", "a.txt", "--covers", covers, "--refs", "--", "sh", "-c", script)
	}
	run(0, "2026-11", "echo the good and long answer of november")
	out, errs := run(exitMarked, "2026-12-01..2026-12-20", "echo oops; exit 7")
	w.has(errs, "THE COMMAND FAILED: exit 7")
	ref := strings.TrimSpace(out[strings.Index(out, "keep:"):])
	if got, _ := w.keep(0, "latest", ref); got != "oops\n" {
		t.Fatalf("by its reference: %q", got)
	}
	got, errs := w.keep(0, "latest", "bank", "a.txt")
	if got != "the good and long answer of november\n" {
		t.Fatalf("latest gives %q", got)
	}
	w.has(errs, "doubtful")
	r := w.record("bank", "000002")
	if !r.Partial || r.Run.Exit != 7 || len(r.Doubts) > 0 || r.Set[0].Shrunk {
		t.Fatalf("%+v %+v", r.Run, r)
	}
	w.keep(0, "check") // not red by itself

	w.clock("2027-03-01T20:00:00Z") // it was no look and fills no period
	run(exitMarked, "2027-01", "echo no; exit 1")
	out, _ = w.keep(exitProblem, "check")
	w.has(out, "nobody looked since 2026-12-26")
	w.keep(0, "run", "bank", "--name", "feb.txt", "--covers", "2027-02", "--", "echo", "february")
	out, _ = w.keep(exitProblem, "check")
	w.has(out, "no data from 2026-12-01 to 2027-01-31") // what failed had both months
}

func TestRunThatOnlyEverFailed(t *testing.T) { // INV-30: there is nothing better to give, and a good one takes over
	w := newWorld(t)
	w.set("none")
	w.sh(exitMarked, "bank", "a", "echo first; exit 1")
	w.sh(exitMarked, "bank", "a", "echo second; kill -TERM $$")
	if got, _ := w.keep(0, "latest", "bank", "a"); got != "second\n" {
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
	w.set("31d")
	w.keep(0, "run", "bank", "--name", "a", "--covers", "none", "--", "echo", "a long list of many things that are there today")
	w.keep(0, "run", "bank", "--name", "a", "--covers", "none", "--", "echo")
	out, _ := w.keep(0, "run", "bank", "--name", "a", "--covers", "none", "--refs", "--", "true")
	w.has(out, "keep:bank/a sha256:e3b0c44298fc1c14")
	w.keep(0, "latest", "keep:bank/a sha256:e3b0c44298fc1c14")
	if got, _ := w.keep(0, "latest", "bank", "a"); got != "" {
		t.Fatalf("%q", got)
	}
	w.keep(0, "check")
}

func TestRunTimeout(t *testing.T) { // INV-30: the whole group goes
	w := newWorld(t)
	w.set("none")
	mark := w.p("late")
	start := time.Now()
	_, errs := w.keep(exitMarked, "run", "bank", "--name", "a", "--timeout", "300ms", "--", "sh", "-c", "echo begun; (sleep 2; touch "+mark+") & sleep 30")
	w.has(errs, "timeout")
	if time.Since(start) > 10*time.Second {
		t.Fatal("it waited")
	}
	if r := w.record("bank", "000001"); !r.Run.TimedOut || r.Run.Signal != syscall.SIGKILL.String() {
		t.Fatalf("%+v", r.Run)
	}
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(mark); err == nil {
		t.Fatal("a child of the command went on")
	}
}

func TestRunThatCannotStart(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("none")
	before := tree(t, w.p("root"))
	w.keep(exitUnreached, "run", "bank", "--name", "a", "--", w.p("no-such-program"))
	if len(tree(t, w.p("root"))) != len(before) {
		t.Fatal("something was stored")
	}
}

func TestRunRefusedBeforeItRuns(t *testing.T) { // INV-30
	w := newWorld(t)
	w.set("31d")
	w.chat()
	mark := w.p("ran")
	for _, args := range [][]string{
		{"run", "bank", "--name", "a", "--"},                        // no --covers
		{"run", "bank", "--name", "../a", "--covers", "none", "--"}, // outside
		{"run", "chat", "--name", "a", "--"},                        // rows
		{"run", "bank", "--name", "a", "--covers", "none", "--timeout", "0s", "--"},
		{"run", "bank", "--name", "a", "--covers", "none", "--note", "token=x", "--"},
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
		out, errs := w.keep(exitProblem, append([]string{"run", "bank", "--name", "a", "--", "touch", mark}, args...)...)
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
		w.keep(0, append([]string{"run", "bank", "--name", "a", "--", "true"}, args...)...)
	}
}

func TestRunLoginInTheOutput(t *testing.T) { // INV-30, INV-17
	w := newWorld(t)
	w.set("none")
	mark := w.p("ran")
	before := tree(t, w.p("root/bank"))
	for _, script := range []string{`echo '{"access_token":"s3cr3tvalue99"}'`, `echo ok; echo 'password=s3cr3tvalue99' >&2`} {
		f := w.write("s.sh", "touch "+mark+"\n"+script+"\n")
		out, errs := w.keep(exitProblem, "run", "bank", "--name", "a", "--", "sh", f)
		w.has(errs, "the command did run")
		w.has(errs, "Nothing was stored")
		if strings.Contains(out+errs, "s3cr3tvalue99") {
			t.Fatal("the value was printed")
		}
	}
	if _, err := os.Stat(mark); err != nil {
		t.Fatal("it did not run")
	}
	for p := range tree(t, w.p("root/bank")) {
		if _, ok := before[p]; !ok && !strings.HasSuffix(p, ".lock") {
			t.Fatalf("stored %s", p)
		}
	}
}

func TestWhatAFailedCommandPrintedIsCalledThat(t *testing.T) { // INV-30: whoever cites, reads or lists it is told
	w := newWorld(t)
	w.set("none")
	out, e := w.sh(exitMarked, "bank", "a", "echo half; exit 7")
	ref := strings.TrimSpace(out[strings.Index(out, "keep:"):])
	w.has(e, "exit 7")
	w.has(e, "arrival 1")
	w.has(e, "keep latest '"+ref+"'")
	_, e = w.keep(exitMarked, "run", "bank", "--name", "a", "--", "sh", "-c", "echo half; exit 7") // also without --refs
	w.has(e, "keep latest 'keep:")
	_, e = w.keep(0, "latest", ref)
	w.has(e, "a command that failed: exit 7")
	_, e = w.keep(0, "check", "--refs-in", w.write("r.md", ref))
	w.has(e, "r.md:1: note: printed by a command that failed: exit 7")
	w.has(first(w.keep(0, "check", "--json", "--refs-in", w.p("r.md"))), `"failed_command":true`)
	w.has(first(w.keep(0, "latest", "bank", "a", "--json")), `"exit":7`)
	w.has(first(w.keep(0, "ls", "bank", "--arrivals")), "the command failed: exit 7")
	w.sh(0, "bank", "a", "echo half") // the same bytes from one that did not fail
	if _, e = w.keep(0, "latest", ref); strings.Contains(e, "failed") {
		t.Fatal(e)
	}
}

func TestFailedOutputIsNeverTheBetterOne(t *testing.T) { // INV-30, INV-9
	w := newWorld(t)
	w.set("none")
	w.sh(exitMarked, "bank", "a.txt", `printf "%0200d\n" 7; exit 1`)
	_, e := w.keep(0, "latest", "bank", "a.txt") // nothing better: given, and said
	w.has(e, "printed by a command that failed")
	_, e = w.keep(0, "latest", "bank", "--to", w.p("all"))
	w.has(e, "printed by a command that failed")
	w.keep(0, "put", "bank", w.write("in/a.txt", "good")) // far smaller, and no loss
	w.want(first(w.keep(0, "latest", "bank", "a.txt")), "good")
	w.keep(0, "check")

	w.sh(exitMarked, "bank", "b", "echo accepted; exit 1")
	w.edit("bank", "explained:\n  - {arrival: 3, why: grep found nothing}\n")
	w.sh(exitMarked, "bank", "b", "echo garbage; exit 1")
	w.want(first(w.keep(0, "latest", "bank", "b")), "accepted\n")

	big := w.write("in/big", "pointed at")
	w.keep(0, "put", "bank", "--pointer", "large", big)
	w.sh(exitMarked, "bank", "big", "echo oops; exit 1")
	w.want(first(w.keep(0, "latest", "bank", "big")), "pointed at")

	w.sh(exitMarked, "bank", "c", "echo half; exit 7")
	w.sh(0, "bank", "c", "echo whole")
	_, e = w.keep(1, "diff", "bank", "c")
	w.has(e, "printed by a command that failed: exit 7")
}

func TestRunIsNotRunForNothing(t *testing.T) { // INV-30: what would be refused anyway is refused before
	w := newWorld(t)
	w.set("none")
	w.edit("bank", "void:\n  - {arrival: 9, why: x}\n")
	_, e := w.keep(exitProblem, "run", "bank", "--name", "a", "--", "touch", w.p("ran"))
	w.has(e, "Nothing was run")
	if _, err := os.Stat(w.p("ran")); err == nil {
		t.Fatal("it ran")
	}
}

func TestRunListedWithoutItsCommandLine(t *testing.T) { // INV-15
	w := newWorld(t)
	w.set("none")
	w.keep(0, "run", "bank", "--name", "x", "--", "echo", "/etc/SECRET.pdf")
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
	c := program("run", "bank", "--name", "a", "--", "sh", "-c", "trap 'exit 0' TERM; echo half; touch "+w.p("up")+"; while :; do sleep 0.05; done")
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
