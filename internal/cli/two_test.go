package cli

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

const (
	upper = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digit = "0123456789"
)

// made gives a token that no scanner can find in this file.
func made(prefix string, n int, from string) string {
	b, x := []byte(prefix), uint32(len(prefix)*7919+n)
	for range n {
		x = x*1664525 + 1013904223
		b = append(b, from[int(x>>16)%len(from)])
	}
	return string(b)
}

var anyChar = upper + strings.ToLower(upper) + digit

func known() map[string]string {
	jwt := made("eyJ", 20, anyChar) + "." + made("eyJ", 40, anyChar) + "." + made("", 43, anyChar)
	return map[string]string{
		"github": made("gh"+"p_", 36, anyChar), "github2": made("github"+"_pat_", 22, anyChar) + "_" + made("", 59, anyChar), "gitlab": made("gl"+"pat-", 20, anyChar),
		"anthropic": made("sk-"+"ant-", 60, anyChar), "openai": made("s"+"k-", 48, anyChar), "openai2": made("sk"+"-proj-", 60, anyChar), "slack": made("xo"+"xb-", 40, anyChar),
		"aws": made("AK"+"IA", 16, upper+"234567"), "stripe": made("sk"+"_live_", 24, anyChar), "npm": made("np"+"m_", 36, anyChar), "hf": made("h"+"f_", 34, anyChar),
		"bearer": "Authorization: Bearer " + jwt, "jwt": "access_token=" + jwt, "google": `{"placesApiKey":"` + made("AI"+"za", 35, anyChar) + `"}`,
	}
}

func TestALoginBeyondDoubtIsRefused(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	b64 := made("", 64, anyChar)
	refused := map[string]string{
		"cookie":  "Cookie: a=1; sid=" + made("", 32, anyChar),
		"har":     `{"headers":[{"name":"Cookie","value":"sid=` + made("", 32, anyChar) + `"}]}`,
		"x-api":   "x-api-key: " + made("", 32, anyChar),
		"basic":   "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("me:"+made("", 12, anyChar))),
		"pem":     "-----BEGIN RSA PRIV" + "ATE KEY-----\n" + b64 + "\n",
		"pemhead": "-----BEGIN RSA PRIV" + "ATE KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: x\n\n" + b64 + "\n",
		"pemjson": `{"a":"-----BEGIN PRIV` + `ATE KEY-----\n` + b64 + `\n"}`,
		"pemcode": "KEY = '''-----BEGIN PRIV" + "ATE KEY-----\n" + b64 + "\n",
		"gitcred": "https://me:" + made("", 20, anyChar) + "@example.org\n",
		"curl":    "$ curl -u me:" + made("", 20, anyChar) + " https://example.org\n",
	}
	for n, tok := range known() {
		refused[n] = tok
		if !strings.ContainsAny(tok, " =:") {
			refused[n] = "x\napi_key = " + tok + "\n"
			refused[n+" of a service"] = "x\nexport SOME_" + strings.ToUpper(n) + "_TOKEN='" + tok + "'\n"
			refused[n+" in JSON"] = `{"a":{"access_token":"` + tok + `"}}`
		}
	}
	for n, text := range refused {
		out, e := w.keep(1, "put", "work", w.write("in/x.txt", text))
		if !strings.Contains(e, "holds a login credential") || strings.Contains(out+e, b64) {
			t.Error(n, e)
		}
	}
	if left, _ := os.ReadDir(w.p("root/work/arrivals")); len(left) > 0 {
		t.Error("something was stored")
	}
}

// One old line must not keep a mailbox, a chat or a page out; 0.5.3 took them without a word.
func TestAKnownTokenInATextIsSaid(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	for n, tok := range known() {
		if strings.ContainsAny(tok, " =:") {
			continue
		}
		for i, text := range []string{"take this one: " + tok + ", it is mine\n", `{"text":"line\n` + tok + `\nnext"}`, "https://example.org/?a=1&t%3D" + tok + "&b=2\n",
			`<!doctype html><p>` + tok + `</p>`, `{"h":"\u003cp\u003e` + tok + `\u003c/p\u003e"}`} {
			out, e := w.keep(0, "put", "work", "--dry-run", w.write("in/x.txt", text))
			if !strings.Contains(e, "WARNING") || strings.Contains(out+e, tok) {
				t.Error(n, i, e)
			}
		}
	}
	w.rewrite("root/work/source.yaml", "logins: sure", "logins: strict")
	w.keep(1, "put", "work", "--dry-run", w.write("in/x.txt", "take this one: "+known()["slack"]+"\n"))
}

