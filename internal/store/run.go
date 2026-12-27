package store

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// keep run does not fetch: it knows no site, no login and no retry. It runs what the caller hands
// over, as `cmd | keep put SOURCE --name NAME -` would, and writes down what a pipe cannot tell.

// Run says in record.json which command the files of this arrival are the output of, and how it ended.
type Run struct {
	Command  []string  `json:"command,omitempty"`
	Cwd      string    `json:"cwd,omitempty"`    // the folder it ran in; missing before 0.5.1
	Exit     int       `json:"exit"`             // -1 when a signal ended it
	Signal   string    `json:"signal,omitempty"` // such as "killed"
	TimedOut bool      `json:"timed_out,omitempty"`
	Stopped  string    `json:"stopped,omitempty"`   // keep was told to stop by this signal, and passed it on
	NoAnswer bool      `json:"no_answer,omitempty"` // it said that it went well, and printed nothing but something on standard error
	OK       []int     `json:"ok,omitempty"`        // the exit codes that whoever ran it takes for an answer; left out: 0
	MustSay  []string  `json:"must_say,omitempty"`  // what standard output had to have in it
	NotSaid  []string  `json:"not_said,omitempty"`  // and what of that it did not
	Script   *Script   `json:"script,omitempty"`    // the file with the commands, as it was before it ran
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
}

// Script is the file that was run. It is not in the set, so that nothing takes it for something that came in.
type Script struct {
	Path     string    `json:"path,omitempty"` // what it is called in the source; left out: too large, so its bytes are not kept
	Origin   string    `json:"origin"`
	Modified time.Time `json:"modified"`
	At       string    `json:"at,omitempty"`
	SHA256   string    `json:"sha256"`
	Bytes    int64     `json:"bytes"`
}

// Failed says that what the command printed is not to be taken for an answer. It works on no run too.
func (r *Run) Failed() bool {
	return r != nil && (!r.ended() || r.NoAnswer || len(r.NotSaid) > 0)
}

// ended says that it came to an end by itself, with a code that is an answer.
func (r *Run) ended() bool {
	return (r.Exit == 0 || slices.Contains(r.OK, r.Exit)) && r.Signal == "" && !r.TimedOut && r.Stopped == ""
}

// How says how a failed command ended.
func (r *Run) How() string {
	how := fmt.Sprintf("exit %d", r.Exit)
	if r.Signal != "" {
		how = "ended by signal " + r.Signal
	}
	if r.TimedOut {
		how += ", at its timeout"
	}
	if r.Stopped != "" {
		how += ", after keep was told to stop (" + r.Stopped + ")"
	}
	if r.NoAnswer {
		how += ", but it printed nothing, only something on standard error"
	}
	if len(r.NotSaid) > 0 {
		said := make([]string, len(r.NotSaid))
		for i, x := range r.NotSaid {
			said[i] = strconv.Quote(x)
		}
		how += ", and its output did not say " + strings.Join(said, " and ")
	}
	return how
}

type RunOptions struct {
	Command []string
	Name    string
	Under   string
	Covers  string
	Timeout time.Duration
	Notes   []string
	By      string
	MustSay []string // each has to be in standard output, or the command failed
	OK      []int    // exit codes that are an answer too

	NotALogin []string // as for put, and only for the script: neither the command line nor what it prints
}

// captured is what a command said, on its way into an arrival.
type captured struct {
	Run
	files  []input
	script *input // nil when there is none, or only its place and hash are kept
	waived *waivers
}

func (c *captured) record() *Run {
	if c == nil {
		return nil
	}
	return &c.Run
}

const stderrExt = ".stderr"

