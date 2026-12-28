package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// The gaps of the scan, each in the words of whoever stood before it.

func (w *world) december(d int) { w.clock(fmt.Sprintf("2026-12-%02dT13:05:00-08:00", d)) }

func (w *world) daily(name string, more ...string) {
	w.keep(0, append([]string{"declare", name, "--what", "x", "--who", "x", "--kind", "files", "--every", "1d", "--zone", "America/Los_Angeles"}, more...)...)
}

func (w *world) putDay(source string, d int) {
	w.keep(0, "put", source, "--covers", fmt.Sprintf("2026-12-%02d", d), w.write(fmt.Sprintf("%s-%d.txt", source, d), fmt.Sprint(source, d)))
}

func (w *world) nothing(source string, d int) string {
	out, _ := w.keep(0, "put", source, "--nothing", "--covers", fmt.Sprintf("2026-12-%02d", d))
	return out
}

func TestNothingFillsWhereQuietAllowsIt(t *testing.T) { // INV-32
	w := newWorld(t)
	w.december(1)
	w.daily("bank", "--quiet", "3d")
	w.putDay("bank", 1)
	for d := 2; d <= 4; d++ {
		w.december(d)
		out := w.nothing("bank", d)
		w.has(out, "quiet 3d")
		_, e := w.keep(0, "check", "bank")
		w.has(e, `"nothing" was said for 2026-12-02`)
	}
	if r := w.record("bank", "000002"); !r.Nothing || r.Covers != "2026-12-02" {
		t.Error(r)
	}
	w.december(5)
	w.putDay("bank", 5)
	w.keep(0, "check", "bank")

	// the day nobody said anything about is a hole as ever
	w.december(7)
	w.putDay("bank", 7)
	out, _ := w.keep(1, "check", "bank")
	w.has(out, "no data from 2026-12-05T13:05")
}

// The login of a collector has run out, and it says "nothing" every day.
func TestACollectorThatAlwaysSaysNothing(t *testing.T) { // INV-32
	w := newWorld(t)
	w.december(1)
	w.daily("bank", "--quiet", "3d")
	w.putDay("bank", 1)
	line := ""
	for d := 2; d <= 12; d++ {
		w.december(d)
		out := w.nothing("bank", d)
		if d <= 4 {
			w.keep(0, "check", "bank")
			continue
		}
		w.has(out, "check rings")
		out, _ = w.keep(1, "check", "bank")
		w.has(out, `only "nothing" was said since 2026-12-02 (quiet 3d)`)
		if line != "" && out != line {
			t.Errorf("the same problem is another line: %q, %q", line, out)
		}
		line = out
	}
	var j struct {
		Problems []struct{ Code string }
		Newest   string
	}
	out, _ := w.keep(1, "check", "--json", "bank")
	if err := json.Unmarshal([]byte(out), &j); err != nil || len(j.Problems) != 1 || j.Problems[0].Code != "only-nothing" || !strings.HasPrefix(j.Newest, "2026-12-01") {
		t.Error(err, out)
	}
	// something came at last: what was too long stays a problem, until somebody explains it
	w.december(13)
	w.putDay("bank", 13)
	out, _ = w.keep(1, "check", "bank")
	w.has(out, `only "nothing" was said from 2026-12-02 to 2026-12-12`)
	w.edit("bank", "explained:\n  - {from: 2026-12-02, to: 2026-12-12, why: \"asked the bank\"}\n")
	w.keep(0, "check", "bank")
}

func TestExplainedNothingStartsAnew(t *testing.T) { // INV-32
	w := newWorld(t)
	w.december(1)
	w.daily("bank", "--quiet", "3d")
	w.putDay("bank", 1)
	for d := 2; d <= 6; d++ {
		w.december(d)
		w.nothing("bank", d)
	}
	_, e := w.keep(1, "check", "bank")
	w.has(e, `{from: "2026-12-02", to: "2026-12-06", why: ...}`)
	w.edit("bank", "explained:\n  - {from: 2026-12-02, to: 2026-12-06, why: \"asked the bank\"}\n")
	w.keep(0, "check", "bank")
	for d := 7; d <= 10; d++ {
		w.december(d)
		w.nothing("bank", d)
	}
	out, _ := w.keep(1, "check", "bank")
	w.has(out, "since 2026-12-07")
}

