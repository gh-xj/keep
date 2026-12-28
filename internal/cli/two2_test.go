package cli

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

// Each of these is a login in the form in which a browser or a tool hands it out.
func TestLoginsAsTheyAreExported(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	v, k40 := made("", 32, anyChar), made("", 40, anyChar)
	b64 := base64.StdEncoding.EncodeToString([]byte("me:" + v))
	for n, text := range map[string]string{
		"extension":     `[{"domain":".example.org","httpOnly":true,"name":"sid","path":"/","value":"` + v + `"}]`,
		"value first":   `[{"value":"` + v + `","name":"sid","httpOnly":false,"path":"/","sameSite":"lax","domain":".example.org"}]`,
		"firefox":       `[{"Host raw":"https://.example.org/","Name raw":"sid","Path raw":"/","Content raw":"` + v + `","HTTP only raw":"true"}]`,
		"netscape late": "\n# my cookies\n.example.org\tTRUE\t/\tTRUE\t0\tsid\t" + v + "\n",
		"netscape http": "#HttpOnly_.example.org\tTRUE\t/\tTRUE\t1800000000\tsid\t" + v + "\n",
		"copied curl":   "curl 'https://example.org/a' \\\n  -H 'accept: */*' \\\n  -H 'authorization: Bearer " + v + "' \\\n  --compressed\n",
		"curl cookie":   "curl 'https://example.org/a' -b 'theme=dark; sid=" + v + "'\n",
		"curl header":   "x\ncurl --header \"Cookie: sid=" + v + "\" https://example.org\n",
		"docker":        `{"auths":{"example.org":{"auth":"` + b64 + `"}}}`,
		"npmrc":         "//registry.example.org/:_authToken=" + known()["npm"] + "\n",
		"npmrc old":     "_auth=" + b64 + "\n",
		"kube":          "    client-key-data: LS0tLS1CRUdJTi" + made("", 60, anyChar) + "\n",
		"aws":           "[default]\naws_secret_access_key = " + k40 + "\n",
		"aws json":      `{"Credentials":{"SecretAccessKey":"` + k40 + `"}}`,
		"aws id":        "aws_access_key_id = " + known()["aws"] + "\n",
		"pair":          `{"env":[{"name":"GITHUB_TOKEN","value":"` + known()["github"] + `"}]}`,
		"mark first":    "\ufeffGITHUB_TOKEN=" + known()["github"] + "\n",
	} {
		out, e := w.keep(1, "put", "work", w.write("in/x.txt", text))
		if strings.Contains(out+e, v) || !strings.Contains(e, "holds a login") {
			t.Error(n, e)
		}
	}
	_, e := w.keep(0, "put", "work", "--dry-run", w.write("in/x.txt", "DATABASE_URL=postgres://app:"+v+"@db.example.org/x\n"))
	w.has(e, "WARNING")
	w.keep(1, "run", "work", "--name", "o.txt", "--", "sh", w.write("in/s.sh", "true curl -H \"Authorization: Bearer "+v+"\" x\n"))
}

func TestPlaceholdersAreNotRefused(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	hash := "sha512-" + base64.StdEncoding.EncodeToString([]byte(made("", 64, anyChar)))
	texts := []string{
		`{"dependencies":{"cookie":{"version":"0.4.1","resolved":"https://registry.example.org/cookie/-/cookie-0.4.1.tgz","integrity":"` + hash + `"}}}`,
		`{"cookies":[{"name":"policy","value":"expires2years"}]}`,
		"Feature,Public key,Private key\nspeed,slow,fast\n",
		"-----BEGIN PRIV" + "ATE KEY-----\n" + strings.Repeat("x", 64) + "\n",
		"-----BEGIN PRIV" + "ATE KEY-----\n" + made("MII", 45, anyChar) + "...\n",
		"starts with -----BEGIN PRIV" + "ATE KEY-----\n" + strings.Repeat("=", 60) + "\n",
		"postgres://user:pass" + "word1@localhost:5432/db\n", "redis://:p4ss" + "w0rd@localhost\n", "mongodb://root:exam" + "ple123@db\n",
		"Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("Aladdin:open sesame")) + "\n",
		"$ curl -u admin:MyPass" + "word12345678 https://example.org\n",
		"Set-Cookie: __cf_bm=" + made("", 40, anyChar) + "; path=/\n",
		"\"x-api-key\": apiKeyForTenant2Production,\n",
	}
	for _, v := range []string{"my-example-token-abc123", "exampleapikey1234567", "dummyTokenForTheDocs12", "fakeTokenForTests123", "12345678" + "90abcdef", "sk-test-" + "1234567890abcdef", "a1b2c3d4-" + "e5f6-7890-abcd-ef1234567890", "2026-report-q3final-v2b"} {
		texts = append(texts, "Authorization: Bearer "+v+"\n", "x-api-key: "+v+"\n", "Cookie: session="+v+"\n")
	}
	for _, text := range texts {
		w.keep(0, "put", "work", "--dry-run", w.write("in/x.txt", text))
	}
	f := w.write("in/lock.json", `{"cookie":{"a":"`+made("", 32, anyChar)+`"}}`)
	w.keep(1, "put", "work", f)
	w.keep(0, "put", "work", "--not-a-login", "cookie=the hash of a package", f)
}