// Run runs a command and stores what it said, also when it failed. Everything that can be refused
// without the command is refused before it runs.
func (h *Home) Run(source string, o RunOptions) (*Record, error) {
	s, err := h.Open(source)
	if err != nil {
		return nil, err
	}
	name, err := s.canRun(h, &o)
	if err != nil {
		return nil, err
	}
	if field := loginIn(o.Command); field != "" {
		return nil, fmt.Errorf("the command line has a login in the field %q, and it would be written down with the output, so nothing was run and nothing was stored. Give it to the command another way, such as a file it reads or its environment", field)
	}
	if field := loginIn(o.MustSay); field != "" {
		return nil, fmt.Errorf("what --must-say looks for has a login in the field %q, and it would be written down with the output, so nothing was run and nothing was stored", field)
	}
	dir, err := os.MkdirTemp("", "keep-") // for this user only
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	c := &captured{Run: Run{Command: o.Command, OK: o.OK, MustSay: o.MustSay}}
	if err := c.takeScript(dir, name, o); err != nil {
		return nil, err
	}
	out, errOut := filepath.Join(dir, "stdout"), filepath.Join(dir, "stderr")
	if err := h.execute(&c.Run, o.Timeout, out, errOut); err != nil {
		return nil, err
	}
	said := &Said{}
	if said.Lines, said.Bytes, said.Blank, err = count(out); err == nil {
		said.Stderr, said.Quiet, err = firstLines(errOut)
	}
	if err == nil {
		c.NotSaid, err = notIn(out, o.MustSay)
	}
	if err != nil {
		return nil, fmt.Errorf("the command did run, but its output cannot be read: %w. %s", err, nothingStored)
	}
	c.NoAnswer = c.ended() && said.Blank && !said.Quiet
	const ran = "The command did run, and what it printed was not stored"
	for _, f := range []struct{ from, path, what string }{{out, name, "standard output"}, {errOut, name + stderrExt, "standard error"}} {
		if i, err := os.Stat(f.from); err != nil {
			return nil, fmt.Errorf("%w. %s", err, ran)
		} else if i.Size() == 0 && f.from == errOut {
			continue
		}
		if field, _, err := credentialIn(f.from, func(_, _ string) bool { return false }); err != nil {
			return nil, fmt.Errorf("%w. %s", err, ran)
		} else if field != "" {
			return nil, fmt.Errorf("the command did run, and the field %q in its %s holds a login credential. If it is none, write the output to a file and hand that over with keep put --not-a-login. %s", field, f.what, nothingStored)
		}
		c.files = append(c.files, input{from: f.from, path: f.path, piped: true})
	}
	r, err := h.Put(source, PutOptions{Under: o.Under, Covers: o.Covers, Notes: o.Notes, By: o.By, Partial: c.Failed(), NotALogin: o.NotALogin, run: c})
	if r == nil && err != nil {
		err = fmt.Errorf("the command did run. %w", err)
	}
	if r != nil {
		if r.good {
			said.Before = r.Set[0].Path
		}
		r.Said = said
		var refs []string
		for i, m := range r.Set {
			if m.Bytes > 0 && said.Read == "" {
				said.Read = r.Refs[i]
			}
			if m.Bytes > 0 && (i > 0 || !c.NoAnswer && len(c.NotSaid) == 0) { // an empty file is not to be copied as evidence, nor what is known to lack the answer
				refs = append(refs, r.Refs[i])
			}
		}
		r.Refs = refs
	}
	return r, err
}

// canRun checks what put would refuse, before anything is run.
func (s *Source) canRun(h *Home, o *RunOptions) (name string, err error) {
	if s.Kind == Rows {
		return "", ErrUsage{"run is for files; a rows source takes <object>.jsonl files, with put"}
	}
	name, ok := inside(o.Name)
	if !ok {
		return "", ErrUsage{"--name takes a name inside the source, such as page.txt"}
	}
	if len(o.Command) == 0 {
		return "", ErrUsage{"there is no command; keep run " + s.Name + " --name page.txt -- COMMAND ARGS..."}
	}
	if slices.Contains(o.MustSay, "") {
		return "", ErrUsage{"--must-say takes a text that has to be in the output; an empty one is in any. Nothing was run"}
	}
	for _, code := range o.OK {
		if code < 0 || code > 255 {
			return "", ErrUsage{fmt.Sprintf("--ok takes exit codes, 0 to 255, such as --ok 0,1; not %d. Nothing was run", code)}
		}
	}
	if len(o.OK) > 0 {
		o.OK = append(o.OK[:len(o.OK):len(o.OK)], 0) // it always is one
		slices.Sort(o.OK)
		o.OK = slices.Compact(o.OK)
	}
	if o.Timeout <= 0 {
		return "", ErrUsage{"--timeout takes a time above zero, such as 30s or 10m"}
	}
	under := ""
	if o.Under != "" {
		if under, err = underFolder(o.Under); err != nil {
			return "", err
		}
	}
	if _, err := readNotes(o.Notes); err != nil {
		return "", err
	}
	if o.Covers == "" && (s.Every != "none" || s.Due != "") {
		return "", ErrUsage{"which period does this cover? Add --covers 2026-03 or --covers 2026-03-05..2026-03-31, or --covers none if it has no period. Missing months are found by it"}
	}
	if o.Covers != "" && o.Covers != "none" {
		from, _, err := ParsePeriod(o.Covers, s.Loc)
		if err != nil {
			return "", ErrUsage{"--covers: " + err.Error()}
		}
		if from.After(h.Now()) {
			return "", ErrUsage{"--covers: that period had not started when this was read"}
		}
	}
	all, _, err := s.load()
	if err != nil {
		return "", ErrUnreached{err}
	}
	if _, _, err := s.next(all); err != nil {
		return "", fmt.Errorf("%w Nothing was run", err)
	}
	kept := filepath.Join(s.arrivalsDir(), number(0), "files", filepath.FromSlash(path.Join(under, name)))
	places := []string{kept}
	if file := scriptOf(o.Command); file != "" {
		places = append(places, filepath.Join(kept+scriptExt, filepath.Base(file)))
	}
	if n, err := inPlainGit(s.Folder, places); err != nil {
		return "", fmt.Errorf("%w. Nothing was run", err)
	} else if n > 0 {
		return "", fmt.Errorf("git would hold the files in plain text. Add %s to the encryption rules in .gitattributes, or put the source outside the repository. Nothing was run", s.Folder)
	}
	return name, nil
}