func TestWaysToFoolQuiet(t *testing.T) { // INV-32
	w := newWorld(t)
	for name, say := range map[string]func(source string, d int) []string{
		"weeks": func(s string, d int) []string { return []string{"--nothing", "--covers", "2026-12-02..2026-12-31"} },
		"parts": func(s string, d int) []string {
			return []string{"--nothing", "--covers", fmt.Sprintf("2026-12-%02d", d), "--partial"}
		},
		"failed": func(s string, d int) []string {
			return []string{"--failed", "all", "--covers", fmt.Sprintf("2026-12-%02d", d)}
		},
		"same": func(s string, d int) []string {
			return []string{"--covers", fmt.Sprintf("2026-12-%02d", d), w.p(s + "-1.txt")}
		},
		"noweek": func(s string, d int) []string { return []string{"--nothing", "--covers", "none"} },
		"oneday": func(s string, d int) []string { return []string{"--nothing", "--covers", "2026-12-02"} },
		"undated": func(s string, d int) []string {
			return []string{"--nothing", "--covers", fmt.Sprintf("2026-12-%02d", d)}
		},
	} {
		w.december(1)
		w.daily(name, "--quiet", "3d")
		w.write(name+"-1.txt", name)
		if name == "undated" { // it never had a period
			w.keep(0, "put", name, "--covers", "none", w.p(name+"-1.txt"))
		} else {
			w.putDay(name, 1)
		}
		for d := 2; d <= 9; d++ {
			w.december(d)
			w.keep(0, append([]string{"put", name}, say(name, d)...)...)
		}
		if out, _ := w.keep(1, "check", name); !strings.Contains(out, name+": ") {
			t.Error(name, out)
		}
	}
}

func TestQuietIsDeclaredWithADay(t *testing.T) { // INV-13, INV-32
	w := newWorld(t)
	w.december(1)
	w.daily("bank")
	w.putDay("bank", 1)
	w.december(2)
	out := w.nothing("bank", 2)
	w.has(out, "quiet: 3d")
	w.has(out, "does not show that 2026-12-02 is there")
	if b, _ := os.ReadFile(w.p("root/bank/arrivals/000002/record.json")); strings.Contains(string(b), "nothing") {
		t.Error("a source without quiet has another record than before")
	}
	w.december(3)
	w.putDay("bank", 3)
	w.keep(1, "check", "bank")
	w.rewrite("root/bank/source.yaml", "every: 1d\n", "every: 1d\nquiet: 3d\n")
	out, e := w.keep(1, "check", "bank")
	w.has(out, "quiet went from none to 3d without")
	w.has(e, `{what: quiet, from: "none", to: "3d"`)
	w.has(out, "no data from 2026-12-01T13:05") // what was said before counts no more than it did
	w.edit("bank", "changed:\n  - {what: quiet, from: none, to: 3d, on: 2026-12-02, why: x}\n")
	w.keep(1, "check", "bank")
	w.nothing("bank", 2)
	w.keep(0, "check", "bank")
	w.rewrite("root/bank/source.yaml", "on: 2026-12-02", "on: 2026-12-03") // not allowed yet on that day
	w.keep(1, "check", "bank")
	w.keep(1, "declare", "never", "--what", "x", "--who", "x", "--kind", "files", "--every", "1d", "--quiet", "none")
}

func TestAListThatWasReadEarlier(t *testing.T) {
	w := newWorld(t)
	w.december(3)
	w.papers()
	a := w.write("a.txt", "a")
	w.keep(0, "put", "work", "--saw", w.write("l1", "a.txt\nb.txt\n"), "--taken", "2026-12-03T10:00-08:00", a)
	w.keep(0, "put", "work", "--saw", w.write("l2", "a.txt\n"), "--taken", "2026-12-03T10:05-08:00", "--nothing")
	_, e := w.keep(2, "put", "work", "--saw", w.p("l1"), "--taken", "2026-12-03T10:04-08:00", "--nothing")
	w.has(e, "2026-12-03T10:05-08:00")
	out, _ := w.keep(0, "latest", "work", "--gone")
	w.has(out, "gone\t2026-12-03T10:05-08:00\tb.txt")
}