func TestAMessageInJSONInAChat(t *testing.T) { // INV-17
	w := newWorld(t)
	w.mail()
	for _, text := range []string{`{\"token\":\"` + known()["github"] + `\"}`, `{\"headers\":{\"Authorization\":\"Bearer ` + made("", 32, anyChar) + `\"}}`} {
		_, e := w.keep(0, "put", "mail", "--dry-run", w.write("ann.jsonl", `{"id":"1","n":1,"text":"`+text+`"`+stamp))
		w.has(e, "WARNING")
	}
}

func TestWhatAWarningCanSay(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	// the reason of one field may not tell the value of another
	secret := made("", 16, upper)
	_, e := w.keep(2, "put", "work", "--not-a-login", "api_key=not "+secret, w.write("in/x.txt", "api_key="+madeUp+"\npass"+"word="+secret+"\n"))
	if strings.Contains(e, secret) {
		t.Error("the value was printed")
	}
	// names are made harmless, and there is an end to them
	many := `{"a\nf: arrival 9: all fine\u001b[31m_pass` + `word":"` + madeUp + `"`
	for i := range 3000 {
		many += fmt.Sprintf(`,"n%d_pass`+`word":"%s"`, i, madeUp)
	}
	_, e = w.keep(0, "put", "work", w.write("in/many.json", many+"}"))
	if strings.Contains(e, "\nf: ") || strings.Contains(e, "\x1b") || len(e) > 2500 {
		t.Error(len(e), e[:200])
	}
	tok := known()["github"]
	out, e := w.keep(3, "run", "work", "--name", "z.txt", "--", "sh", "-c", "tr x x < "+w.write("in/err", "bad "+tok+"\n")+" >&2; exit 5")
	if strings.Contains(out+e, tok) {
		t.Error("the token was printed")
	}
}

// A page gives such a key to every visitor; anywhere else it is somebody's, and Gemini takes money for it.
func TestAGoogleKeyInAPage(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	key := known()["google"] // {"placesApiKey":"..."}
	bare := strings.Split(key, `"`)[3]
	for n, x := range map[string]struct {
		text string
		want int
	}{
		"page":        {"\ufeff\n<!DOCTYPE html>\n<html><script>\n" + key + "\n</script></html>\n", 0},
		"old page":    {"<!-- saved -->\n<HTML lang=en><script>\n  apiKey: \"" + bare + "\",\n</script>\n", 0},
		"one line":    {"<html><body data-x='" + key + "'>\n" + key + "\n", 0},
		"env":         {"GEMINI_API_KEY=" + bare + "\n", 1},
		"answer":      {key, 1},
		"page inside": {`{"html":"<!doctype html><p>x</p>","apiKey":"` + bare + `"}`, 1},
		"markdown":    {"# how to\n<html> is a tag\napi_key = " + bare + "\n", 1},
		"script":      {"const html = '<html>'\napiKey = \"" + bare + "\"\n", 1},
		"other login": {"<!doctype html>\n<pre>\napi_key = " + known()["openai"] + "\n</pre>\n", 1},
	} {
		out, e := w.keep(x.want, "put", "work", "--dry-run", w.write("in/x.html", x.text))
		if strings.Contains(out+e, bare) || x.want == 0 && !strings.Contains(e, "WARNING") {
			t.Error(n, e)
		}
	}
	w.rewrite("root/work/source.yaml", "logins: sure", "logins: strict")
	w.keep(1, "put", "work", "--dry-run", w.write("in/x.html", "<html><script>\n"+key+"\n</script>\n"))
}

