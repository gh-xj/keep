package store

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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

func isCredentialName(s string) bool {
	return credentialNames[strings.NewReplacer("-", "", "_", "", " ", "").Replace(strings.ToLower(s))]
}

const shortest = 8 // a value shorter than this is a word, a flag or a count

var assigned = regexp.MustCompile(`^\s*(?:export\s+)?["']?([A-Za-z][A-Za-z_-]{2,30})["']?\s*[:=]\s*["']?([^\s"']{8,})`)

// code is a value that stands for a login and is none: what a program or a manual writes there.
// client_secret=os.getenv("X"), api_key=self.api_key, token: ${TOKEN}, password=your_password
var code = regexp.MustCompile(`^(?:[A-Za-z_.]+[(\[]|\$[({]|\$[A-Za-z_]+[,;)]*$|<[^>]*>|\{\{|(?i:your[_-]|process\.env\.))`)

// blank is what a manual puts in the place of a login: xxxx-xxx-xxx
var blank = regexp.MustCompile(`^[xX-]+$`)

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
	return blank.MatchString(value) || code.MatchString(value)
}

// credentialIn gives the name of the first listed field that holds a value, or "".
func credentialIn(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<16)
	head, _ := r.Peek(8192)
	if bytes.IndexByte(head, 0) >= 0 {
		return "", nil // binary: not read, and the documents say so
	}
	if t := string(head); strings.HasPrefix(t, "# Netscape HTTP Cookie File") || strings.HasPrefix(t, "# HTTP Cookie File") {
		return "cookie file", nil
	}
	if t := bytes.TrimLeft(head, " \t\r\n\ufeff"); len(t) > 0 && (t[0] == '{' || t[0] == '[') {
		if name, ok := credentialInJSON(r); ok || name != "" {
			return name, nil
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return "", err
		}
		r.Reset(f)
	}
	return credentialInText(r)
}

// credentialInJSON walks the fields of one or many JSON values. ok is false when the text is not JSON after all.
func credentialInJSON(r io.Reader) (name string, ok bool) {
	type level struct {
		object, value bool // inside an object; the next token is a value
		key, named    string
		held          bool // a "value" of 8 or more characters was seen in this object
	}
	d := json.NewDecoder(r)
	d.UseNumber()
	var stack []level
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) {
			return "", true
		}
		if err != nil {
			return "", false
		}
		var top *level
		if len(stack) > 0 {
			top = &stack[len(stack)-1]
		}
		if delim, is := t.(json.Delim); is {
			if delim == '{' || delim == '[' {
				if top != nil && top.object {
					top.value = false
					if strings.Contains(strings.ToLower(top.key), "cookie") && isCredentialName(top.key) && d.More() {
						return top.key, true
					}
				}
				stack = append(stack, level{object: delim == '{'})
			} else {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if top == nil || !top.object {
			continue
		}
		s, isString := t.(string)
		if !top.value {
			top.key, top.value = s, true
			continue
		}
		top.value = false
		if !isString {
			continue
		}
		held := len(s) >= shortest && !blank.MatchString(s)
		if held && isCredentialName(top.key) {
			return top.key, true
		}
		// {"name": "Cookie", "value": "..."} as browsers export it
		if top.key == "name" {
			top.named = s
		}
		if top.key == "value" && held {
			top.held = true
		}
		if top.held && isCredentialName(top.named) {
			return top.named, true
		}
	}
}

func credentialInText(r *bufio.Reader) (string, error) {
	for n := 0; ; n++ {
		line, err := r.ReadString('\n')
		if m := assigned.FindStringSubmatchIndex(line); m != nil {
			if name := line[m[2]:m[3]]; isCredentialName(name) && !isCode(line[m[4]:m[5]], line[m[5]:]) {
				return name, nil
			}
		}
		if n == 0 { // the header of a table
			for _, c := range strings.FieldsFunc(line, func(c rune) bool { return c == ',' || c == ';' || c == '\t' }) {
				if c = strings.Trim(c, " \"'\r\n\ufeff"); isCredentialName(c) && strings.ContainsAny(line, ",;\t") {
					return c, nil
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			return "", err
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
