package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// YAML has 000012 for 10, and "000012" for no number. In a rule an arrival goes by its number as it is written, like its folder.
func TestTheNumberOfAnArrivalIsReadAsItIsWritten(t *testing.T) { // INV-10
	w := newWorld(t)
	w.papers()
	short := "a line of it\n"
	long := strings.Repeat(short, 50)
	for n := 5; n <= 12; n++ { // the arrivals 1 to 8
		w.keep(0, "put", "work", w.write(fmt.Sprintf("in/back%d.txt", n), long+fmt.Sprintln(n)))
	}
	for n := 9; n <= 12; n++ { // these are marked, for one of their files came back small
		w.keep(3, "put", "work", w.write(fmt.Sprintf("in/back%d.txt", n), short), w.write(fmt.Sprintf("in/only%d.txt", n), fmt.Sprintln("only", n)))
	}
	b, err := os.ReadFile(w.p("root/work/source.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	rules := string(b)
	for _, key := range []string{"void", "explained"} {
		for written, it := range map[string]int{"000012": 12, `"000012"`: 12, "'000012'": 12, "12": 12, `"12"`: 12, "0012": 12, "000009": 9, `"000009"`: 9, "9": 9, "000010": 10, "000011": 11} {
			t.Run(key+" "+written, func(t *testing.T) {
				w := &world{T: t, dir: w.dir}
				w.write("root/work/source.yaml", rules+key+":\n  - {arrival: "+written+", why: a test}\n")
				out, hints := w.keep(1, "check", "work")
				for n := 9; n <= 12; n++ {
					if marked := strings.Contains(out, fmt.Sprintf("work: arrival %d is marked", n)); marked == (n == it) {
						t.Errorf("check: arrival %d is marked: %v", n, marked)
					}
					if line := fmt.Sprintf("- {arrival: %d, why: \"...\"}", n); strings.Contains(hints, line) == (n == it) { // the line that check gives is as ever
						t.Errorf("check: %q in\n%s", line, hints)
					}
					var o, e strings.Builder
					code := Execute([]string{"latest", "work", fmt.Sprintf("only%d.txt", n)}, &o, &e)
					if void := strings.Contains(e.String(), fmt.Sprintf("; arrival %d has it, which source.yaml calls void: a test", n)); void != (key == "void" && n == it) || void != (code == 4) {
						t.Errorf("latest: only%d.txt: exit %d: %s%s", n, code, &o, &e)
					}
					back, _ := w.keep(0, "latest", "work", fmt.Sprintf("back%d.txt", n))
					if accepted := back == short; accepted != (key == "explained" && n == it) {
						t.Errorf("latest: back%d.txt has %d bytes", n, len(back))
					}
				}
			})
		}
		for _, written := range []string{"0o14", "0x0c", "0b1100", "12.0", "1_2", "-12", "+12", "1e1", "12th", `"12 "`, `""`, "[12]", "[9, 10]", "{is: 12}", "true", "2026-12-12", "99999999999999999999"} {
			t.Run(key+" no "+written, func(t *testing.T) {
				w := &world{T: t, dir: w.dir}
				w.write("root/work/source.yaml", rules+key+":\n  - {arrival: "+written+", why: a test}\n")
				say := fmt.Sprintf("source.yaml: line %d: that is no number of an arrival; write its digits alone, such as 12 or 000012", strings.Count(rules, "\n")+2)
				if strings.Trim(written, "0123456789") == "" { // it is digits alone, so the sentence says what is wrong with it
					say = fmt.Sprintf("source.yaml: line %d: no arrival has a number that large", strings.Count(rules, "\n")+2)
				}
				out, _ := w.keep(4, "check", "work")
				w.has(out, say)
				_, e := w.keep(4, "latest", "work", "only9.txt")
				w.has(e, say)
			})
		}
	}

	w.project("house", "", "main", "a") // and in a project
	w.keep(0, "put", w.p("in/only9.txt"), "--under", "house:W-1")
	there, _ := filepath.Glob(w.p("house/.keep/arrivals/*"))
	n := filepath.Base(there[0])
	for _, written := range []string{n, "0" + n, `"` + n + `"`, `"00` + n + `"`} {
		b, err := os.ReadFile(w.p("house/.keep/config.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		w.rule("house", "void: [{arrival: "+written+", why: a test}]")
		_, e := w.keep(4, "latest", "house", "W-1/only9.txt")
		w.has(e, "; arrival "+n+" has it, which config.yaml calls void: a test")
		w.write("house/.keep/config.yaml", string(b))
		w.keep(0, "latest", "house", "W-1/only9.txt")
	}
	// The number of the computer with six zeros is no arrival: each computer counts from 1. A line for it passed as fine.
	none := n[:4] + "000000"
	w.rule("house", "void: [{arrival: "+none+", why: a test}]")
	out, _ := w.keep(1, "check", "house")
	w.has(out, "house: config.yaml has a line for arrival "+none+", which does not exist")
	_, e := w.keep(1, "put", w.write("in/more.txt", "more\n"), "--under", "house:W-1")
	w.has(e, "config.yaml has a line for arrival "+none+", which does not exist yet; correct it first. Nothing was stored.")
}

func TestSinceTakesTheNumberAsItIsWritten(t *testing.T) { // INV-10: the same number behind a flag
	w := newWorld(t)
	w.papers()
	for n := 1; n <= 12; n++ {
		w.keep(0, "put", "work", w.write(fmt.Sprintf("in/n%d.txt", n), fmt.Sprintln(n)))
	}
	for written, want := range map[string]string{"10": "n11.txt\nn12.txt\n", "000010": "n11.txt\nn12.txt\n", "000009": "n10.txt\nn11.txt\nn12.txt\n", "000012": ""} {
		out, e := w.keep(0, "latest", "work", "--since", written)
		if out != want {
			t.Errorf("--since %s: %q", written, out)
		}
		w.has(e, "work: after arrival "+strings.TrimLeft(written, "0")+", up to arrival 12\n")
	}
	for _, written := range []string{"0o12", "0xa", "1_0", "10.0", "=-10", "=+10", "="} {
		args := []string{"latest", "work", "--since", written}
		if strings.HasPrefix(written, "=") {
			args = []string{"latest", "work", "--since" + written}
		}
		_, e := w.keep(2, args...)
		w.has(e, "--since: that is no number of an arrival; write its digits alone, such as 12 or 000012")
	}
}
