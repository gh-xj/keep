package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// The door takes text and JSON; made-up logins only, in two pieces, because a secret scanner reads this.
func doorOf(t *testing.T) (*world, func(want int, ext, body string, more ...string) string) {
	w := newWorld(t)
	w.strict()
	w.set("none")
	n := 0
	return w, func(want int, ext, body string, more ...string) string {
		t.Helper()
		n++
		out, e := w.keep(want, append([]string{"put", "bank", "--covers", "none", w.write(fmt.Sprintf("in/%d.%s", n, ext), body)}, more...)...)
		if strings.Contains(out+e, madeUp) {
			t.Fatalf("the value was printed for case %d", n)
		}
		return e
	}
}

const madeUp = "Zq7mK2pLs" + "Rt9wXv4bNc"

// A name that is longer than a listed one, or has dots, in every form that is read.
func TestLongerNamesOfALogin(t *testing.T) { // INV-17
	_, put := doorOf(t)
	for name, own := range map[string]string{
		"accessKey": "accessKey", "disposable_login_token": "disposable_login_token", "X-Auth-Token": "X-Auth-Token", "aws_secret_access_key": "aws_secret_access_key",
		"api_token": "api_token", "OPENAI_API_KEY": "OPENAI_API_KEY", "db2_password": "db2_password",
		"open_api_auth.token": "token", "spring.datasource.password": "password", "a.b.tenant_access_token": "tenant_access_token",
	} {
		for ext, body := range map[string]string{
			"txt": "# settings\n" + name + "=" + madeUp + "\n", "yaml": "a:\n  " + name + ": \"" + madeUp + "\"\n", "list": "a:\n  - " + name + ": " + madeUp + "\n",
			"json": `{"a":[{"` + name + `":"` + madeUp + `"}]}`, "har": `{"headers":[{"name":"` + name + `","value":"` + madeUp + `"}]}`,
		} {
			if e := put(1, ext, body); !strings.Contains(e, `"`+own+`"`) {
				t.Errorf("%s in %s: %s", name, ext, e)
			}
		}
	}
	put(1, "txt", "GET /\n> X-Auth-Token: "+madeUp+"\n")
	for _, l := range []string{
		"file_token=" + madeUp, "obj.token_type=" + madeUp, "next_page_token=" + madeUp, "xsec_token=" + madeUp, "ticket_id=PROJ-12345678", "ticket=PROJ-12345678", // the number of a thing
		"access_key_id=" + madeUp, "password.hint=" + madeUp, "reset_password=https://example.org/a1", "db_password=changeme", "db_password=${DB2_PASSWORD}", "login_token=next_page_cursor",
		"api_token=short1", "db_password=correct-horse", "user_password=2026-12-27", // no value that somebody made up
		"self.api_key = conf.v2.api_key", "x.password = get_password2(name)", "conf.password=&args2.password", "db.password=vault/kv2/app/db", "MY_API_KEY=MY_API_KEY2", // a program
		`data-widget-js-api-key="` + madeUp + `"`, // a page gives it to everybody
	} {
		put(0, "txt", "# notes\n"+l+"\n")
	}
	put(0, "json", `{"next_page_token":"`+madeUp+`","file_token":"`+madeUp+`","ticket":"PROJ-12345678","reset_password":"Enter your new password","list":[{"name":"file.name","value":"`+madeUp+`"}]}`)
}

// JSON that is the text of a field in JSON is looked into, three deep.
func TestLoginInJSONInAString(t *testing.T) { // INV-17
	_, put := doorOf(t)
	wrap := func(times int, body string) string {
		for range times {
			body = fmt.Sprintf(`{"id":1,"payload":%q}`, body)
		}
		return body
	}
	for depth := range 4 {
		put(1, "json", wrap(depth, `{"a":{"tok`+`en":"`+madeUp+`"}}`))
		put(1, "json", wrap(depth, ` [{"pass`+`word":"`+madeUp+`"}] `))
	}
	put(1, "txt", "HTTP/2 200\n\n"+wrap(2, `{"tok`+`en":"`+madeUp+`"}`)+"\n")
	put(0, "json", wrap(1, `{"token":"next_page_cursor","password":"Enter your password","secret":"${SECRET_2}","cookies":["necessary"]}`))
	put(0, "json", wrap(1, `{not JSON, "tok`+`en":"`+madeUp+`"}`))
	put(0, "json", fmt.Sprintf(`{"text":%q}`, `my password: `+madeUp)) // the text of a chat, INV-17
}

// A switch of a command, in a manual or in what a shell printed.
func TestLoginBehindASwitchInAText(t *testing.T) { // INV-17
	_, put := doorOf(t)
	for _, l := range []string{
		"$ tool --token=" + madeUp + " list", "tool --pass" + "word '" + madeUp + "'", "`tool --api-key " + madeUp + "`", "tool -v --db-pass" + "word=\"" + madeUp + "\"",
		"cu" + "rl -u alice:" + madeUp + " https://example.org", "$ cu" + "rl -sSu 'alice:" + madeUp + "' x", "cu" + "rl -s --user alice:" + madeUp + " x",
	} {
		put(1, "txt", "how it was done\n"+l+"\n")
	}
	for _, l := range []string{
		"tool --token=$TOKEN2 list", "tool --token=${TOKEN2}", "tool --token <your-token-1>", "tool --password=your_password1", "tool --token xxxxxxxxxxxx", "tool --password-file /run/secrets/db1",
		"tool --page-token " + madeUp, "tool --max-tokens 123456789", "tool --token next_page_cursor", "tool --password", "--token: the token that you got on 2026-12-27", "tool --client-secret CLIENT2_SECRET",
		"--password STRING1 or a file", "--token=$(cat token2.txt)", "docker run -u user:group12345 image", "cu" + "rl -u user:password https://example.org", "curl -u \"$NAME:$PASS2WORD\" x", "curl -u alice: x; sort -u a:" + madeUp,
	} {
		put(0, "txt", "how it is done\n"+l+"\n")
	}
}

// What is refused by a longer name is let through by the name that keep prints, and by no other.
func TestLongerNamesCanBeLetThrough(t *testing.T) { // INV-17
	w, put := doorOf(t)
	const why = "made up for a manual"
	body := "app.db_password=" + madeUp + "\n"
	if e := put(1, "txt", body); !strings.Contains(e, "--not-a-login 'db_password=WHY'") {
		t.Fatal(e)
	}
	put(1, "txt", body, "--not-a-login", "password="+why)
	put(2, "txt", body, "--not-a-login", "file_token="+why)
	put(2, "txt", body, "--not-a-login", "db_password=like "+madeUp)
	put(1, "txt", body+"tool --token "+madeUp+"\n", "--not-a-login", "db_password="+why)
	put(1, "json", fmt.Sprintf(`{"db_password":%q,"x":%q}`, madeUp, `{"token":"`+madeUp+`"}`), "--not-a-login", "db_password="+why)
	put(0, "txt", body, "--not-a-login", "db_password="+why)
	record, err := os.ReadFile(w.p("root/bank/arrivals/000001/record.json"))
	if err != nil || !strings.Contains(string(record), why) || strings.Contains(string(record), madeUp) {
		t.Fatal(err, "the record is wrong")
	}
}
