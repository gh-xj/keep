package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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

// longer is a name that ends like a login: openai_api_key, disposable_login_token, X-Auth-Token, PGPASSWORD. Not every
// name with token or secret at its end: file_token, next_page_token and the like are the number of a thing or a place.
var longer = regexp.MustCompile(`(?:(?:access|refresh|auth|session|login|bearer|api)token|apikey|accesskey|secretkey|privatekey|clientsecret|password|passwd)$`)

// program is what stands there in a program or a setting and is no value: conf.v2.key, get_key2(x), db/creds/app1, CLIENT2_SECRET.
// The parts of a name are short; those of a JWT are not.
var program = regexp.MustCompile(`^[&*]?[A-Za-z_]\w{0,39}(?:\.[A-Za-z_]\w{0,39})*(?:[(\[]|\.[A-Za-z_]\w{0,39}[,;)}\]]*$)|^[a-z0-9_.-]+(?:/[a-z0-9_.-]+)+$|^[A-Z]+[0-9]?(?:_(?:[A-Z]+[0-9]?|[0-9]{1,2}))+[,;)}\]]*$|^[A-Za-z_][\w.]*\?\.[A-Za-z_][\w.?]*[,;)}\]]*$|^` + "`[^`]*`" + `[,;)}\]]*$|^string[0-9]+$`)

const shortest = 8 // a value shorter than this is a word, a flag or a count

var (
	listed = regexp.MustCompile(`^\s*-\s+["']?([A-Za-z][A-Za-z_-]{2,30})["']?\s*:\s*["']?([^\s"']{8,})["']?\s*$`) // - password: ..., in YAML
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

// workTree gives the git work tree a folder is in, or "".
func workTree(folder string) string {
	for d := resolved(folder); ; d = filepath.Dir(d) { // git sees the folder a link leads to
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
	real := resolved(folder) // and takes no path that goes through a link
	paths = slices.Clone(paths)
	for i, p := range paths {
		if rest, ok := strings.CutPrefix(p, folder); ok {
			paths[i] = real + rest
		}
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

// gitElsewhere gives the repository of the work tree a folder is in, when that is a folder which is not on this computer: a
// .git that is a file and came here with a synced folder. Then git answers nothing here, and nobody can commit here either.
// A repository that is here and does not answer is another matter.
func gitElsewhere(folder string) string {
	top := workTree(folder)
	if top == "" {
		return ""
	}
	i, err := os.Lstat(filepath.Join(top, ".git"))
	if err != nil || !i.Mode().IsRegular() {
		return ""
	}
	dir := gitDir(top)
	if _, err := os.Stat(dir); dir == filepath.Join(top, ".git") || !notThere(err) {
		return ""
	}
	return dir
}

// inPlainGit is asked for what is in the folder of a source. Where git cannot be used on this computer, the rules that keep
// wrote into a project answer for it, and only when they are the very same: whoever commits on another computer has them too.
func (s *Source) inPlainGit(paths []string) (int, error) {
	dir := ""
	if s.project {
		dir = gitElsewhere(s.Folder)
	}
	if dir == "" || len(paths) == 0 {
		return inPlainGit(s.Folder, paths)
	}
	s.noGit = ""
	rules := filepath.Join(s.Folder, ".gitignore")
	b, err := os.ReadFile(rules)
	i, none := os.Lstat(rules) // git follows no link there
	if err != nil || none != nil || !i.Mode().IsRegular() || string(b) != gitRules {
		return 0, fmt.Errorf("git cannot be used on this computer (%s is not here), and without it only the rules that keep wrote keep the originals out of git: %s", dir, s.outOfGit())
	}
	below := []string{s.arrivalsDir()} // rules further down would come before those
	for _, p := range paths {
		if rest, ok := strings.CutPrefix(p, s.arrivalsDir()+"/"); ok {
			n, _, _ := strings.Cut(rest, "/")
			below = append(below, filepath.Join(s.arrivalsDir(), n))
		}
	}
	slices.Sort(below)
	for _, d := range slices.Compact(below) {
		if _, err := os.Lstat(filepath.Join(d, ".gitignore")); !notThere(err) {
			return 0, fmt.Errorf("git cannot be used on this computer (%s is not here), and %s may let originals into git: keep did not put it there", dir, filepath.Join(d, ".gitignore"))
		}
	}
	s.noGit = fmt.Sprintf("git cannot be used on this computer (%s is not here), so keep went by the rules in %s, which are whole", dir, rules)
	return 0, nil
}
