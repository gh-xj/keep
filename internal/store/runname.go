package store

import (
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gh-xj/keep/internal/secret"
)

// What a command prints is named by what the command is about: the program, the script, the host of an address, the files asked about. The name
// is written into SHA256SUMS, so it goes into git, where the command line itself never is. So nothing else of the line is in it: a
// word searched for can be a person or an amount, an argument a password, and the path of an address lets in whoever has it. The hash tells such commands apart.

const longestRun = 60 // bytes, without the hash

var (
	webAddress = regexp.MustCompile(`https?://[^\s"'<>|;)]+`)
	redirect   = regexp.MustCompile(`^[0-9]*&?[<>]`)
	inQuotes   = regexp.MustCompile(`["']([^"'\s]{1,200})["']`)
	notAsked   = []string{"-x", "--proxy", "-e", "--referer", "--preproxy"} // the address behind these is not the page
	// Tools that search, and those switches of one letter with a value in the next word.
	searchers = map[string]string{"grep": "ABCmdDf", "egrep": "ABCmdDf", "fgrep": "ABCmdDf", "zgrep": "ABCmdDf", "rg": "ABCMmdfgtTjrE", "rga": "ABCMmdfgtTjrE", "ag": "ABCGmp", "ack": "ABCm"}
)

// aPath gives what a file or folder is called, or "" when there is none.
func aPath(w string) string {
	if w == "" || strings.HasPrefix(w, "/dev/") || strings.HasPrefix(w, "/proc/") {
		return ""
	}
	if _, err := os.Stat(w); err != nil {
		return ""
	}
	return slug(path.Base(slash(w)))
}

// aHost names an address by its host, and by nothing else in it.
func aHost(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return slug(strings.TrimPrefix(u.Hostname(), "www."))
}

// about gives the words that a name is made of.
func about(command []string) (words []string) {
	for len(command) > 1 && (envSetting.MatchString(command[0]) || slices.Contains([]string{"env", "nohup", "time", "command", "exec"}, filepath.Base(command[0])) && !strings.HasPrefix(command[1], "-")) {
		command = command[1:]
	}
	if len(command) == 0 {
		return nil
	}
	tool, rest := filepath.Base(command[0]), command[1:]
	if len(rest) > 0 && tool == "git" && rest[0] == "grep" {
		tool, rest = "grep", rest[1:]
	}
	shell := codeGiven[tool] == shellCode && tool != ""
	if script := scriptOf(command); script != "" { // which program reads it says nothing
		words = append(words, slug(filepath.Base(script)))
		if i := slices.Index(command, script); i >= 0 {
			rest = command[i+1:]
		}
	} else if words = append(words, slug(tool)); interpreter.MatchString(tool) {
		if i := slices.IndexFunc(rest, func(w string) bool { return codeGiven[strings.TrimRight(tool, "0123456789.")].MatchString(w) }); i >= 0 && i+1 < len(rest) {
			code := rest[i+1]
			switch {
			case shell:
				if inner := about(firstCommand(code)); len(inner) > 0 {
					return inner
				}
			case !strings.HasSuffix(rest[i], "m"):
				words = append(words, inCode(code)...)
			}
			rest = rest[i+2:]
		}
	}
	for i, w := range rest { // the host first, wherever its address stands
		if strings.HasPrefix(w, "http://") || strings.HasPrefix(w, "https://") {
			if i == 0 || !slices.Contains(notAsked, rest[i-1]) {
				if p := aHost(w); p != "" {
					return append(words, p)
				}
			}
		}
	}
	valued, search := searchers[tool]
	if search {
		rest = withoutPattern(rest, valued) // also when a file is called so
	}
	for i, w := range rest {
		if len(words) >= 4 {
			break
		}
		if strings.HasPrefix(w, "-") || i > 0 && strings.HasPrefix(rest[i-1], "-") && secret.Sounds(rest[i-1]) {
			continue
		}
		if f := aPath(w); f != "" {
			words = append(words, f)
		}
	}
	return slices.DeleteFunc(words, func(w string) bool { return w == "" })
}

// withoutPattern takes out of the words for a tool like grep what it is to look for.
func withoutPattern(rest []string, valued string) (left []string) {
	given := false // by -e, or as the first word that is no switch
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		short := strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "--") && w != "-"
		switch {
		case w == "--":
			rest = rest[i+1:]
			if !given && len(rest) > 0 {
				rest = rest[1:]
			}
			return append(left, rest...)
		case w == "--regexp" || short && strings.HasSuffix(w, "e"):
			i++
			given = true
		case strings.HasPrefix(w, "--regexp="):
			given = true
		case short && strings.Contains(valued, w[len(w)-1:]):
			i++
		case strings.HasPrefix(w, "-") && w != "-":
		case !given:
			given = true
		default:
			left = append(left, w)
		}
	}
	return left
}

// inCode gives the first host or file that is written out in a program on the command line.
func inCode(code string) []string {
	if a := webAddress.FindString(code); a != "" {
		if p := aHost(a); p != "" {
			return []string{p}
		}
	}
	for _, m := range inQuotes.FindAllStringSubmatch(code, 50) {
		if f := aPath(m[1]); f != "" && strings.ContainsAny(m[1], "./") {
			return []string{f}
		}
	}
	return nil
}

