package store

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The door has two answers. What is a login beyond doubt is refused: a private key, a browser's cookies, a header with a login in
// it, a token whose form is known behind the name of a login. What is only named like one and a token in the middle of a text, is stored, with a
// warning that stays on record: most of the first are examples, numbers of a page and the like, and one old line must not keep a whole
// mailbox or chat out. A refusal costs the original. With logins: strict both are refused. A source that
// says neither, sure nor strict, is not searched at all: that is for a scanner of what is stored.

// door is asked about every file of one hand-over.
type door struct {
	w      *waivers
	off    bool // this source is not searched
	strict bool
	rows   bool     // mostly chats, and each line is somebody else's
	page   bool     // this file is a web page
	maybe  []string // fields that may hold a login, and were let in
	doubt  bool     // what was refused is only named like one
}

func (s *Source) door(w *waivers) *door {
	return &door{w: w, off: s.Logins == "", strict: s.Logins == "strict", rows: s.Kind == Rows}
}

func (d *door) pass(name, value string) bool {
	name, inside := strings.CutPrefix(name, inText)
	if d.w.pass(name, value) {
		return true
	}
	if d.w.told || d.w.tells(value) || d.sure(name, value) && (!inside || !d.rows || d.strict) {
		return false
	}
	if d.strict {
		d.doubt = true
		return false
	}
	return d.warn(name)
}

// sure passes over a Google key in a page, which every visitor is given. Elsewhere it can be one that costs money.
func (d *door) sure(name, value string) bool {
	return surely(name, value) && (!d.page || !strings.Contains(value, "AIza") || surely(name, googleKey.ReplaceAllString(value, "")))
}

var (
	googleKey = regexp.MustCompile(`AIza[A-Za-z0-9_-]{35}`)
	beginPage = regexp.MustCompile(`(?i)^\x{feff}?\s*(?:(?:<!--(?:[^-]|-[^-])*-->|<\?xml[^>]*>)\s*)*<(?:!doctype\s+html|html)[\s>]`)
)

// isPage looks at how it begins, and not at its name.
func isPage(file string) (bool, error) {
	f, err := os.Open(file)
	if err != nil {
		return false, err
	}
	defer f.Close()
	head, err := io.ReadAll(io.LimitReader(f, 8192))
	return beginPage.Match(head), err
}

func (d *door) warn(name string) bool {
	name = strings.Map(func(c rune) rune { // it comes from the file and is printed
		if !unicode.IsPrint(c) {
			return '?'
		}
		return c
	}, strings.TrimLeft(name, "-"))
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60]) + "…"
	}
	if len(d.maybe) < 20 && !slices.Contains(d.maybe, name) {
		d.maybe = append(d.maybe, name)
	}
	return true
}

// ask gives the field or the form that keeps a file out, or "".
func (d *door) ask(file string) (name string, never bool, err error) {
	if d.off {
		return "", false, nil
	}
	d.doubt = false
	if d.page, err = isPage(file); err != nil {
		return "", false, err
	}
	if name, err = knownIn(file, func(name, value string, sure bool) bool {
		return d.w.pass(name, value) || (d.rows || !sure || d.page && strings.Contains(value, "AIza") && !d.sure(name, value)) && !d.strict && !d.w.told && d.warn(name)
	}); name != "" || err != nil {
		return name, name == cookieFile, err
	}
	return credentialIn(file, d.pass)
}

const (
	cookieFile  = "cookie file"            // nothing lets one through
	inAnAddress = "password in an address" // https://me:...@example.org
)

// form is a token that says by itself what it is.
type form struct {
	label  string
	has    []string // one of these is in it, which is quick to look for
	re     *regexp.Regexp
	public bool // pages give theirs to everybody, so it counts only behind the name of a login
}

