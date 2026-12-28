package cli

import (
	"os"
	"strings"
	"testing"
)

// INV-17: one listed field can be let through, by name, with a reason, for one hand-over, on record.
func TestNotALogin(t *testing.T) {
	const value, why = "made-up-value-1234", "the number of a page, not a login"
	w := newWorld(t)
	w.strict()
	w.set("none")
	put := func(want int, file string, more ...string) (string, string) {
		t.Helper()
		out, e := w.keep(want, append([]string{"put", "bank", "--covers", "none", file}, more...)...)
		if strings.Contains(out+e, value) {
			t.Fatalf("the value was printed:\n%s%s", out, e)
		}
		return out, e
	}
	text := w.write("in/a.txt", "token="+value+"\n")

	_, e := put(1, text)
	w.has(e, "--not-a-login 'token=WHY'")
	w.has(e, "no login")

	for _, bad := range []string{"token", "token=", "token= ", "=why", "colour=why", "cookie file=why"} {
		put(2, text, "--not-a-login", bad)
	}
	_, e = w.keep(2, "put", "bank", "--covers", "none", text, "--not-a-login", "token=it is only "+value) // or the reason would write it down
	if strings.Contains(e, value) {
		t.Fatal(e)
	}
	table := w.write("in/t.csv", "id,token\n1,"+value+"\n")
	put(2, table, "--not-a-login", "token="+value+" is a page")
	put(2, w.write("in/t2.csv", "id,token\n1,correcthorsebattery\n"), "--not-a-login", "token=correcthorsebattery is a page")
	put(2, w.write("in/colon.txt", "token=ab12c3:d4e5f6\n"), "--not-a-login", "token=ab12c3:d4e5f6 is a page")
	put(2, w.write("in/k.txt", "Cookie: session="+value+"\n"), "--not-a-login", "cookie="+value+" is made up")
	put(2, w.write("in/tp.txt", "token=other-value-77\npassword="+value+"\n"), "--not-a-login", "token=like "+value, "--not-a-login", "password="+why)
	put(1, text, "--not-a-login", "password="+why) // another name lets nothing through

	// what else is in the same file is still looked at, in every form that is read
	for name, body := range map[string]string{
		"text":  "token=" + value + "\npassword=" + value + "\n",
		"json":  `{"token":"` + value + `","password":"` + value + `"}`,
		"lines": `{"token":"` + value + `"}` + "\n" + `{"password":"` + value + `"}` + "\n",
		"pairs": `[{"name":"token","value":"` + value + `"},{"name":"password","value":"` + value + `"}]`,
		"table": "id,token,password\n1,a,b\n",
	} {
		_, e := put(1, w.write("two/"+name, body), "--not-a-login", "token="+why)
		w.has(e, `"password"`)
	}

	// a browser cookie file, or a jar of them, is never let through
	for name, body := range map[string]string{
		"cookies.txt":  "# Netscape HTTP Cookie File\ncookie=" + value + "\n",
		"cookies.json": `{"cookies":[{"name":"sid","value":"` + madeUp + `"}]}`,
	} {
		_, e := put(1, w.write("jar/"+name, body), "--not-a-login", "cookie="+why, "--not-a-login", "cookies="+why)
		if strings.Contains(e, "--not-a-login") {
			t.Fatalf("offered for a cookie file:\n%s", e)
		}
	}

	out, e := put(0, text, "--not-a-login", "To-Ken="+why)
	w.has(out+e, "let through as no login: To-Ken")
	record, err := os.ReadFile(w.p("root/bank/arrivals/000001/record.json"))
	if err != nil {
		t.Fatal(err)
	}
	w.has(string(record), `"not_a_login"`)
	w.has(string(record), why)
	if strings.Contains(string(record), value) {
		t.Fatalf("the value was written down: %s", record)
	}

	const note = `note: arrival 1: the field "To-Ken" was let through as no login`
	for range 2 { // at every check, and never a problem
		out, e = w.keep(0, "check", "bank")
		w.has(e, note)
		w.has(out, "bank: ok")
	}
	out, _ = w.keep(0, "check", "--json", "bank")
	w.has(out, strings.ReplaceAll(note, `"`, `\"`))
	w.has(out, `"problems":[]`)

	put(1, text) // the next hand-over is refused again

	// a switch that let nothing through is said, and not written down
	_, e = put(0, w.write("in/b.txt", "nothing here\n"), "--not-a-login", "token="+why)
	w.has(e, "nothing was let through for: token")
	record, _ = os.ReadFile(w.p("root/bank/arrivals/000002/record.json"))
	if strings.Contains(string(record), "not_a_login") {
		t.Fatalf("written down though unused: %s", record)
	}

	out, e = put(0, w.write("in/c.txt", "secret="+value+"\n"), "--json", "--not-a-login", "secret="+why)
	w.has(out, `"not_a_login":["secret"]`)
}