func TestWhatIsNoLoginBeyondDoubtIsStored(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	for n, text := range map[string]string{
		"placeholder":  "gh" + "p_" + strings.Repeat("x", 36) + "\nsk" + "-your-openai-api-key-goes-in-this-place-here\n",
		"counting":     "gh" + "p_1234567890abcdefghijklmnopqrstuvwxyz\n",
		"example":      "AK" + "IAIOSFODNN7" + "EXAMPLE\n",
		"slug":         "/articles/new-task-force-on-risk-and-how-they-come-around-2026-f50303ac\nsk-learn-and-many-more-words-that-make-a-long-name-2026\n",
		"page key":     "<script>var k='" + made("AI"+"za", 35, anyChar) + "'</script>",
		"empty pem":    "-----BEGIN PRIV" + "ATE KEY-----\n...\n-----END PRIV" + "ATE KEY-----\n",
		"doc header":   "Authorization: Bearer abc123def456\n",
		"cookie words": "Cookie: theme=dark; lang=en-US-2026-edition-1\n",
	} {
		if _, e := w.keep(0, "put", "work", w.write("in/"+strings.ReplaceAll(n, " ", "")+".txt", text)); strings.Contains(e, "refused") {
			t.Error(n, e)
		}
	}
}

func TestNamedLikeALoginIsStoredWithAWarning(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	f := w.write("in/conf.txt", "# x\napi_key = "+madeUp+"\npass"+"word: "+madeUp+"\n")
	_, e := w.keep(0, "put", "work", "--dry-run", f)
	w.has(e, "WARNING: this would be stored")
	out, e := w.keep(0, "put", "work", "--refs", f)
	w.has(e, "WARNING: stored as arrival 1, and it may hold a login: the field api_key, password in conf.txt")
	if strings.Contains(out+e, madeUp) || len(strings.Split(strings.TrimSpace(out), "\n")) != 1 {
		t.Error("the value was printed, or something else than the line", out, e)
	}
	if r := w.record("work", "000001"); strings.Join(r.MayHold, " ") != "api_key password" {
		t.Error(r.MayHold)
	}
	out, _ = w.keep(0, "put", "work", "--json", w.write("in/two.txt", "to"+"ken="+madeUp+"2\n"))
	w.has(out, `"may_hold_login":["token"]`)
	_, e = w.keep(0, "check", "work")
	w.has(e, "named like a login, and stored: arrivals: 2; fields: api_key, password, token.")
	out, _ = w.keep(0, "ls", "work", "--arrivals")
	w.has(out, "may hold a login: api_key, password")
	out, _ = w.keep(0, "ls", "work", "--arrivals", "--json")
	w.has(out, `"may_hold_login":["token"]`)

	// somebody said that it is none: on record, and no warning
	_, e = w.keep(0, "put", "work", "--not-a-login", "secret=the number of a page", w.write("in/three.txt", "secr"+"et="+madeUp+"3\n"))
	w.has(e, "let through as no login: secret")
	if strings.Contains(e, "WARNING") {
		t.Error(e)
	}

	// taken out by hand, as SECURITY.md says
	w.edit("work", "void:\n  - {arrival: 1, why: a login}\n")
	if err := os.RemoveAll(w.p("root/work/arrivals/000001/files")); err != nil {
		t.Fatal(err)
	}
	_, e = w.keep(0, "check", "work")
	w.has(e, "arrivals: 1; fields: token.")
	w.keep(0, "latest", "work", "two.txt")
}

