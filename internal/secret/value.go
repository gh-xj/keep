package secret

import (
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

// Field is asked for every field there is, so the last letter, which is one of six, comes first.
func Field(s string) bool {
	if s == "" || s[len(s)-1] > ' ' && !strings.ContainsRune("nydtse-_", rune(s[len(s)-1]|0x20)) && s[len(s)-1] != '_' && s[len(s)-1] != '-' {
		return false
	}
	return credentialNames[plainName(s)]
}

const shortest = 8 // a value shorter than this is a word, a flag or a count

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

// scheme is what an Authorization header says before the login itself.
var scheme = regexp.MustCompile(`^(?i:bearer|basic|token|api-?key|bot|ssws|oauth)\s+["']?`)

// day is a date, with or without a time.
var day = regexp.MustCompile(`^\d{4}-\d\d(?:-\d\d\S*)?$`)

// place is an address or a file.
var place = regexp.MustCompile(`^[(<\[]*[A-Za-z][A-Za-z0-9+.-]+://|^(?:~|\.{1,2}|\$[A-Za-z_]\w*)/[\w./@+${}-]*[,;)\]]*$|^/(?:[a-z]+[0-9]?|Users|Volumes|Library|Applications|System)/[\w./@+${}~-]*[,;)\]]*$|^[A-Za-z]:\\[\w.\\-]*$|` + // a path
	`^(?:arn|vault|ssm|file|env):[\w./:#-]*$|^\$env:\w+[,;)]*$|^%\w+%$|` + // where it is kept
	`^[\w.-]*(?:\.{3,}|…|\*{4,})[\w-]*[,;.)]*$|^(?:[\w-]*[-_])?[xX]{4,}$|` + // cut short, or masked
	`^[\w./-]+\.(?:txt|json|ya?ml|toml|md|env|pem|key|html?|pdf)$`)

// looksMade says that a value looks as if a machine or a careful person had made it up: no word, date or address.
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
