package secret

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// named finds NAME=value, NAME: value and "NAME": "value" anywhere in an argument, also in a script or an address.
var named = regexp.MustCompile(`([A-Za-z][A-Za-z0-9_-]{2,40})["']?[ \t]*([:=])[ \t]*(["']?)(?:(?i:bearer|basic|token|api-?key|bot|ssws|oauth)[ \t]+)?`)

var (
	upTo      = regexp.MustCompile(`^[^\s"']*`)
	upToQuote = regexp.MustCompile(`^[^"'\r\n]*`)                                  // what is quoted, and a Cookie header, is one value, spaces and all
	userOnly  = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://([^/\s:@"']{16,})@`) // a token in the place of a name
	userFlag  = regexp.MustCompile(`^(-u|--user|--proxy-user|-a|--auth)(?:=|$)|^(-u)[^-=]`)
	joinedU   = regexp.MustCompile(`^-[A-Za-z]{1,6}([ub])$`)                                                                             // curl -su, -sb
	asUser    = regexp.MustCompile(`://([^/\s:@"']{12,}):[^@/\s"']{0,7}@`)                                                               // https://KEY:@host, https://KEY:x@host
	called    = regexp.MustCompile(`^(?:os\.(?:environ|getenv)|process\.env|getpass)\b`)                                                 // password = os.environ[...]
	dotted    = regexp.MustCompile(`^\.?[A-Za-z_]+(?:\.[A-Za-z_]+)*[(\[]|^(?:\.[A-Za-z_][A-Za-z_.]*|[A-Za-z_]+\.[A-Za-z_.]+)[,;)}\]]*$`) // pad_token = tokenizer.eos_token
	shellVar  = regexp.MustCompile(`^\$(?:[A-Z_][A-Z0-9_]*|[A-Za-z_]+)[;,)&|}\]]*$|^\$[A-Za-z_][A-Za-z0-9_]*[;)&|]+$`)                   // $DB_PASS; in a script
	ending    = regexp.MustCompile(`(?:password|passwd|token|secret|apikey|accesskey|secretkey|privatekey|oauth2bearer)$`)
	paging    = regexp.MustCompile(`^(?:page|next|nextpage|start|starting|continuation|pagination|cursor|pad|eos|bos|sync|max|min|client|clientrequest|resume)token$`) // where to go on, or how to do it once
	inAddress = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^/\s:@"']*:([^@/\s"']+)@`)
)

// In gives the name of the first listed field that the command line gives a value, or "". It never changes the line.
func In(command []string) string {
	for _, arg := range command {
		if isKeyIn(arg) {
			return "private key"
		}
		if label := Form(arg); label != "" {
			return label
		}
	}
	return findLogin(command)
}

