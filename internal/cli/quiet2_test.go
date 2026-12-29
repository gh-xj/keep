package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The line that check proposes is taken as it is: it must not vouch for days that have not come.
func TestAnExplanationEndsWithTheLastLook(t *testing.T) { // INV-32
	for _, period := range []string{"2026-12", "2026-12-02..2027"} {
		w := newWorld(t)
		w.december(1)
		w.daily("bank", "--quiet", "3d")
		w.putDay("bank", 1)
		say := func(d int) {
			w.december(d)
			w.keep(0, "put", "bank", "--nothing", "--covers", period)
		}
		for d := 2; d <= 5; d++ {
			say(d)
		}
		out, e := w.keep(1, "check", "bank")
		if strings.Contains(out+e, "2027-") || strings.Contains(out+e, "2026-12-3") {
			t.Error("a day that has not come", out, e)
		}
		_, line, _ := strings.Cut(e, "- {from:")
		line, _, _ = strings.Cut(line, "}")
		w.edit("bank", "explained:\n  - {from:"+strings.Replace(line, "...", "asked", 1)+"}\n")
		w.keep(0, "check", "bank")
		for d := 6; d <= 8; d++ {
			say(d)
			w.keep(0, "check", "bank")
		}
		say(10)
		w.keep(1, "check", "bank")
	}
}

// Only what explains the silence from its beginning ends it.
func TestAnotherExplanationDoesNotEndTheSilence(t *testing.T) { // INV-32
	w := newWorld(t)
	w.december(1)
	w.daily("bank", "--quiet", "3d")
	w.putDay("bank", 1)
	for _, d := range []int{2, 3, 4, 6, 7, 8} {
		w.december(d)
		w.nothing("bank", d)
	}
	out, _ := w.keep(1, "check", "bank")
	w.has(out, "since 2026-12-02")
	for _, day := range []string{"{from: 2026-12-05, to: 2026-12-05, why: laptop was off}", "{from: 2026-12-07, to: 2026-12-07, why: a holiday}"} {
		was, err := os.ReadFile(w.p("root/bank/source.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		w.edit("bank", "explained:\n  - "+day+"\n")
		out, _ = w.keep(1, "check", "bank")
		w.has(out, `only "nothing" was said since 2026-12-02`)
		w.write("root/bank/source.yaml", string(was))
	}
	w.edit("bank", "explained:\n  - {from: 2026-12-02, to: 2026-12-08, why: asked}\n")
	w.keep(0, "check", "bank")
	w.december(9)
	if out := w.nothing("bank", 9); strings.Contains(out, "check rings") {
		t.Error(out)
	}
	w.keep(0, "check", "bank")
}

func TestLessQuietSaysHowTheOldDaysStay(t *testing.T) { // INV-32
	w := newWorld(t)
	w.december(1)
	w.daily("bank", "--quiet", "10d")
	w.putDay("bank", 1)
	for d := 2; d <= 7; d++ {
		w.december(d)
		w.nothing("bank", d)
	}
	w.december(8)
	w.putDay("bank", 8)
	w.keep(0, "check", "bank")
	w.rewrite("root/bank/source.yaml", "quiet: 10d", "quiet: 3d")
	_, e := w.keep(1, "check", "bank")
	w.has(e, "- {what: quiet, from: ..., to: 3d, on: ..., why: \"...\"}")
	w.edit("bank", "changed:\n  - {what: quiet, from: 10d, to: 3d, on: 2026-12-08, why: too long}\n")
	w.keep(0, "check", "bank")
}

func TestOutputOfAFailedCommandIsNoAnswer(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	tok := w.write("in/tok", "said\n")
	out, _ := w.unstored("work", "--json", "--name", "q.txt", "--", "sh", "-c", "cat "+tok+"; exit 5")
	dir := sayRan(t, out).Output
	if err := os.WriteFile(dir+"/0/q.txt", []byte("cut\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, e := w.keep(1, "put", "work", dir+"/0/q.txt")
	w.has(e, "failed (exit 5)")
	w.keep(0, "put", "work", "--under", "failed", dir+"/0/q.txt")
}

func TestAKnownTokenInACommandOrANote(t *testing.T) { // INV-21
	w := newWorld(t)
	w.papers()
	f := w.write("in/a.txt", "a\n")
	for n, tok := range known() {
		if strings.ContainsAny(tok, " =:") {
			continue
		}
		for _, args := range [][]string{{"add", "--source", "work", ".", "--name", "a.txt", "--", "printf", "ok%.0s", tok}, {"put", "work", "--note", "command=get " + tok, f}, {"put", "work", "--note", "command=curl -H 'Authorization: Bearer " + tok + "'", f}} {
			if out, e := w.keep(1, args...); strings.Contains(out+e, tok) {
				t.Error(n, "was printed")
			}
		}
	}
	w.keep(0, "put", "work", "--note", "command=get https://example.org/a?b=c", f)
}

func TestMustSayWholeNumbers(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	for i, x := range [][2]string{{"1e10 rows", "10 rows"}, {"1e-10 rows", "10 rows"}, {"1E+6", "1"}, {"rows 1e-6", "rows 1"}, {"1’000 rows", "000 rows"}, {"1\u00a0000 rows", "000 rows"}, {"rows 1\u202f000", "rows 1"}, {"0x10 rows", "10 rows"}, {"-5 rows", "5 rows"}, {".5 rows", "5 rows"}, {"\"-5\"", "5"}, {"|-5|", "5"}, {"−5 rows", "5 rows"}, {"0b10 rows", "10 rows"}, {"0xAB10 rows", "10 rows"}} {
		w.keep(3, "add", "--source", "work", ".", "--name", fmt.Sprintf("a%d.txt", i), "--must-say", x[1], "--", "printf", "%s\n", x[0])
	}
	for i, x := range [][2]string{{"range 3-5 rows", "5 rows"}, {"type10 rows", "10 rows"}, {"’5 rows’", "5 rows"}, {"the 5 end", "5"}} {
		w.keep(0, "add", "--source", "work", ".", "--name", fmt.Sprintf("b%d.txt", i), "--must-say", x[1], "--", "printf", "%s\n", x[0])
	}
}