func alone(body string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^A-Za-z0-9_-]|\\[nrt]|%[0-9A-Fa-f]{2}|\\u[0-9A-Fa-f]{4})(` + body + `)(?:$|[^A-Za-z0-9_-])`)
}

var forms = []form{
	{"github token", []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"}, alone(`gh[pousr]_[A-Za-z0-9]{36,251}|github_pat_[A-Za-z0-9]{20,}_[A-Za-z0-9]{40,}`), false},
	{"gitlab token", []string{"glpat-"}, alone(`glpat-[A-Za-z0-9_-]{20,}(?:\.[a-z0-9.]+)?`), false},
	{"api key", []string{"sk-"}, alone(`sk-(?:ant|proj|svcacct|admin|or-v1)-[A-Za-z0-9_-]{32,}|sk-[A-Za-z0-9]{32,}`), false},
	{"slack token", []string{"xox"}, alone(`xox[abeoprs]-[A-Za-z0-9-]{20,}`), false},
	{"aws access key", []string{"AKIA", "ASIA"}, alone(`(?:AKIA|ASIA)[A-Z0-9]{16}`), false},
	{"stripe key", []string{"k_live_"}, alone(`[sr]k_live_[A-Za-z0-9]{20,}`), false},
	{"npm token", []string{"npm_"}, alone(`npm_[A-Za-z0-9]{36}`), false},
	{"hugging face token", []string{"hf_"}, alone(`hf_[A-Za-z0-9]{34}`), false},
	{"sendgrid key", []string{"SG."}, alone(`SG\.[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{43}`), false},
	{"google token", []string{"ya29."}, alone(`ya29\.[A-Za-z0-9_-]{30,}`), false},
	{"private key", []string{"AGE-SECRET-KEY-1"}, alone(`AGE-SECRET-KEY-1[A-Z0-9]{58}`), false},
	{"google api key", []string{"AIza"}, alone(`AIza[A-Za-z0-9_-]{35}`), true},
	{"json web token", []string{"eyJ"}, alone(`eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{16,}`), true},
}

// formOf gives the known form of a token in a text.
func formOf(text string, named bool, pass func(name, value string) bool) string {
	for _, f := range forms {
		if f.public && !named || !slices.ContainsFunc(f.has, func(h string) bool { return strings.Contains(text, h) }) {
			continue
		}
		for from := 0; ; {
			m := f.re.FindStringSubmatchIndex(text[from:])
			if m == nil {
				break
			}
			if t := text[from+m[2] : from+m[3]]; !anExample(t) && !pass(f.label, t) {
				return f.label
			}
			from += m[3] // the character behind it can be the one before the next
		}
	}
	return ""
}

// madeForDocs is in the logins of manuals and tests.
var madeForDocs = regexp.MustCompile(`(?i)example|dummy|fake|sample|placeholder|your|demo|changeme|passw|p4ss|[-_]test|test[-_]|1234567|abcdef|a1b2c3|xxxx|zdWIiOiIxMjM0NTY3ODkw`) // the last is the JSON web token of every manual

// anExample is a token of a manual: with a word like that in it, or with few different characters.
func anExample(t string) bool {
	seen := map[rune]bool{}
	for _, c := range t[4:] {
		seen[c] = true
	}
	return len(seen) < 9 || !strings.HasPrefix(t, "AKIA") && !strings.ContainsAny(t[4:], "0123456789") || madeForDocs.MatchString(t)
}

// surely says of a field that is named like a login that it does hold one.
func surely(name, value string) bool {
	if formOf(value, true, func(_, _ string) bool { return false }) != "" || isKeyIn(value) {
		return true
	}
	switch plain := plainName(name); {
	case strings.HasSuffix(plain, "authorization"):
		at := scheme.FindString(value)
		if strings.HasPrefix(strings.ToLower(at), "basic") {
			return basic(value[len(at):])
		}
		return at != "" && strong(value[len(at):])
	case plain == "cookie" || plain == "cookies" || plain == "setcookie":
		for i, pair := range strings.Split(value, ";") {
			if k, v, ok := strings.Cut(pair, "="); ok && !anybodys.MatchString(strings.TrimSpace(k)) && strong(strings.TrimSpace(v)) {
				return true
			}
			if i == 0 && plain == "setcookie" {
				break
			}
		}
	case plain == "xapikey" || plain == "xauthtoken":
		return strong(value)
	case strings.HasSuffix(plain, "secretaccesskey"):
		return awsSecret.MatchString(value) && strong(value)
	}
	return false
}

var (
	anybodys  = regexp.MustCompile(`^(?:__cf_bm|_cfuvid|__cfruid|__cflb|GeoIP|AWSALB|AWSALBCORS|_ga(?:_\w+)?|_gid|_gcl_au|_fb[pc]|__utm\w|_hj\w+|ajs_anonymous_id|OptanonConsent|OptanonAlertBoxClosed|CookieConsent|euconsent-v2)$`) // a site gives these to every visitor
	awsSecret = regexp.MustCompile(`^[A-Za-z0-9/+]{40}$`)
)

// inPieces is a value put together from words and numbers: next-page-2026, apiKeyForTenant2, 2026-report-q3final-v2b.
func inPieces(v string) bool {
	return pieces.MatchString(v) || inRow.MatchString(v) && len(numbers.FindAllString(v, 2)) < 2 // random ones have more
}

var (
	pieces  = regexp.MustCompile(`^(?:(?:(?:[A-Za-z][a-z]*|[A-Z]+|[0-9]+)(?:[-_.]|$))+|[a-z0-9]{1,7}(?:[-_.][a-z0-9]{1,7}){2,})$`)
	inRow   = regexp.MustCompile(`^(?:(?:[A-Z]?[a-z]{2,}|[0-9]+)[-_.]?)+,?$`)
	numbers = regexp.MustCompile(`[0-9]+`)
)

// strong is a value that nobody writes by hand: long, with letters and digits, and not put together from words and numbers.
func strong(v string) bool {
	if i := strings.IndexAny(v, " \t\r\n\"'"); i >= 0 {
		v = v[:i]
	}
	seen := map[rune]bool{}
	for _, c := range v {
		seen[c] = true
	}
	return len(v) >= 16 && len(seen) >= 8 && looksMade(v) && !madeForDocs.MatchString(v) && !inPieces(v) && !noLogin("password", v) && !filledIn.MatchString(v) && !isCode(v, "") && !shellVar.MatchString(v) && !program.MatchString(v)
}

// basic is NAME:PASSWORD in base64.
func basic(v string) bool {
	if i := strings.IndexAny(v, " \t\r\n\"'"); i >= 0 {
		v = v[:i]
	}
	b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(v, "="))
	_, pass, ok := strings.Cut(string(b), ":")
	return err == nil && ok && looksMade(pass) && !madeForDocs.MatchString(pass) && !noLogin("password", pass)
}

var (
	keyOf     = regexp.MustCompile(`(?i)(?:^\s*(?:export +|set +|- +|(?:const|let|var|ENV) +|//\S+:)?|["'])[\w.-]*(?:token|key|secret|password|_pat|access_?key_?id)["']?\s*[:=]\s*["']?([\w.-]{20,})["']?\s*(?:$|[,;}#])`)
	keyBegins = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----(?:\\[nr]|[\s"'\\,;+.)])*$`)
	keyInLine = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----(?:\\+[nr]|\\u000[aAdD]|\s)*([A-Za-z0-9+/]{40,})(\.\.|…)?`)
	keyGoesOn = regexp.MustCompile(`^[\s>#*/"'|+.-]*([A-Za-z0-9+/=]{40,})(?:\\[nr]|["'\\,;+)\s]|["'\s]\.)*$`)
	cookieRow = regexp.MustCompile(`^(?:#HttpOnly_)?\.?[\w-]+(?:\.[\w-]+)*\t(?:TRUE|FALSE)\t/[^\t]*\t(?:TRUE|FALSE)\t[0-9.]*\t[^\t]+\t(\S+)`)
	handedOn  = regexp.MustCompile(`(?:^|\s)(?:-[A-Za-z]{0,6}H|--header|(-b|--cookie))[\s=]*\$?\\?["']([^"'\\\r\n]*)`) // curl, as a browser copies it
	headLine  = regexp.MustCompile(`^\s*([A-Za-z-]+)\s*:\s*(.*)$`)
	authOf    = regexp.MustCompile(`(?:^\s*(?://\S*:)?_|["'])auth["']?\s*[:=]\s*["']?([A-Za-z0-9+/]{12,}={0,2})`)
	keyData   = regexp.MustCompile(`client-key-data["']?\s*:\s*["']?LS0tLS1CRUdJTi[A-Za-z0-9+/]{40,}`)
	nameValue = regexp.MustCompile(`(?i)["']?name["']?\s*:\s*["'][\w.-]*(?:token|key|secret|password|_pat)["']\s*,\s*["']?value["']?\s*:\s*["']([\w.-]{20,})["']`)
	withPass  = regexp.MustCompile(`[a-z][a-z0-9+.-]{1,20}://[^/\s:@"'<>]*:([^@/\s"'<>]{8,})@[\w[]`)
	nearby    = regexp.MustCompile(`@(?:localhost|127\.|\[?::1)`)
	keyHead   = regexp.MustCompile(`^[\s>#*/"'|+-]*(?:$|[A-Z][A-Za-z-]+: )`) // Proc-Type: ..., Version: ..., or nothing
)

// realKey says that this is what a key looks like, and no line of xxxx, a path or a hash.
func realKey(b string) bool {
	seen := map[rune]bool{}
	for _, c := range b {
		seen[c] = true
	}
	return len(seen) >= 12 && strings.ToLower(b) != b && strings.ToUpper(b) != b && !strings.Contains(strings.ToLower(b), "xxxx")
}

func isKeyIn(text string) bool {
	if !strings.Contains(text, "PRIVATE KEY") {
		return false
	}
	m := keyInLine.FindStringSubmatch(text)
	return m != nil && m[2] == "" && realKey(m[1])
}

func keyFollows(line string) bool {
	m := keyGoesOn.FindStringSubmatch(line)
	return m != nil && realKey(m[1])
}

const longLine = 4 << 20 // one that is longer is no command and no list of settings, and the rules for those are slow

// knownIn looks for a login that needs no name to be known, in a file of any format but a binary one.
func knownIn(file string, let func(name, value string, sure bool) bool) (string, error) {
	pass := func(name, value string) bool { return let(name, value, true) }
	said := func(name, value string) bool { return let(name, value, name == "private key") }
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	if head, _ := r.Peek(8192); bytes.IndexByte(head, 0) >= 0 {
		return "", nil
	}
	for began, n := 0, 0; ; n++ {
		line, err := r.ReadString('\n')
		if n == 0 {
			line = strings.TrimPrefix(line, "\ufeff")
		}
		if formOf(line, false, func(_, _ string) bool { return false }) != "" { // few lines have one, and what follows is slow
			for _, m := range append(keyOf.FindAllStringSubmatch(line, -1), nameValue.FindAllStringSubmatch(line, -1)...) { // GITHUB_TOKEN=..., "slack_key": "..."
				if label := formOf(m[1], false, pass); label != "" {
					return label, nil
				}
			}
			if label := formOf(line, false, said); label != "" {
				return label, nil
			}
		}
		if began > 0 {
			if began--; keyFollows(line) && !pass("private key", "") {
				return "private key", nil
			} else if !keyHead.MatchString(strings.TrimRight(line, "\r\n")) {
				began = 0
			}
		}
		if strings.Contains(line, "PRIVATE KEY") {
			if isKeyIn(line) && !pass("private key", "") {
				return "private key", nil
			}
			if keyBegins.MatchString(line) {
				began = 6
			}
		}
		if len(line) <= longLine {
			if name := inTools(line, pass, said); name != "" {
				return name, nil
			}
		}
		if errors.Is(err, io.EOF) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
	}
}

// inTools looks for a login in the way a tool writes or takes it. said is asked about what can also stand in a text.
func inTools(line string, pass, said func(name, value string) bool) string {
	if strings.Contains(line, "://") && strings.Contains(line, "@") {
		if m := inURL.FindStringSubmatch(line); m != nil && looksMade(m[1]) && !madeForDocs.MatchString(m[1]) && !nearby.MatchString(line) && !noLogin("password", m[1]) && !filledIn.MatchString(m[1]) && !pass("password", m[1]) {
			return "password"
		}
		for _, m := range withPass.FindAllStringSubmatch(line, -1) {
			if strong(m[1]) && !said(inAnAddress, m[1]) {
				return inAnAddress
			}
		}
	}
	if strings.Contains(line, "curl") {
		if m := curlUser.FindStringSubmatch(withoutMarkup(line)); m != nil && strong(m[1]) && !pass("password", m[1]) {
			return "password"
		}
	}
	if strings.Contains(line, "H ") || strings.Contains(line, "-H") || strings.Contains(line, "--header") || strings.Contains(line, "-b") || strings.Contains(line, "--cookie") {
		for _, m := range handedOn.FindAllStringSubmatch(line, -1) {
			name, value := "cookie", m[2]
			if m[1] != "" && !strings.Contains(line, "curl") && !strings.HasPrefix(strings.TrimSpace(line), m[1]) { // git checkout -b
				continue
			}
			if m[1] == "" {
				h := headLine.FindStringSubmatch(m[2])
				if h == nil {
					continue
				}
				name, value = h[1], h[2]
			}
			if surely(name, value) && !pass(name, value) {
				return name
			}
		}
	}
	if strings.Contains(line, "auth") {
		if m := authOf.FindStringSubmatch(line); m != nil && basic(m[1]) && !pass("auth", m[1]) {
			return "auth"
		}
	}
	if strings.Contains(line, "client-key-data") && keyData.MatchString(line) && !pass("private key", "") {
		return "private key"
	}
	if strings.Contains(line, "\tTRUE\t") || strings.Contains(line, "\tFALSE\t") {
		if m := cookieRow.FindStringSubmatch(line); m != nil && strong(m[1]) && !pass(cookieFile, m[1]) {
			return cookieFile
		}
	}
	return ""
}

// checkMaybe says at every check what may be a login and was stored.
func (s *Source) checkMaybe(r *Report, all []*arrival) {
	n, fields := 0, []string{}
	for _, a := range all { // void ones too, while the bytes are there
		if len(a.MayHold) == 0 {
			continue
		}
		if _, err := os.Stat(a.dir + "/files"); a.void && err != nil {
			continue
		}
		n++
		for _, f := range a.MayHold {
			if !slices.Contains(fields, f) {
				fields = append(fields, f)
			}
		}
	}
	if n == 0 {
		return
	}
	some, more := fields[:min(5, len(fields))], ""
	if len(fields) > len(some) {
		more = " and more"
	}
	r.note("named like a login, and stored: arrivals: %d; fields: %s%s. keep ls %s --arrivals shows which; when one is real, SECURITY.md says how to take it out", n, strings.Join(some, ", "), more, s.Name)
}
