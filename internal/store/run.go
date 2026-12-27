package store

import (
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
	"strings"
	"sync"
	"syscall"
	"time"
)

// keep run does not fetch: it knows no site, no login and no retry. It runs what the caller hands
// over, as `cmd | keep put SOURCE --name NAME -` would, and writes down what a pipe cannot tell.

// Run says in record.json which command the files of this arrival are the output of, and how it ended.
type Run struct {
	Command  []string  `json:"command,omitempty"`
	Exit     int       `json:"exit"`             // -1 when a signal ended it
	Signal   string    `json:"signal,omitempty"` // such as "killed"
	TimedOut bool      `json:"timed_out,omitempty"`
	Stopped  string    `json:"stopped,omitempty"` // keep was told to stop by this signal, and passed it on
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
}

// Failed says that what the command printed is not to be taken for an answer. It works on no run too.
func (r *Run) Failed() bool {
	return r != nil && (r.Exit != 0 || r.Signal != "" || r.TimedOut || r.Stopped != "")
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
}

// captured is what a command said, on its way into an arrival.
type captured struct {
	Run
	files []input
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
	dir, err := os.MkdirTemp("", "keep-") // for this user only
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	c := &captured{Run: Run{Command: o.Command}}
	out, errOut := filepath.Join(dir, "stdout"), filepath.Join(dir, "stderr")
	if err := h.execute(&c.Run, o.Timeout, out, errOut); err != nil {
		return nil, err
	}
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
	r, err := h.Put(source, PutOptions{Under: o.Under, Covers: o.Covers, Notes: o.Notes, By: o.By, Partial: c.Failed(), run: c})
	if r == nil && err != nil {
		err = fmt.Errorf("the command did run. %w", err)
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
	if n, err := inPlainGit(s.Folder, []string{kept}); err != nil {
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
var named = regexp.MustCompile(`([A-Za-z][A-Za-z_-]{2,30})["']?[ \t]*([:=])[ \t]*(["']?)(?:(?i:bearer|basic|token|api-?key)[ \t]+)?`)

var (
	upTo      = regexp.MustCompile(`^[^\s"']*`)
	upToQuote = regexp.MustCompile(`^[^"'\r\n]*`)                                  // what is quoted, and a Cookie header, is one value, spaces and all
	userOnly  = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://([^/\s:@"']{16,})@`) // a token in the place of a name
	userFlag  = regexp.MustCompile(`^(-u|--user|--proxy-user|-a|--auth)(?:=|$)|^(-u)[^-=]`)
	inAddress = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^/\s:@"']*:([^@/\s"']+)@`)
)

// loginIn gives the name of the first listed field that the command line gives a value, or "". The names
// and what is no login are those of the door for files. It never changes the line.
func loginIn(command []string) string {
	holds := func(name, value string) bool {
		filled := strings.HasPrefix(value, "$(") || strings.HasPrefix(value, "`") // up to the first space of it
		return isCredentialName(name) && len(value) >= shortest && !filled && !filledIn.MatchString(value) && !noLogin(name, value)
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
	httpie := slices.ContainsFunc(words, func(w string) bool { return slices.Contains([]string{"http", "https", "xh"}, filepath.Base(w)) })
	for _, list := range [][]string{command, words} {
		for i, flag := range list { // NAME:PASSWORD, in the next word or in this one
			m := userFlag.FindStringSubmatch(flag)
			if m == nil || (m[1] == "-a" || m[1] == "--auth") && !httpie {
				continue
			}
			value := strings.TrimPrefix(flag, m[1]+m[2])
			if value == "" && i+1 < len(list) {
				value = list[i+1]
			}
			user, pass, _ := strings.Cut(strings.Trim(strings.TrimPrefix(value, "="), `"'`), ":")
			// not 1000:1000, postgres:postgres or https://...
			if pass != user && !strings.HasPrefix(pass, "/") && strings.Trim(pass, "0123456789") != "" && holds("password", pass) {
				return "password after " + m[1] + m[2]
			}
		}
		for i := 0; i+1 < len(list); i++ {
			flag, value := list[i], strings.Trim(list[i+1], `"'`)
			if !strings.HasPrefix(flag, "-") || strings.HasPrefix(value, "-") {
				continue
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

func isWordByte(b byte) bool {
	return b == '_' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}