func TestFirstPutIsOld(t *testing.T) {
	w := newWorld(t)
	w.december(27)
	w.daily("fresh")
	w.keep(0, "put", "fresh", "--covers", "2026-12-25", "--taken", "2026-12-25T10:47-08:00", w.write("a.txt", "a"))
	out, e := w.keep(1, "check", "fresh")
	w.has(out, "nobody looked since")
	w.has(e, "keep put fresh --nothing --covers none")
}

func TestZoneByItsOwnName(t *testing.T) {
	w := newWorld(t)
	w.keep(0, "declare", "mail", "--what", "m", "--who", "x", "--kind", "rows", "--every", "none", "--quiet", "none", "--id", "id", "--time", "ts", "--zone", "America/Los_Angeles")
	for ts, want := range map[string]int{"2026-07-25 17:06:00 PDT": 0, "2026-11-25 17:06:00 PST": 0, "2026-07-25 17:06:00 PST": 3, "2026-11-25 17:06:00 CST": 3, "2026-11-25 17:06:00 GMT": 3,
		"2026-11-01 01:30:00 PDT": 0, "2026-11-01 01:30:00 PST": 0, "2026-03-08 02:30:00 PST": 3} {
		w.keep(want, "put", "mail", "--dry-run", w.write("messages.jsonl", `{"id":"`+ts+`","ts":"`+ts+`"}`+"\n"))
	}
	w.keep(0, "put", "mail", w.write("messages.jsonl", `{"id":"1","ts":"2026-11-01 01:30:00 PST"}`+"\n"))
	out, _ := w.keep(0, "check", "--json", "mail")
	w.has(out, `"newest":"2026-11-01T01:30:00-08:00"`)
}

func TestNameForOneFile(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.mail()
	f := w.write("x/2026.dat", `{"id":"1","n":1`+stamp)
	out, _ := w.keep(0, "put", "work", "--refs", "--under", "k", "--name", "b.txt", f)
	w.has(out, "keep:work/k/b.txt sha256:")
	out, _ = w.keep(0, "put", "mail", "--refs", "--name", "chatA.jsonl", f)
	w.has(out, "keep:mail/chatA#1 sha256:")
	out, _ = w.piped(0, `{"id":"2","n":1`+stamp, "put", "mail", "--refs", "--name", "chatB.jsonl", "-")
	w.has(out, "keep:mail/chatB#2 sha256:")
	for _, bad := range [][]string{{"work", "--name", "b.txt", f, w.write("y.txt", "y")}, {"work", "--name", "b.txt", w.p("x")}, {"mail", "--name", "chatA", f}, {"work", "--name", "../b", f}, {"work", "--name", "b.txt"}} {
		w.keep(2, append([]string{"put"}, bad...)...)
	}
}

func TestCheckSaysWhatWasNeverHandedOver(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", "--saw", w.write("l", "a.txt\nprivate-name.txt\n"), w.write("a.txt", "a"))
	out, e := w.keep(0, "check", "work")
	w.has(e, "never handed over: 1")
	w.has(e, "keep latest work --gone")
	if strings.Contains(out+e, "private-name") {
		t.Error("a name was printed")
	}
	w.keep(0, "put", "work", w.write("private-name.txt", "b"))
	if _, e = w.keep(0, "check", "work"); strings.Contains(e, "never handed over") {
		t.Error(e)
	}
}

func TestCheckSaysWhatToDoWithoutTheFolder(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", w.write("a.txt", "a"))
	if err := os.Rename(w.p("root/work"), w.p("elsewhere")); err != nil {
		t.Fatal(err)
	}
	_, e := w.keep(4, "check", "work")
	w.has(e, "if there is a copy, put it back")
	w.has(e, "take the line work: out of")
}

func TestANewVersionWithoutItsAddress(t *testing.T) {
	w := newWorld(t)
	w.papers()
	w.keep(0, "put", "work", "--note", "from=https://example.org/p", w.write("p.txt", "1"))
	_, e := w.keep(0, "put", "work", w.write("p.txt", "2"))
	w.has(e, "the version before it has a note from, and this one has none: p.txt")
	if _, e = w.keep(0, "put", "work", w.write("p.txt", "3")); strings.Contains(e, "note from") {
		t.Error(e)
	}
	if _, e = w.keep(0, "put", "work", "--note", "from=https://example.org/p", w.write("p.txt", "4")); strings.Contains(e, "note from") {
		t.Error(e)
	}
}