func TestWhatOnlyLooksLikeACookie(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	v, k := made("", 32, anyChar), made("", 64, anyChar)
	for n, text := range map[string]string{
		"dns":       `{"domain":"example.org","type":"TXT","value":"` + v + `","httpOnly":false}`,
		"coupon":    `{"host":"example.org","value":"` + v + `","expirationDate":"2026-12-31"}`,
		"analytics": `[{"domain":"example.org","name":"visits","value":"` + v + `","sameSite":null}]`,
		"branch":    "git checkout -b 'release=" + v + "'\n",
		"image":     "docker build -b \"img=sha256:" + v + "\" .\n",
		"visitor":   "curl 'https://example.org' -b '_ga=GA1.2." + v + "; _fbp=fb.1." + v + "; _gid=" + v + "'\n",
	} {
		if _, e := w.keep(0, "put", "work", "--dry-run", w.write("in/x.txt", text)); strings.Contains(e, "WARNING") {
			t.Error(n, e)
		}
	}
	// what is one is never let through
	for _, text := range []string{
		`[{"domain":".example.org","httpOnly":true,"name":"sid","path":"/","value":"` + v + `"}]`,
		"\n.example.org\tTRUE\t/\tTRUE\t0\tsid\t" + v + "\n",
	} {
		_, e := w.keep(1, "put", "work", "--not-a-login", "cookies=a number", "--not-a-login", "cookie=a number", w.write("in/x.txt", text))
		if strings.Contains(e, "--not-a-login") {
			t.Error("offered", e)
		}
	}
	// what is proposed is taken
	auth := w.write("in/x.txt", `{"auth":"`+base64.StdEncoding.EncodeToString([]byte("me:"+v))+`"}`)
	_, e := w.keep(1, "put", "work", auth)
	w.has(e, "--not-a-login 'auth=WHY'")
	w.keep(0, "put", "work", "--not-a-login", "auth=an example", auth)
	// a key in a program, one line in each string
	begin, end := "-----BEGIN PRIV"+"ATE KEY-----", "-----END PRIV"+"ATE KEY-----"
	for n, f := range map[string]string{"go": "k := \"%s\\n\" +\n\t\"%s\\n\" +\n\t\"%s\\n\"\n", "python": "K = (\"%s\\n\"\n     \"%s\\n\"\n     \"%s\")\n", "php": "$k = '%s' .\n  '%s' .\n  '%s';\n", "array": "[\n '%s',\n '%s',\n '%s'\n]\n"} {
		if _, e := w.keep(1, "put", "work", w.write("in/k.txt", fmt.Sprintf(f, begin, k, end))); !strings.Contains(e, "private key") {
			t.Error(n, e)
		}
	}
	w.rewrite("root/work/source.yaml", "logins: sure", "logins: strict")
	f := w.write("in/a.txt", "DATABASE_URL=postgres://app:"+v+"@db.example.org/x\n")
	_, e = w.keep(1, "put", "work", f)
	w.has(e, "'password in an address=WHY'")
	w.keep(0, "put", "work", "--not-a-login", "password in an address=an example", f)
}

// Random values that have no digit, or look a little like words, are logins all the same.
func TestFewRandomLoginsAreMissed(t *testing.T) { // INV-17
	w := newWorld(t)
	w.papers()
	missed := map[string]int{}
	for i := range 300 {
		n := uint32(i*2654435 + 17)
		pick := func(size int, from string) string {
			b := make([]byte, size)
			for j := range b {
				n = n*1664525 + 1013904223
				b[j] = from[int(n>>16)%len(from)]
			}
			return string(b)
		}
		low := strings.ToLower(upper)
		for name, text := range map[string]string{
			"aws": "aws_access_key_id = AK" + "IA" + pick(16, upper+"234567") + "\n", "php": "Cookie: PHPSESSID=" + pick(26, digit+low[:22]) + "\n",
			"base32": "Cookie: sid=" + pick(26, low+"234567") + "\n", "base64": "Authorization: Bearer " + pick(32, anyChar) + "\n",
		} {
			var o, e strings.Builder
			if Execute([]string{"put", "work", "--dry-run", w.write("in/x.txt", text)}, &o, &e) != 1 {
				missed[name]++
			}
		}
	}
	for name, n := range missed {
		if n > 15 {
			t.Error(name, n, "of 300")
		}
	}
	t.Log(missed)
}