// execute runs the command in a session of its own, so that all of it can be ended. No shell.
func (h *Home) execute(r *Run, timeout time.Duration, stdout, stderr string) error {
	cmd := exec.Command(r.Command[0], r.Command[1:]...)
	if i, err := os.Stdin.Stat(); err == nil && i.Mode()&os.ModeCharDevice == 0 {
		cmd.Stdin = os.Stdin // a file or a pipe; never a terminal, where nobody would see it ask
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // also without a terminal, so that a question fails at once
	var files, read, write []*os.File
	defer func() {
		for _, f := range append(append(files, read...), write...) {
			_ = f.Close()
		}
	}()
	for _, p := range []string{stdout, stderr} {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		files = append(files, f)
		pr, pw, err := os.Pipe() // our own, so that whatever still writes to it is waited for, as by a pipe in a shell
		if err != nil {
			return err
		}
		read, write = append(read, pr), append(write, pw)
	}
	cmd.Stdout, cmd.Stderr = write[0], write[1]

	signals := make(chan os.Signal, 4)
	for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(sig) { // as nohup has it
			signal.Notify(signals, sig)
		}
	}
	defer signal.Stop(signals)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	r.Cwd, _ = os.Getwd()
	r.Start = h.Now().UTC()
	if err := cmd.Start(); err != nil {
		return ErrUnreached{fmt.Errorf("the command could not be started, so nothing was stored: %w", err)}
	}
	var copying sync.WaitGroup
	copied := make([]error, len(files))
	for i := range files {
		_ = write[i].Close()
		copying.Go(func() { _, copied[i] = io.Copy(files[i], read[i]) })
	}
	done := make(chan error, 1)
	go func() {
		copying.Wait() // before Wait, so that the number of the group is still ours when it is ended
		done <- cmd.Wait()
	}()
	var err error
	late := ctx.Done()
	var abandon <-chan time.Time
wait:
	for {
		select {
		case err = <-done:
			break wait
		case sig := <-signals:
			r.Stopped = sig.String()
			_ = syscall.Kill(-cmd.Process.Pid, sig.(syscall.Signal))
		case <-late:
			r.TimedOut, late = true, nil
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			abandon = time.After(2 * time.Second)
		case <-abandon: // something left the group and holds the pipe open
			for _, f := range read {
				_ = f.Close()
			}
		}
	}
	r.End = h.Now().UTC()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return fmt.Errorf("the command did run, but waiting for it failed: %w. %s", err, nothingStored)
	}
	for _, e := range copied {
		if e != nil && !(r.TimedOut && errors.Is(e, os.ErrClosed)) {
			return fmt.Errorf("the command did run, but its output could not be written down: %w. %s", e, nothingStored)
		}
	}
	r.Exit = cmd.ProcessState.ExitCode()
	if w, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && w.Signaled() {
		r.Signal = w.Signal().String()
	}
	return nil
}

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

