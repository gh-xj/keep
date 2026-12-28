package store

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Fields whose value is a login. Compared without case, dashes and underscores.
var credentialNames = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`accesstoken refreshtoken idtoken authtoken sessiontoken csrftoken token bearertoken
		apikey xapikey secret clientsecret secretkey privatekey password passwd cookie cookies setcookie authorization proxyauthorization`) {
		m[n] = true
	}
	return m
}()

var joints = strings.NewReplacer("-", "", "_", "", " ", "")

func plainName(s string) string { return joints.Replace(strings.ToLower(s)) }

// isCredentialName is asked for every field there is, so the last letter, which is one of six, comes first.
func isCredentialName(s string) bool {
	if s == "" || s[len(s)-1] > ' ' && !strings.ContainsRune("nydtse-_", rune(s[len(s)-1]|0x20)) && s[len(s)-1] != '_' && s[len(s)-1] != '-' {
		return false
	}
	return credentialNames[plainName(s)]
}

// worthReading is a first, quick look at a line of a text: only one with a piece of a listed name, an address, or curl can hold a
// login, and most have none. The rules that follow it are slow.
func worthReading(line string) bool {
	for i := 0; i+2 < len(line); i++ {
		var words []string
		switch line[i] | 0x20 {
		case 't':
			words = inT
		case 'k':
			words = inK
		case 's':
			words = inS
		case 'p':
			words = inP
		case 'c':
			words = inC
		case 'a':
			words = inA
		case ':':
			if line[i+1] == '/' && line[i+2] == '/' {
				return true
			}
		}
		for _, w := range words {
			if len(line)-i >= len(w) && strings.EqualFold(line[i:i+len(w)], w) {
				return true
			}
		}
	}
	return false
}

var inT, inK, inS, inP, inC, inA = []string{"token", "ticket"}, []string{"key"}, []string{"secret"}, []string{"pass"}, []string{"cookie", "curl"}, []string{"authorization"}

// longer is a name that ends like a login: openai_api_key, disposable_login_token, X-Auth-Token, PGPASSWORD. Not every
// name with token or secret at its end: file_token, next_page_token and the like are the number of a thing or a place.
var longer = regexp.MustCompile(`(?:(?:access|refresh|auth|session|login|bearer|api)token|apikey|accesskey|secretkey|privatekey|clientsecret|password|passwd)$`)

// ownName is the last part of a name with dots, as settings are written: spring.datasource.password
func ownName(name string) string { return name[strings.LastIndexByte(name, '.')+1:] }

// program is what stands there in a program or a setting and is no value: conf.v2.key, get_key2(x), db/creds/app1, CLIENT2_SECRET.
// The parts of a name are short; those of a JWT are not.
var program = regexp.MustCompile(`^[&*]?[A-Za-z_]\w{0,39}(?:\.[A-Za-z_]\w{0,39})*(?:[(\[]|\.[A-Za-z_]\w{0,39}[,;)}\]]*$)|^[a-z0-9_.-]+(?:/[a-z0-9_.-]+)+$|^[A-Z]+[0-9]?(?:_(?:[A-Z]+[0-9]?|[0-9]{1,2}))+[,;)}\]]*$|^[A-Za-z_][\w.]*\?\.[A-Za-z_][\w.?]*[,;)}\]]*$|^` + "`[^`]*`" + `[,;)}\]]*$|^string[0-9]+$`)

// maybeLogin judges a field that is not on the list by its whole name, and a switch in a text: there the value has to look like one too.
func maybeLogin(name, value string) bool {
	own := ownName(name)
	if strings.HasSuffix(plainName(own), "ticket") {
		m := casTicket.FindStringSubmatch(value)
		return m != nil && looksMade(m[1])
	}
	return canHoldLogin(own) && !strings.HasPrefix(name, "data-") && // an attribute of a page, which everybody gets
		looksMade(value) && !noLogin(own, value) && !filledIn.MatchString(value) && !shellVar.MatchString(value) && !isCode(value, "") && !program.MatchString(value)
}

// canHoldLogin says that keep may refuse a field of this name.
func canHoldLogin(name string) bool {
	name = strings.TrimRight(name, "-_ ")
	if name == "" || !strings.ContainsRune("nydtse", rune(name[len(name)-1]|0x20)) { // how all of them end; this is asked for every field
		return false
	}
	return isCredentialName(name) || longer.MatchString(plainName(name)) || strings.HasSuffix(plainName(name), "ticket")
}