// firstCommand gives the words of the first command in a line for a shell that says what it is about.
func firstCommand(code string) []string {
	var words []string
	word, open, quote, into := "", false, rune(0), false
	next := func() {
		if open && !redirect.MatchString(word) && (len(words) == 0 || !into) {
			words = append(words, word)
		}
		into = open && (word != "" && strings.Trim(word, "0123456789&<>") == "" && strings.ContainsAny(word, "<>"))
		word, open = "", false
	}
	says := func() bool { // moving somewhere and printing are not it; what is printed can be a login for the next one
		return len(words) > 0 && !slices.Contains([]string{"cd", "set", "export", "echo", "printf", "source", ".", "for", "while", "if", "do", "then", "trap", "umask", "sleep", "mkdir", "exit", "test", "[", "true", "read"}, words[0]) &&
			isProgram(words)
	}
	escaped := false
	for _, c := range code {
		switch {
		case escaped:
			word, open, escaped = word+string(c), true, false
		case c == '\\' && quote != '\'':
			escaped = true
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word += string(c)
			}
		case c == '\'' || c == '"':
			quote, open = c, true
		case c == '&' && strings.HasSuffix(word, ">"): // 2>&1
			word += "&"
		case strings.ContainsRune("|;&\n()", c):
			if next(); says() {
				return words
			}
			words = nil
		case c == ' ' || c == '\t':
			next()
		default:
			word, open = word+string(c), true
		}
	}
	if next(); !says() || quote != 0 {
		return nil
	}
	return words
}

// isProgram says that these words call something that is there, and are not a piece of a text.
func isProgram(words []string) bool {
	for len(words) > 0 && envSetting.MatchString(words[0]) {
		words = words[1:]
	}
	if len(words) == 0 {
		return false
	}
	_, err := exec.LookPath(words[0])
	return err == nil
}

// nameOfRun names what a command prints. The hash is of the whole command and of the folder it runs in, neither of which a name can
// say, so it is always there: without it another command would pass for a new version of this one.
func nameOfRun(command []string) string {
	name := strings.Join(about(command), "-")
	for len(name) > longestRun {
		_, n := utf8.DecodeLastRuneInString(name)
		name = name[:len(name)-n]
	}
	if name = strings.Trim(name, "-."); name == "" {
		name = "run"
	}
	return name + "-" + hashOfRun(command)[:shortRun] + ".txt"
}

const shortRun = 6

func hashOfRun(command []string) string {
	at, _ := os.Getwd()
	return hash([]byte(strings.Join(append([]string{at}, command...), "\x00")))
}

// sameRun gives the name that what this command printed has in that folder already, or the new one. The words in front of the hash
// change with the version of keep, and when a file that is asked about goes; the hash does not. It is short, so the record has to
// say that it was this command; where it was another one, more of the hash is taken.
func sameRun(all []*arrival, under, name string, command []string) string {
	whole, folder := hashOfRun(command), path.Dir(strings.TrimPrefix(path.Join(under, name), failedFolder+"/"))
	at, _ := os.Getwd()
	own := map[string]bool{} // the names there that could be of this command, and whether it alone has them
	var names []string       // the last used first
	for _, a := range slices.Backward(all) {
		for _, m := range a.Set {
			p := strings.TrimPrefix(m.Path, failedFolder+"/")
			base := path.Base(p)
			end := strings.TrimSuffix(base[strings.LastIndexByte(base, '-')+1:], ".txt")
			if path.Dir(p) != folder || len(end) < shortRun || !strings.HasPrefix(whole, end) || !strings.HasSuffix(base, "-"+end+".txt") {
				continue
			}
			mine := ranAs(a, m, at, command)
			if was, seen := own[base]; !seen {
				names, own[base] = append(names, base), mine
			} else {
				own[base] = was && mine
			}
		}
	}
	for _, n := range names {
		if own[n] {
			return n
		}
	}
	front := strings.TrimSuffix(name, whole[:shortRun]+".txt")
	for n := shortRun; n < len(whole); n *= 2 {
		if name = front + whole[:n] + ".txt"; !slices.ContainsFunc(names, func(x string) bool { return strings.EqualFold(x, name) }) {
			break
		}
	}
	return name
}

// ranAs says that this was printed by that command in that folder. What was handed over later has only a note of the command.
func ranAs(a *arrival, m Member, at string, command []string) bool {
	if a.Run == nil {
		line := make([]string, len(command))
		for i, w := range command {
			line[i] = ShellWord(w)
		}
		says := strings.Join(line, " ")
		return a.Notes["command"] == says || m.Notes["command"] == says
	}
	var asked []string // as a record gives it back, also what is not UTF-8
	b, err := json.Marshal(append([]string{at}, command...))
	if err != nil || json.Unmarshal(b, &asked) != nil {
		return false
	}
	return slices.Equal(a.Run.Command, asked[1:]) && (a.Run.Cwd == asked[0] || a.Run.Cwd == "")
}