func TestASourceCanBeStrict(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	f := w.write("in/conf.txt", "api_key = "+madeUp+"\n")
	w.rewrite("root/work/source.yaml", "logins: sure", "logins: strict")
	_, e := w.keep(1, "put", "work", "--dry-run", f)
	w.has(e, "logins: strict")
	w.keep(1, "put", "work", f)
	w.keep(0, "put", "work", "--not-a-login", "api_key=made up", f)
	w.rewrite("root/work/source.yaml", "logins: strict", "logins: loose")
	w.keep(4, "check", "work")
}

func TestRunHasTheSameTwoAnswers(t *testing.T) { // INV-30
	w := newWorld(t)
	w.papers()
	maybe, sure := w.write("in/maybe.txt", "api_key = "+madeUp+"\n"), w.write("in/sure.txt", "GITHUB_TOKEN="+known()["github"]+"\n")
	out, e := w.keep(0, "run", "work", "--refs", "--name", "a.txt", "--", "cat", maybe)
	w.has(e, "WARNING: stored as arrival 1, and it may hold a login: the field api_key in a.txt")
	w.has(out, "keep:work/a.txt sha256:")
	out, e = w.keep(1, "run", "work", "--json", "--name", "b.txt", "--", "cat", sure)
	if strings.Contains(out+e, known()["github"]) || sayRan(t, out).Output == "" {
		t.Error(out)
	}
	script := w.write("in/x.sh", "api_key="+madeUp+"\necho done\n")
	_, e = w.keep(0, "run", "work", "--name", "c.txt", "--", "sh", script)
	w.has(e, "may hold a login: the field api_key in c.txt.script/x.sh")
	w.keep(1, "run", "work", "--name", "d.txt", "--", "sh", w.write("in/y.sh", "SLACK_TOKEN="+known()["slack"]+"\necho done\n"))
	w.keep(1, "run", "work", "--name", "e.txt", "--", "echo", "--pass"+"word="+madeUp)
}

// A chat is handed over again every day. One message with a token in it must not keep all the others out.
func TestATokenInAChat(t *testing.T) { // INV-17
	w := newWorld(t)
	w.mail()
	tok := known()["openai"]
	row := `{"id":"1","n":1,"text":"take this: ` + tok + ` ok"` + strings.TrimPrefix(stamp, `"`)
	out, e := w.keep(0, "put", "mail", w.write("ann.jsonl", row))
	w.has(e, "WARNING: stored as arrival 1, and it may hold a login: the field api key in ann.jsonl")
	if strings.Contains(out+e, tok) {
		t.Error("the value was printed")
	}
	_, e = w.keep(0, "check", "mail")
	w.has(e, "fields: api key")
	for _, bad := range []string{`{"id":"2","private_key":"-----BEGIN PRIV` + `ATE KEY-----\n` + made("", 64, anyChar) + `","n":1`, `{"id":"2","access_token":"` + tok + `","n":1`} {
		w.keep(1, "put", "mail", w.write("bob.jsonl", bad+stamp))
	}
	w.rewrite("root/mail/source.yaml", "logins: sure", "logins: strict")
	w.keep(1, "put", "mail", w.p("ann.jsonl"))
}

func TestAJarHasCookiesInIt(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	sid := made("", 32, anyChar)
	for text, want := range map[string]int{
		`{"cookies":[{"name":"sid","value":"` + sid + `","domain":"x"}]}`:                   1,
		`{"a":{"cookies":{"sid":"` + sid + `"}}}`:                                           1,
		`{"Cookies":{"type":"structure","members":{"Forward":{"shape":"ItemSelection2"}}}}`: 0,
		`{"cookies":[{"n":1}]}`: 0,
		`<p>curl -u \u0026quot;$SID12345:$AUTH_TOKEN_12345\u0026quot; http://localhost</p>`: 0,
		`<p>curl -u &quot;me:` + sid + `&quot; http://localhost</p>`:                        1,
	} {
		if _, e := w.keep(want, "put", "work", "--dry-run", w.write("in/x.txt", text+"\n")); strings.Contains(e, sid) {
			t.Error("the value was printed")
		}
	}
	w.keep(1, "put", "work", "--not-a-login", "cookies=none", w.write("in/x.txt", `{"cookies":[{"name":"sid","value":"`+sid+`"}]}`))
}