// casTicket is a ticket of a single sign-on, ST-... or TGT-...; any other ticket is the number of an issue or a seat.
var casTicket = regexp.MustCompile(`^(?:ST|TGT)-(.+)$`)

const shortest = 8 // a value shorter than this is a word, a flag or a count

// flagged is a switch of a command, anywhere in a line of a text: --token=..., --db-password ...
var flagged = regexp.MustCompile(`(?:^|[\s"'` + "`" + `(])--([A-Za-z][A-Za-z0-9-]{2,40})(?:=|\s+)["']?([^\s"'` + "`" + `]{8,})`)

// curlUser is the login behind -u of curl, a name and a password with a colon, in a line of a text; other programs mean other things by -u.
var curlUser = regexp.MustCompile(`\bcurl\s(?:[^|;]*\s)?(?:-[A-Za-z]{0,6}u\s*|--(?:proxy-)?user[\s=]+)["']?[^\s:"'/]+:([^\s"'` + "`" + `]{8,})`)

// setting is an assignment whose name has dots or digits, or is long.
var setting = regexp.MustCompile(`^\s*(?:[<>]\s+)?(?:-\s+)?(?:export\s+)?["']?([A-Za-z][A-Za-z0-9._-]{2,80})["']?\s*[:=]\s*["']?([^\s"']{8,})`)

var assigned = regexp.MustCompile(`^\s*(?:export\s+)?["']?([A-Za-z][A-Za-z_-]{2,30})["']?\s*[:=]\s*["']?([^\s"']{8,})`)

var (
	listed = regexp.MustCompile(`^\s*-\s+["']?([A-Za-z][A-Za-z_-]{2,30})["']?\s*:\s*["']?([^\s"']{8,})["']?\s*$`) // - password: ..., in YAML
	quoted = regexp.MustCompile(`["']([A-Za-z][A-Za-z_-]{2,30})["']\s*:\s*["']([^\s"'\\]{8,})["']`)               // in a line that is a value by itself and no JSON, such as a printed dict
	inURL  = regexp.MustCompile(`^\s*[a-z][a-z0-9+.-]*://[^/\s:@"']*:([^@/\s"']{8,})@\S+\s*$`)                    // a line of .git-credentials
	speaks = regexp.MustCompile(`(?i)token|ticket|passw|cookie|secret|key|authorization`)                         // only such a line is worth taking apart
	pem    = regexp.MustCompile(`^\s*-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----\s*$`)
	keyed  = regexp.MustCompile(`^\s*(?:[A-Za-z0-9+/=]{40,}\s*$|Proc-Type:|DEK-Info:)`) // what follows it when it is a real one
)

// code is a value that stands for a login and is none: what a program or a manual writes there.
// client_secret=os.getenv("X"), api_key=self.api_key, token: ${TOKEN}, password=your_password
var code = regexp.MustCompile(`^(?:[A-Za-z_.]+[(\[]|\$[({]|\$[A-Za-z_]+[,;)]*$|<[^>]*>|\{\{|(?i:your[_-]|process\.env\.)|Uint8Array(?:[;,)]|$)|\[[0-9]*\](?:byte|char|rune|string|u?int[0-9]*|u[0-9]+)\b|(?:Option|Vec|Array|List|Promise)<[\w\[\];:,.<>]*$)`) // the last ones are types

// mask is what stands in the place of a login: xxxx-xxx-xxx, ********, sk-xxxxxxxxxxxx
var mask = regexp.MustCompile(`^(?:[A-Za-z]{2,8}[-_])?[xX*•.…_-]+[,;)\]}]*$`)

// standIn is a word that says there is, was or should be a value: changeme, [REDACTED], required
var standIn = regexp.MustCompile(`^[\[({<*_]*(?i:change[_-]?me[0-9]{0,3}|redacted|hidden|masked|required|optional|placeholder|not[_-](?:sent|set|provided|available|applicable|configured)|skipped)[\])}>*_]*[,;.]*$`)

