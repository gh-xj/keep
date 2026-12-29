package secret

import (
	"net/url"
	"regexp"
	"strings"
)

var loginish = regexp.MustCompile(`(?i)tok|sig|key|auth|secret|pass|cred|sess|code|state|nonce|ticket`)

// Sounds says that a name, of a parameter or a switch, sounds like that of a login. It is a wider net than Field.
func Sounds(name string) bool { return loginish.MatchString(name) }

// InPath says that a part of the path of an address may be a login: long, and made up.
func InPath(part string) bool { return len(part) >= 20 && looksMade(part) && !inPieces(part) }

// CleanAddress takes out of a web address what may be a login: a name before the host, what follows #,
// and parameters that are long or sound like one. What is left still says which page it was.
func CleanAddress(a string) string {
	u, err := url.Parse(strings.TrimSpace(a))
	if err != nil || u.Scheme != "http" && u.Scheme != "https" {
		return a
	}
	u.User, u.Fragment, u.RawFragment = nil, "", ""
	var keep []string
	for _, p := range strings.Split(u.RawQuery, "&") {
		if k, v, _ := strings.Cut(p, "="); p != "" && len(v) <= 40 && !Sounds(k) {
			keep = append(keep, p)
		}
	}
	u.RawQuery, u.ForceQuery = strings.Join(keep, "&"), false
	return u.String()
}