// loginIn gives the name of the first listed field that the command line gives a value, or "". The names
// and what is no login are those of the door for files. It never changes the line.
func loginIn(command []string) string {
	where, _ := loginAs(command, func(_, _ string) bool { return false })
	return where
}

// loginAs also gives the field as the door calls it, and passes over what pass lets through.
func loginAs(command []string, pass func(name, value string) bool) (where, field string) {
	where = findLogin(command, func(name, value string) bool {
		if pass(name, value) {
			return false
		}
		field = name
		return true
	})
	return where, field
}

func findLogin(command []string, found func(name, value string) bool) string {
	holds := func(name, value string) bool {
		as := name // as the door for files calls it, so that one --not-a-login does for both
		if plain := plainName(name); !isCredentialName(name) && ending.MatchString(plain) && !paging.MatchString(plain) && strings.Trim(value, "0123456789") != "" {
			if dotted.MatchString(value) {
				return false
			}
			if name = "password"; strings.HasSuffix(plain, "token") { // GITHUB_TOKEN, PGPASSWORD
				name = "token"
			}
			if !canHoldLogin(as) {
				as = name
			}
		}
		if called.MatchString(value) || shellVar.MatchString(value) {
			return false
		}
		filled := strings.HasPrefix(value, "$(") || strings.HasPrefix(value, "`") // up to the first space of it
		return isCredentialName(name) && len(value) >= shortest && !filled && !filledIn.MatchString(value) && !noLogin(name, value) && found(as, value)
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

// Said is what whoever ran a command is told at once about what it printed.
type Said struct {
	Lines  int
	Bytes  int64
	Blank  bool     // nothing on standard output but blanks
	Quiet  bool     // the same for standard error
	Stderr []string // its first lines
	Read   string   // the reference by which to read what it printed, also when it is not one to cite
	Before string   // the name, when a good version was there already
}

func count(path string) (lines int, size int64, blank bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, false, err
	}
	defer f.Close()
	b, last := make([]byte, 1<<16), byte('\n')
	for blank = true; ; {
		n, err := f.Read(b)
		if n > 0 {
			lines, size, last = lines+bytes.Count(b[:n], []byte{'\n'}), size+int64(n), b[n-1]
			blank = blank && len(bytes.TrimSpace(b[:n])) == 0
		}
		if errors.Is(err, io.EOF) {
			if last != '\n' {
				lines++
			}
			return lines, size, blank, nil
		}
		if err != nil {
			return 0, 0, false, err
		}
	}
}

// firstLines gives the first three lines that say something, fit for a terminal and without a login.
func firstLines(path string) (out []string, quiet bool, err error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, 4096))
	if err != nil {
		return nil, false, err
	}
	for _, l := range strings.FieldsFunc(string(b), func(r rune) bool { return r == '\n' || r == '\r' }) {
		l = strings.TrimSpace(strings.Map(func(r rune) rune {
			if r < ' ' && r != '\t' || r == 0x7f || r == utf8.RuneError {
				return -1
			}
			return r
		}, l))
		if l == "" {
			continue
		}
		if len(out) == 3 {
			break
		}
		if loginIn([]string{l}) != "" {
			l = "(a line that seems to hold a login is not shown)"
		} else if r := []rune(l); len(r) > 200 {
			l = string(r[:200]) + "…"
		}
		out = append(out, l)
	}
	return out, len(out) == 0 && len(b) < 4096, nil
}

// notIn gives those of the texts that a file does not have in it, byte for byte.
func notIn(file string, texts []string) (missing []string, err error) {
	if len(texts) == 0 {
		return nil, nil
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	longest, found := 0, make([]bool, len(texts))
	for _, t := range texts {
		longest = max(longest, len(t))
	}
	buf, have := make([]byte, longest+1<<16), 0
	for {
		n, err := f.Read(buf[have:])
		have += n
		for i, t := range texts {
			found[i] = found[i] || bytes.Contains(buf[:have], []byte(t))
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		if tail := longest - 1; have > tail { // one may begin at the end of this block
			copy(buf, buf[have-tail:have])
			have = tail
		}
	}
	for i, t := range texts {
		if !found[i] {
			missing = append(missing, t)
		}
	}
	return missing, nil
}