// filledIn is a place that something else fills: ${TOKEN}, $(cat f), <your password>, {{ secret }}, your_key
var filledIn = regexp.MustCompile(`^(?:\$\{[^}]*\}|\$\([^)]*\)|\$[A-Za-z_]+|<[^>]*>|\{\{.*\}\}|\{[A-Za-z_.]+\}|(?i:(?:[a-z]{2,8}[_-])?your[_-][a-z_-]+))$`)

// words is a name made of words, such as next_page_cursor. Under "token", which also means a piece of
// text or a cursor, that is what it is; a password may well be words, so nowhere else.
var words = regexp.MustCompile(`^(?:[a-z]{1,15}|[a-z][0-9]{1,2})(?:[_-](?:[a-z]{1,15}|[a-z][0-9]{1,2}))+[,;.)\]}]*$|^[0-9]{1,2}[a-z]{3,15}$`)

// noLogin says that a value under a listed name cannot be the login itself.
func noLogin(name, value string) bool {
	return mask.MatchString(value) || standIn.MatchString(value) || plainName(name) == "token" && words.MatchString(value)
}

// variable is a name without a digit in it; it counts as code when it ends like a listed field: self.openai_api_key
var variable = regexp.MustCompile(`^([A-Za-z_.]+)[,;)\]}]*$`)

// joined is what a script puts together: cookie = name + "=" + value
var joined = regexp.MustCompile(`^[A-Za-z_$][\w$.]*$`)

func isCode(value, rest string) bool {
	if joined.MatchString(value) && strings.HasPrefix(strings.TrimLeft(rest, " \t"), "+ ") {
		return true
	}
	if m := variable.FindStringSubmatch(value); m != nil {
		name := strings.ToLower(strings.NewReplacer("_", "", ".", "").Replace(m[1]))
		for n := range credentialNames {
			if strings.HasSuffix(name, n) {
				return true
			}
		}
	}
	return code.MatchString(value)
}

// header is a line of a request or an answer, also as curl -v prints it: > Authorization: Bearer ...
var header = regexp.MustCompile(`^\s*(?:[<>]\s+)?["']?((?i:(?:proxy-)?authorization|(?:set-)?cookie|x-api-key))["']?\s*[:=]\s*["']?([^\r\n]*)`)

// scheme is what an Authorization header says before the login itself.
var scheme = regexp.MustCompile(`^(?i:bearer|basic|token|api-?key|bot|ssws|oauth)\s+["']?`)

// prose is what a sentence has where a login would be: Bearer authentication is ..., Basic ESTA/visa-waiver,
// a day, or a login that is cut short: eyJhbGci...
var prose = regexp.MustCompile(`^(?:(?:[A-Z]?[a-z]+|[A-Z]+)(?:[-/](?:[A-Z]?[a-z]+|[A-Z]+))*|\d{4}-\d\d-\d\d\S*|\S*(?:\.\.\.|…))[.,;:!?)]*$`)

// day is a date, with or without a time.
var day = regexp.MustCompile(`^\d{4}-\d\d(?:-\d\d\S*)?$`)

// place is an address or a file.
var place = regexp.MustCompile(`^[(<\[]*[A-Za-z][A-Za-z0-9+.-]+://|^(?:~|\.{1,2}|\$[A-Za-z_]\w*)/[\w./@+${}-]*[,;)\]]*$|^/(?:[a-z]+[0-9]?|Users|Volumes|Library|Applications|System)/[\w./@+${}~-]*[,;)\]]*$|^[A-Za-z]:\\[\w.\\-]*$|` + // a path
	`^(?:arn|vault|ssm|file|env):[\w./:#-]*$|^\$env:\w+[,;)]*$|^%\w+%$|` + // where it is kept
	`^[\w.-]*(?:\.{3,}|…|\*{4,})[\w-]*[,;.)]*$|^(?:[\w-]*[-_])?[xX]{4,}$|` + // cut short, or masked
	`^[\w./-]+\.(?:txt|json|ya?ml|toml|md|env|pem|key|html?|pdf)$`)