func TestDryRunShowsTheLineAndDoesNotGiveIt(t *testing.T) {
	w := newWorld(t)
	w.papers()
	out, e := w.keep(0, "put", "work", "--dry-run", "--refs", w.write("b.txt", "b"))
	if out != "" {
		t.Errorf("a line that could be pasted: %q", out)
	}
	w.has(e, "keep:work/b.txt sha256:")
	w.has(e, "not stored")
}

func TestDeclareAnswersInJSON(t *testing.T) {
	w := newWorld(t)
	out, _ := w.keep(0, "declare", "zz", "--json", "--what", "x", "--who", "x", "--kind", "files", "--every", "none", "--zone", "UTC")
	var j struct{ Source, Folder, Zone string }
	if err := json.Unmarshal([]byte(out), &j); err != nil || j.Source != "zz" || j.Zone != "UTC" || !strings.HasSuffix(j.Folder, "/zz") {
		t.Error(err, out)
	}
	out, _ = w.keep(0, "--help")
	w.has(out, "KEEP_ROOT")
	w.has(out, "KEEP_SOURCES")
}

func TestDoorAfterTheScan(t *testing.T) { // INV-17
	w := newWorld(t)
	w.strict()
	w.papers()
	made := "Zx9Qw2" + "Er7Ty4Ui8Op"
	for text, want := range map[string]int{
		"ticket=ST-9f2c7a1b" + "4d5e6f70\n":                                                             1,
		`{"service_ticket":"TGT-12-` + made + `-cas"}`:                                                  1,
		"ticket=ST-12345\n":                                                                             0,
		"ticket: ST-123456789\n":                                                                        0,
		`{"ticket":"ABC-12345678"}`:                                                                     0,
		"ticket=2026-04-06-T05-q1-estimated\n":                                                          0,
		"<br/>password = \"" + made + "\"\n":                                                            1,
		"<p>x<br>Pass" + "word: " + made + "<br>\n":                                                     1,
		"<br/>password: see-the-letter\n":                                                               0,
		`{"token":{"region":"` + made + `"}}`:                                                           1,
		`{"token":{"region":"abcdefgh12345678"}}`:                                                       0,
		`{"token":{"address":"0xAb5801a7D398351b8bE11C439e05C5B3259aeC9B"}}`:                            0,
		`{"token":{"text":"Hello2World is a sentence"}}`:                                                0,
		"authorization: not_sent\n":                                                                     0,
		`{"password":"not_sent"}`:                                                                       0,
		`{"token":"1password"}`:                                                                         0,
		`<td>api_key = &quot;sk-your-openai-key&quot;</td>` + "\n":                                      0,
		"  api_key: &quot;sk-your-openai-api-key&quot;\n":                                               0,
		"  api_key: &quot;" + made + "&quot;\n":                                                         1,
		`x --api-key \u003cspan class=\"s\"\u003e` + made + `\u003c/span\u003e` + "\n":                  1,
		`x --api-key \u003cspan class=\"s\"\u003e$API_KEY\u003c/span\u003e` + "\n":                      0,
		`x --api-key \u0026quot;$KEY\u0026quot; or --api-key \u0026quot;` + made + `\u0026quot;` + "\n": 1,
		"password = &quot;ab&lt;" + made + "&quot;\n":                                                   1,
		"password: ab\\nK8x" + made + "\n":                                                              1,
		`{"api_key":"fc-YOUR_API_KEY"}`:                                                                 0,
		"<!doctype html><p>one, token, two</p>\n":                                                       0,
		"name,token,x\n1,2,3\n":                                                                         1,
		`{"password":"1password"}`:                                                                      1,
		`{"token":"example` + made + `"}`:                                                               1,
	} {
		out, e := w.keep(want, "put", "work", "--dry-run", w.write("d.txt", text))
		_ = out
		if strings.Contains(e, made) {
			t.Error("a value was printed")
		}
	}
}