func findLogin(command []string) string {
	holds := func(name, value string) bool {
		if plain := plainName(name); !Field(name) && ending.MatchString(plain) && !paging.MatchString(plain) && strings.Trim(value, "0123456789") != "" {
			if dotted.MatchString(value) {
				return false
			}
			if name = "password"; strings.HasSuffix(plain, "token") { // GITHUB_TOKEN, PGPASSWORD
				name = "token"
			}
		}
		if called.MatchString(value) || shellVar.MatchString(value) {
			return false
		}
		filled := strings.HasPrefix(value, "$(") || strings.HasPrefix(value, "`") // up to the first space of it
		return Field(name) && len(value) >= shortest && !filled && !filledIn.MatchString(value) && !noLogin(name, value)
	}
	key := func(user, pass string) bool { // a key in the place of a name, as many services take it
		return len(user) >= 12 && len(pass) < shortest && !strings.Contains(user, "@") && strings.ContainsAny(user, "0123456789") && strings.Trim(user, "0123456789") != "" && holds("token", user)
	}
	var words []string
	unescape := strings.NewReplacer(`\"`, `"`, `\'`, `'`) // sh -c "... \"password\": ..."
	for _, arg := range command {
		arg = unescape.Replace(arg)
		for _, m := range inAddress.FindAllStringSubmatch(arg, -1) {
			if holds("password", m[1]) {
				return "password in an address"
			}
		}
		for _, m := range userOnly.FindAllStringSubmatch(arg, -1) {
			if strings.ContainsAny(m[1], "0123456789") && holds("token", m[1]) {
				return "token in an address"
			}
		}
		for _, m := range asUser.FindAllStringSubmatch(arg, -1) {
			if key(m[1], "") {
				return "token in an address"
			}
		}
		for _, m := range named.FindAllStringSubmatchIndex(arg, -1) {
			if m[0] > 0 && isWordByte(arg[m[0]-1]) {
				continue
			}
			name, value := arg[m[2]:m[3]], upTo.FindString(arg[m[1]:])
			if m[6] < m[7] || arg[m[4]:m[5]] == ":" && strings.Contains(plainName(name), "cookie") {
				value = strings.TrimSpace(upToQuote.FindString(arg[m[1]:]))
			}
			if m[0] > 0 && arg[m[0]-1] == '\\' && strings.IndexByte("nrt", name[0]) >= 0 && holds(name[1:], value) { // printf 'x\npassword: ...'
				return name[1:]
			}
			if holds(name, value) {
				return name
			}
		}
		words = append(words, strings.Fields(arg)...) // one by one, also inside sh -c '...'
	}
	if name := toolLogin(words, holds); name != "" {
		return name
	}
	httpie := slices.ContainsFunc(words, func(w string) bool { return slices.Contains([]string{"http", "https", "xh"}, filepath.Base(w)) })
	for _, list := range [][]string{command, words} {
		for i, flag := range list { // NAME:PASSWORD, in the next word or in this one
			if m := joinedU.FindStringSubmatch(flag); m != nil && of(list, i, "curl") {
				flag = "-" + m[1]
			}
			m := userFlag.FindStringSubmatch(flag)
			if m == nil || (m[1] == "-a" || m[1] == "--auth") && !httpie {
				continue
			}
			value := strings.TrimPrefix(flag, m[1]+m[2])
			if value == "" && i+1 < len(list) {
				value = list[i+1]
			}
			user, pass, two := strings.Cut(strings.Trim(strings.TrimPrefix(value, "="), `"'`), ":")
			// not 1000:1000, postgres:postgres or https://...
			if pass != user && !strings.HasPrefix(pass, "/") && strings.Trim(pass, "0123456789") != "" && holds("password", pass) {
				return "password after " + m[1] + m[2]
			}
			if two && (of(list, i, "curl") || httpie) && key(user, pass) {
				return "token after " + m[1] + m[2]
			}
		}
		for i := 0; i+1 < len(list); i++ {
			flag, value := list[i], strings.Trim(list[i+1], `"'`)
			if !strings.HasPrefix(flag, "-") || strings.HasPrefix(value, "-") {
				continue
			}
			if m := joinedU.FindStringSubmatch(flag); m != nil && of(list, i, "curl") {
				flag = "-" + m[1]
			}
			name := strings.TrimLeft(flag, "-")
			_, after, pair := strings.Cut(value, "=")
			switch {
			case flag == "-b" || strings.Contains(plainName(name), "cookie"): // name=value, or a file that has them
				if pair && holds("cookie", after) {
					return "cookie after " + flag
				}
			case strings.HasPrefix(value, "id="): // docker: --secret id=npm,src=file
			case holds(name, value):
				if _, err := os.Stat(value); err != nil { // a file is what the command should read it from
					return name
				}
			}
		}
	}
	return ""
}

// of says that a word belongs to a call of that program: it stands before it, in the same command.
func of(words []string, i int, tool string) bool {
	for i--; i >= 0 && !strings.ContainsAny(words[i], "|;") && words[i] != "&&" && words[i] != "&"; i-- {
		if filepath.Base(strings.Trim(words[i], `"'`)) == tool {
			return true
		}
	}
	return false
}

// tools are common programs that take a password by a switch that says so nowhere.
var tools = map[string]string{"mysql": "-p", "mysqldump": "-p", "mysqladmin": "-p", "mariadb": "-p", "sshpass": "-p", "docker": "-p", "podman": "-p", "helm": "-p", "redis-cli": "-a"}

// toolLogin looks at the words after each such program, up to the end of that command.
func toolLogin(words []string, holds func(name, value string) bool) string {
	for i, w := range words {
		tool := filepath.Base(strings.Trim(w, `"'`))
		flag := tools[tool]
		if flag == "" {
			continue
		}
		rest := words[i+1:]
		if end := slices.IndexFunc(rest, func(w string) bool { return strings.ContainsAny(w, "|;&") }); end >= 0 {
			rest = rest[:end]
		}
		if at := slices.Index(rest, "login"); (tool == "docker" || tool == "podman" || tool == "helm") && at != 0 && (at != 1 || rest[0] != "registry") {
			continue // there -p is a port or something else
		}
		for k, x := range rest {
			value, ok := strings.CutPrefix(x, flag)
			if ok && value == "" && !strings.HasPrefix(tool, "m") && k+1 < len(rest) { // mysql takes it only in the same word
				value = rest[k+1]
			}
			if ok && holds("password", strings.Trim(value, `"'`)) {
				return "password after " + tool + " " + flag
			}
		}
	}
	return ""
}

func isWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