// looksMade says that a value looks as if a machine or a careful person had made it up. The lists, and
// the lines inside another text, are often prose or settings; there a word, a date or an address is no login.
func looksMade(v string) bool {
	if at := scheme.FindString(v); at != "" {
		v = v[len(at):]
	}
	digit, letter := false, false
	for _, c := range v {
		if c <= ' ' || c > '~' {
			return false
		}
		digit, letter = digit || c >= '0' && c <= '9', letter || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	return len(v) >= shortest && digit && letter && !day.MatchString(v) && !words.MatchString(v) && !place.MatchString(v)
}

// loginInHeader says whether the value of a header holds a login that its first word does not show.
func loginInHeader(name, value string) bool {
	real := func(v string) bool {
		if i := strings.IndexAny(v, " \t\"'"); i >= 0 {
			v = v[:i]
		}
		return len(v) >= shortest && !strings.ContainsAny(v[:1], "{[<%$(") && !prose.MatchString(v) && !noLogin(name, v) && !isCode(v, "")
	}
	switch plain := plainName(name); {
	case strings.HasSuffix(plain, "authorization"):
		at := scheme.FindString(value)
		return at != "" && real(value[len(at):])
	case strings.HasSuffix(plain, "cookie"):
		for i, pair := range strings.Split(value, ";") {
			if _, v, ok := strings.Cut(pair, "="); ok && real(strings.TrimSpace(v)) {
				return true
			}
			if i == 0 && plain == "setcookie" {
				return false // the others are its path, its age and the like
			}
		}
		return false
	}
	return real(value)
}

// credentialIn gives the name of the first listed field that holds a value and that pass does not
// let through, or "". never says that it is a browser's cookies, which nothing lets through.
func credentialIn(path string, pass func(name, value string) bool) (name string, never bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	head, _ := r.Peek(8192)
	if bytes.IndexByte(head, 0) >= 0 {
		return "", false, nil // binary: not read, and the documents say so
	}
	if t := string(head); strings.HasPrefix(t, "# Netscape HTTP Cookie File") || strings.HasPrefix(t, "# HTTP Cookie File") {
		return "cookie file", true, nil
	}
	if bytes.HasPrefix(head, []byte("\ufeff")) {
		_, _ = r.Discard(3)
	}
	if t := bytes.TrimLeft(head, " \t\r\n\ufeff"); len(t) > 0 && (t[0] == '{' || t[0] == '[') {
		if name, never, ok := credentialInJSON(r, pass, false, 3); ok || name != "" {
			return name, never, nil
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return "", false, err
		}
		r.Reset(f)
	}
	return credentialInText(r, pass)
}

// holdsLogin judges a value in JSON, where it is all there is and no code follows it.
func holdsLogin(name, value string) bool {
	if strings.HasSuffix(plainName(name), "authorization") {
		value = value[len(scheme.FindString(value)):]
	}
	if len(value) < shortest || filledIn.MatchString(value) {
		return false
	}
	return isCredentialName(name) && !noLogin(name, value)
}

// credentialInJSON walks the fields of one or many JSON values. ok is false when the text is not JSON after all.
// inside says that it is one line of another text, such as a page or a log.
func credentialInJSON(r io.Reader, pass func(name, value string) bool, inside bool, deep int) (name string, never, ok bool) {
	type level struct {
		object, value bool // inside an object; the next token is a value
		key, named    string
		jar           string // the field with a browser's cookies that this is in
		direct        bool   // and it is that field itself
		under         string // the listed field that this object is the value of
		site, flag    bool   // it has what a cookie has, all of it
		titled, path  bool
		cookie        string // and what may be its value
		held          string // a "value" of 8 or more characters that was seen in this object
	}
	d := json.NewDecoder(r)
	d.UseNumber()
	var stack []level
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return "", false, true
		}
		if err != nil {
			return "", false, false
		}
		var top *level
		if len(stack) > 0 {
			top = &stack[len(stack)-1]
		}
		if delim, is := t.(json.Delim); is {
			if delim == '{' || delim == '[' {
				jar := ""
				if top != nil {
					jar = top.jar
				}
				if top != nil && top.object {
					top.value = false
					if !inside && strings.Contains(strings.ToLower(top.key), "cookie") && isCredentialName(top.key) && d.More() {
						if !pass(top.key, "") {
							return top.key, true, true
						}
						jar = top.key
					}
				}
				under := ""
				if top != nil && top.object && delim == '{' && isCredentialName(top.key) {
					under = top.key
				}
				stack = append(stack, level{object: delim == '{', under: under, jar: jar, direct: jar != "" && (top == nil || top.jar != jar)})
			} else {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		s, isString := t.(string)
		if top == nil || !top.object {
			if name, never := loginInside(s, pass, deep); name != "" {
				return name, never, true
			}
			continue
		}
		if !top.value {
			top.key, top.value = s, true
			continue
		}
		top.value = false
		switch strings.ToLower(top.key) {
		case "domain", "host", "host raw":
			top.site = isString
		case "path", "path raw":
			top.path = strings.HasPrefix(s, "/")
		case "name", "name raw":
			top.titled = isString
		case "httponly", "http only raw":
			_, is := t.(bool)
			top.flag = is || s == "true" || s == "false"
		case "value", "content raw":
			if isString && strong(s) {
				top.cookie = s
			}
		}
		if top.site && top.flag && top.titled && top.path && top.cookie != "" && (!inside || !pass("cookies", "="+top.cookie)) {
			return "cookies", !inside, true
		}
		if !isString {
			continue
		}
		if name, never := loginInside(s, pass, deep); name != "" {
			return name, never, true
		}
		if maybeLogin(top.key, s) && !isCredentialName(top.key) && !pass(ownName(top.key), s) {
			return ownName(top.key), false, true
		}
		if top.jar != "" && top.key == "value" && looksMade(s) && !inPieces(s) {
			return top.jar, true, true
		}
		if top.direct && strong(s) && !hashOf.MatchString(s) && !pass(top.jar, "="+s) {
			return top.jar, false, true
		}
		if top.under != "" && random(s) && !thing.MatchString(top.key) && !pass(top.under, s) {
			return top.under, false, true
		}
		long := len(s) >= shortest && !filledIn.MatchString(s) && (!inside || top.key == "name" || top.key == "key" || looksMade(s))
		if long && holdsLogin(top.key, s) && !pass(top.key, s) {
			return top.key, false, true
		}
		// {"name": "Cookie", "value": "..."} as browsers export it
		if top.key == "name" || top.key == "key" && !isCredentialName(top.named) { // the second as Postman does
			top.named = s
		}
		if top.key == "value" && long {
			top.held = s
		}
		if top.held != "" && (holdsLogin(top.named, top.held) || maybeLogin(top.named, top.held)) && !pass(ownName(top.named), top.held) {
			return ownName(top.named), false, true
		}
	}
}

var hashOf = regexp.MustCompile(`^(?:sha|md)[0-9]+[-:]|://|^#/`) // of a package that is called cookie, or where a schema stands

// random is stricter than looksMade, for a value one level below a listed field, where most are names and versions.
func random(v string) bool {
	return len(v) >= 16 && alnums.MatchString(v) && !hexes.MatchString(v) && strings.ContainsAny(v, "0123456789") && strings.ToLower(v) != v && strings.ToUpper(v) != v && !words.MatchString(v)
}

var (
	alnums = regexp.MustCompile(`^[A-Za-z0-9_+/=-]+$`)
	hexes  = regexp.MustCompile(`^(?:0x)?[0-9a-fA-F-]+$`)
	thing  = regexp.MustCompile(`(?i)(?:id|address|mint|hash|name|type|class)$`) // it says which one, and lets nobody in
	broken = regexp.MustCompile(`(?i)<br\s*/?>\s*["']?([a-z][a-z_-]{2,30})["']?\s*[:=]\s*["']?([^\s"'<>]{8,})`)
)

// inEscapes is the start of a value in a page, or in JSON inside a page: &quot;sk-...&quot;, \u003cspan class=...
var (
	inEscapes = regexp.MustCompile(`^\\*(?:\\u00(?:26|3[cC]|22|27)|&(?:quot|lt|amp|apos|#[0-9]+|#x[0-9A-Fa-f]+);)`)
	tag       = regexp.MustCompile(`</?[A-Za-z][^<>]*>`)
	undone    = strings.NewReplacer(`\u0026`, "&", `\u003c`, "<", `\u003C`, "<", `\u003e`, ">", `\u003E`, ">", `\u0022`, `"`, `\u0027`, "'", `\"`, `"`)
)

// onlyLooksIt judges again a value that is written with escapes: what stands there once they are undone, and the tags are gone.
// It lets a value through only when it was found behind its name and is none in every such place.
func onlyLooksIt(line, name, value string) bool {
	name = strings.TrimPrefix(name, inText)
	starts := inEscapes.MatchString(value)
	cut, _, more := strings.Cut(value, `\n`)
	if !starts {
		return more && place.MatchString(cut) && strings.HasSuffix(cut, "...") // abc...\n, and the next line behind it
	}
	found := false
	for i := range places(line, value) {
		if !strings.HasSuffix(strings.ToLower(strings.TrimRight(line[:i], " \t\"'=:\\")), strings.ToLower(name)) {
			continue
		}
		found = true
		rest, _, _ := strings.Cut(line[i:min(len(line), i+4000)], `\n`)
		rest = withoutMarkup(rest)
		rest = strings.TrimLeft(rest, " \t\"'`\\")
		if end := strings.IndexAny(rest, " \t\r\n\"'`"); end >= 0 {
			rest = rest[:end]
		}
		if len(rest) >= shortest && !noLogin(name, rest) && !filledIn.MatchString(rest) && !isCode(rest, "") {
			return false
		}
	}
	return found
}

// withoutMarkup undoes the escapes of JSON and of HTML and takes out the tags.
func withoutMarkup(s string) string {
	return html.UnescapeString(html.UnescapeString(tag.ReplaceAllString(undone.Replace(s), "")))
}

// inText stands before the name of a field that is inside a string, such as a message that somebody pasted into a chat.
const inText = "\x00"

// loginInside looks into a string of JSON that is JSON itself, as many services pass on what another one said.
func loginInside(s string, pass func(name, value string) bool, deep int) (name string, never bool) {
	t := strings.TrimSpace(s)
	if deep > 0 && len(t) > shortest && (t[0] == '{' && t[len(t)-1] == '}' || t[0] == '[' && t[len(t)-1] == ']') && speaks.MatchString(t) && json.Valid([]byte(t)) {
		name, never, _ = credentialInJSON(strings.NewReader(t), func(name, value string) bool { return pass(inText+strings.TrimPrefix(name, inText), value) }, true, deep-1)
	}
	return name, never
}

// noTable is a first line with commas that heads no table: import os, token. A sentence is none either; between two commas it
// has three words somewhere, which the head of a table seldom has.
var (
	noTable  = regexp.MustCompile(`^\s*<(?:!|[A-Za-z]+[\s>])|^\s*(?:import\s+\S+, |from\s+\S+\s+import\s|import\s*\{)|^(?:[^,;\t]|[,;]\s)*[。！？]\s*$`)
	sentence = regexp.MustCompile(`^(?:[^,;\t]|[,;]\s)*[.!?]\s*$`)
	threeOf  = regexp.MustCompile(`[^\s,;]+ +[^\s,;]+ +[^\s,;]+`)
)

func credentialInText(r *bufio.Reader, pass func(name, value string) bool) (name string, never bool, err error) {
	began := false // the line before began a private key
	for n := 0; ; n++ {
		line, err := r.ReadString('\n')
		if n == 0 || began || worthReading(line) {
			if name := credentialInLine(line, n == 0, &began, pass); name != "" {
				return name, false, nil
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return "", false, err
		}
	}
}

// workTree gives the git work tree a folder is in, or "".
func workTree(folder string) string {
	for d := folder; ; d = filepath.Dir(d) {
		if _, err := os.Lstat(filepath.Join(d, ".git")); err == nil {
			return d
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
}

// inPlainGit counts the given files that git would hold in plain text: inside a work tree,
// neither ignored nor under an encryption filter. An error means git could not answer.
func inPlainGit(folder string, paths []string) (int, error) {
	top := workTree(folder)
	if top == "" || len(paths) == 0 {
		return 0, nil
	}
	in := []byte(strings.Join(paths, "\x00") + "\x00")
	git := func(okCodes string, args ...string) ([]string, error) {
		c := exec.Command("git", append([]string{"-C", top}, args...)...)
		for _, e := range os.Environ() {
			if !strings.HasPrefix(e, "GIT_") {
				c.Env = append(c.Env, e)
			}
		}
		c.Stdin = bytes.NewReader(in)
		out, err := c.Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) && strings.Contains(okCodes, fmt.Sprint(exit.ExitCode())) {
			err = nil
		}
		if err != nil {
			return nil, errors.New("the folder is in a git repository and git could not say whether it is encrypted")
		}
		return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
	}
	attrs, err := git("", "check-attr", "-z", "--stdin", "filter")
	if err != nil {
		return 0, err
	}
	if len(attrs) != 3*len(paths) {
		return 0, errors.New("the folder is in a git repository and git gave an answer keep does not understand")
	}
	ignored, err := git("1", "check-ignore", "-z", "--stdin")
	if err != nil {
		return 0, err
	}
	safe := map[string]bool{}
	for _, p := range ignored {
		safe[p] = true
	}
	plain := 0
	for i := 0; i+2 < len(attrs); i += 3 {
		if !strings.HasPrefix(attrs[i+2], "git-crypt") && !safe[attrs[i]] {
			plain++
		}
	}
	return plain, nil
}

// credentialInLine names the listed field with a login in one line of a text. began says that the line before began a private key.
func credentialInLine(line string, first bool, began *bool, let func(name, value string) bool) string {
	pass := func(name, value string) bool { return onlyLooksIt(line, name, value) || let(name, value) }
	if m := assigned.FindStringSubmatchIndex(line); m != nil {
		if name := line[m[2]:m[3]]; isCredentialName(name) && !noLogin(name, line[m[4]:m[5]]) && !isCode(line[m[4]:m[5]], line[m[5]:]) && !pass(name, line[m[4]:m[5]]) {
			return name
		}
	}
	if m := setting.FindStringSubmatch(line); m != nil && maybeLogin(m[1], m[2]) && !isCredentialName(m[1]) && !pass(ownName(m[1]), m[2]) {
		return ownName(m[1])
	}
	if strings.Contains(line, "<") {
		for _, m := range broken.FindAllStringSubmatch(line, -1) {
			if isCredentialName(m[1]) && looksMade(m[2]) && !noLogin(m[1], m[2]) && !isCode(m[2], "") && !pass(m[1], m[2]) {
				return m[1]
			}
		}
	}
	if strings.Contains(line, "--") {
		for _, m := range flagged.FindAllStringSubmatch(line, -1) {
			if maybeLogin(m[1], m[2]) && !pass(m[1], m[2]) {
				return m[1]
			}
		}
	}
	if strings.Contains(line, "curl") {
		if m := curlUser.FindStringSubmatch(line); m != nil && maybeLogin("password", m[1]) && !pass("password", m[1]) {
			return "password"
		}
	}
	if m := header.FindStringSubmatch(line); m != nil && loginInHeader(m[1], m[2]) && !pass(m[1], m[2]) {
		return m[1]
	}
	if m := listed.FindStringSubmatch(line); m != nil && isCredentialName(m[1]) && looksMade(m[2]) && !noLogin(m[1], m[2]) && !isCode(m[2], "") && !pass(m[1], m[2]) {
		return m[1]
	}
	if m := inURL.FindStringSubmatch(line); m != nil && plainName(m[1]) != "password" && holdsLogin("password", m[1]) && !pass("password", m[1]) {
		return "password"
	}
	if *began && keyed.MatchString(line) && !pass("private key", "") {
		return "private key"
	}
	*began = pem.MatchString(line)
	if t := strings.TrimSpace(line); len(t) > 1 && (t[0] == '{' && t[len(t)-1] == '}' || t[0] == '[' && t[len(t)-1] == ']') && speaks.MatchString(t) { // the body of an answer, or one row of many
		if json.Valid([]byte(t)) {
			if name, _, _ := credentialInJSON(strings.NewReader(t), pass, true, 2); name != "" {
				return name
			}
		} else {
			for _, m := range quoted.FindAllStringSubmatch(t, -1) {
				if (holdsLogin(m[1], m[2]) && looksMade(m[2]) && !isCode(m[2], "") || maybeLogin(m[1], m[2])) && !pass(m[1], m[2]) {
					return m[1]
				}
			}
		}
	}
	if first && !noTable.MatchString(line) && !(sentence.MatchString(line) && threeOf.MatchString(line)) { // the header of a table
		for _, c := range strings.FieldsFunc(line, func(c rune) bool { return c == ',' || c == ';' || c == '\t' }) {
			if c = strings.Trim(c, " \"'\r\n\ufeff"); isCredentialName(c) && strings.ContainsAny(line, ",;\t") && !pass(c, "") {
				return c
			}
		}
	}
	return ""
}
