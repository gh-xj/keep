package cli

import (
	"os"
	"strings"
	"testing"
	"time"
)

// dated writes a file that was last changed on that day.
func (w *world) dated(name, text, day string) string {
	w.Helper()
	p := w.write(name, text)
	at, err := time.Parse(time.RFC3339, day+"T12:00:00Z")
	if err != nil {
		w.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		w.Fatal(err)
	}
	return p
}

func TestADayThatNobodyLookedAtSaysSo(t *testing.T) { // INV-38
	w := newWorld(t)
	w.papers()
	a, b := w.dated("in/a.txt", "a\n", "2026-03-01"), w.dated("in/b.txt", "b\n", "2026-05-02")
	for _, dry := range []bool{true, false} {
		args := []string{"put", "work", a, b, "--taken", "file"}
		if dry {
			args = append(args, "--dry-run")
		}
		_, e := w.keep(0, args...)
		w.says(e, "2026-03-01", "2026-05-02", "each file by its own time", "nobody said when")
	}
	w.keep(0, "put", "work", w.dated("in/c.txt", "c\n", "2026-05-03"), "--taken", "2026-05-03")
	w.keep(0, "put", "work", w.write("in/d.txt", "d\n"))
	j, _ := w.keep(0, "put", "work", a, "--under", "again", "--taken", "file", "--json")
	w.has(j, `"taken_from":"file"`)

	out, _ := w.keep(0, "latest", "work", "a.txt", "--json")
	w.says(out, `"taken":"2026-03-01T`, `"taken_from":"file"`)
	out, _ = w.keep(0, "latest", "work", "b.txt", "--json")
	w.says(out, `"taken":"2026-05-02T`, `"taken_from":"file"`)
	for _, sure := range []string{"c.txt", "d.txt"} {
		out, e := w.keep(0, "latest", "work", sure, "--json")
		if strings.Contains(out+e, "taken_from") {
			t.Error(out + e)
		}
		if _, e = w.keep(0, "latest", "work", sure); strings.Contains(e, "nobody said when") {
			t.Error(e)
		}
	}
	_, e := w.keep(0, "latest", "work")
	w.says(e, "3 of them", "nobody said when")
	_, e = w.keep(0, "latest", "work", "a.txt")
	w.says(e, "2026-03-01", "nobody said when")
	out, _ = w.keep(0, "ls", "work", "--arrivals", "--json")
	w.has(out, `"taken_from":"file"`)
	out, _ = w.keep(0, "ls", "work", "--arrivals")
	w.has(out, "by the time of its files")
}

func TestADayOfAnOldRecordIsDoubted(t *testing.T) { // INV-38
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.dated("in/a.txt", "a\n", "2026-03-01"), w.dated("in/b.txt", "b\n", "2026-05-02"), "--taken", "2026-05-02T12:00:00Z")
	// a keep before 0.6.2 wrote the same record for --taken file
	out, _ := w.keep(0, "latest", "work", "a.txt", "--json")
	w.says(out, `"taken":"2026-05-02T`, `"taken_from":"perhaps file"`)
	_, e := w.keep(0, "latest", "work")
	w.says(e, "2 of them", "perhaps")
	out, _ = w.keep(0, "ls", "work", "--arrivals")
	w.has(out, "perhaps by the time of its files")
}

func TestVersionsGoByTheTimeOfEachFile(t *testing.T) { // INV-38
	for _, newFirst := range []bool{true, false} {
		w := newWorld(t)
		w.papers()
		one := []string{"put", "work", w.dated("one/a.txt", "january\n", "2026-01-01"), w.dated("one/z.txt", "z\n", "2026-12-20"), "--taken", "file"}
		two := []string{"put", "work", w.dated("two/a.txt", "june\n", "2026-06-01"), "--taken", "file"}
		if newFirst {
			one, two = two, one
		}
		w.keep(0, one...)
		w.keep(0, two...)
		w.want(first(w.keep(0, "latest", "work", "a.txt")), "june\n")
		out, _ := w.keep(1, "diff", "work", "a.txt")
		w.says(out, "-january", "+june")
		w.keep(0, "check")
	}
}

func TestOneDayForAllHasToBeOneDay(t *testing.T) { // INV-38
	w := newWorld(t)
	w.papers()
	w.chat()
	x, y := w.dated("in/x.jsonl", `{"id":"1","ts":"2026-03-01T10:00:00Z"}`+"\n", "2026-03-01"), w.dated("in/y.jsonl", `{"id":"2","ts":"2026-04-01T10:00:00Z"}`+"\n", "2026-04-02")
	_, e := w.keep(2, "put", "chat", x, y, "--taken", "file")
	w.says(e, "2026-03-01", "2026-04-02", "by themselves", "Nothing was stored")
	_, e = w.keep(2, "put", "work", w.dated("in/p.txt", "p\n", "2026-03-01"), "-", "--name", "q.txt", "--taken", "file")
	w.has(e, "standard input")
}

func (w *world) says(text string, wants ...string) {
	w.Helper()
	for _, x := range wants {
		w.has(text, x)
	}
}
