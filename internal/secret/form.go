// Package secret knows what a login looks like: on a command line, in a note, in an address. It knows nothing of a source.
package secret

import (
	"regexp"
	"slices"
	"strings"
)

// keep writes the command line of run and every note down itself, so there it looks for a login first. What it is handed it does not
// search: that is for a scanner of what is stored.

// form is a token that says by itself what it is.
type form struct {
	label string
	has   []string // one of these is in it, which is quick to look for
	re    *regexp.Regexp
}

func alone(body string) *regexp.Regexp {
	return regexp.MustCompile(`(?:^|[^A-Za-z0-9_-]|\\[nrt]|%[0-9A-Fa-f]{2}|\\u[0-9A-Fa-f]{4})(` + body + `)(?:$|[^A-Za-z0-9_-])`)
}

var forms = []form{
	{"github token", []string{"ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_"}, alone(`gh[pousr]_[A-Za-z0-9]{36,251}|github_pat_[A-Za-z0-9]{20,}_[A-Za-z0-9]{40,}`)},
	{"gitlab token", []string{"glpat-"}, alone(`glpat-[A-Za-z0-9_-]{20,}(?:\.[a-z0-9.]+)?`)},
	{"api key", []string{"sk-"}, alone(`sk-(?:ant|proj|svcacct|admin|or-v1)-[A-Za-z0-9_-]{32,}|sk-[A-Za-z0-9]{32,}`)},
	{"slack token", []string{"xox"}, alone(`xox[abeoprs]-[A-Za-z0-9-]{20,}`)},
	{"aws access key", []string{"AKIA", "ASIA"}, alone(`(?:AKIA|ASIA)[A-Z0-9]{16}`)},
	{"stripe key", []string{"k_live_"}, alone(`[sr]k_live_[A-Za-z0-9]{20,}`)},
	{"npm token", []string{"npm_"}, alone(`npm_[A-Za-z0-9]{36}`)},
	{"hugging face token", []string{"hf_"}, alone(`hf_[A-Za-z0-9]{34}`)},
	{"sendgrid key", []string{"SG."}, alone(`SG\.[A-Za-z0-9_-]{22}\.[A-Za-z0-9_-]{43}`)},
	{"google token", []string{"ya29."}, alone(`ya29\.[A-Za-z0-9_-]{30,}`)},
	{"private key", []string{"AGE-SECRET-KEY-1"}, alone(`AGE-SECRET-KEY-1[A-Z0-9]{58}`)},
	{"google api key", []string{"AIza"}, alone(`AIza[A-Za-z0-9_-]{35}`)},
	{"json web token", []string{"eyJ"}, alone(`eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{16,}`)},
}

// Form gives the known form of a token in a text.
func Form(text string) string {
	for _, f := range forms {
		if !slices.ContainsFunc(f.has, func(h string) bool { return strings.Contains(text, h) }) {
			continue
		}
		for from := 0; ; {
			m := f.re.FindStringSubmatchIndex(text[from:])
			if m == nil {
				break
			}
			if t := text[from+m[2] : from+m[3]]; !anExample(t) {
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

// inPieces is a value put together from words and numbers: next-page-2026, apiKeyForTenant2, 2026-report-q3final-v2b.
func inPieces(v string) bool {
	return pieces.MatchString(v) || inRow.MatchString(v) && len(numbers.FindAllString(v, 2)) < 2 // random ones have more
}

var (
	pieces  = regexp.MustCompile(`^(?:(?:(?:[A-Za-z][a-z]*|[A-Z]+|[0-9]+)(?:[-_.]|$))+|[a-z0-9]{1,7}(?:[-_.][a-z0-9]{1,7}){2,})$`)
	inRow   = regexp.MustCompile(`^(?:(?:[A-Z]?[a-z]{2,}|[0-9]+)[-_.]?)+,?$`)
	numbers = regexp.MustCompile(`[0-9]+`)
)

var (
	keyInLine = regexp.MustCompile(`-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY(?: BLOCK)?-----(?:\\+[nr]|\\u000[aAdD]|\s)*([A-Za-z0-9+/]{40,})(\.\.|…)?`)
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
