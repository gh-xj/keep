package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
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
	"unicode"
	"unicode/utf8"
)

// keep add -- COMMAND does not fetch: it knows no site, no login and no retry. It runs what the caller hands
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
	OK       []int     `json:"ok,omitempty"`        // until 0.5.7 run --ok wrote down which exit codes were an answer; those still are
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
	return r != nil && (!r.Ended() || r.NoAnswer || len(r.NotSaid) > 0)
}

// Ended says that it came to an end by itself, with a code that is an answer.
func (r *Run) Ended() bool {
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
		how += ", but what it printed does not have " + strings.Join(said, " and ")
	}
	return how
}

// failedNote is the key under which put is told that a command failed: it did not see that itself.
const failedNote = "failed-command"

// failure says how the command failed that printed this, or "": by keep run itself, or by the note that it wrote into the
// command to hand refused output over.
func failure(r *Run, notes map[string]string) string {
	if r.Failed() {
		return r.How()
	}
	return notes[failedNote]
}

type RunOptions struct {
	Command []string
	Name    string
	Under   string
	Timeout time.Duration
	Notes   []string
	By      string
	MustSay []string // each has to be in standard output, or the command failed

}

// captured is what a command said, on its way into an arrival.
type captured struct {
	Run
	files  []input
	script *input // nil when there is none, or only its place and hash are kept
	stop   chan os.Signal
}

func (c *captured) record() *Run {
	if c == nil {
		return nil
	}
	return &c.Run
}

// ErrRan is a refusal that came after the command ran. What it printed is not stored; it lies in Output, for this user only.
type ErrRan struct {
	Why, How        string
	Output, NotKept string // the folder, or why there is none
	Put, Delete     string // commands to copy
	Failed          bool   // it is no answer, and goes to failed/ when it is handed over
	Nothing         bool   // it printed nothing, so there is no folder
	unreached       error  // the refusal, when what was handed over is not the reason for it
}

func (e ErrRan) Unwrap() error { return e.unreached }

func (e ErrRan) Error() string {
	text := fmt.Sprintf("the command did run (%s): %s. %s ", e.How, strings.TrimSuffix(e.Why, "."), nothingStored)
	if e.Nothing {
		return text + "It printed nothing, neither output nor an error, so nothing is lost."
	}
	if e.NotKept != "" {
		return text + "What it printed could NOT be set aside either, so it is gone: " + e.NotKept
	}
	text += "What it printed is set aside in " + e.Output + ", for you only, so do not run the command again just for this."
	if e.Failed {
		text += " It is no answer, so handed over it goes to the folder " + failedFolder + "/ and does not take the place of a good one."
	}
	text += "\n  when that is mended:               " + e.Put + "\n  and in the end:                    " + e.Delete
	return text
}

// setAside gives the output its names and leaves nothing else in the folder. It may hold a login, so it is never left where
// it would be copied along: in a source, in the folder where people work, or in a git repository.
func (h *Home) setAside(dir string, names map[string]string) (files []string, err error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil, err
	}
	var above []os.FileInfo // compared as folders and not by their paths: WORK is work on most Macs, and a disk can have two paths
	for d := real; d != filepath.Dir(d); d = filepath.Dir(d) {
		i, err := os.Stat(d)
		if err != nil {
			return nil, err
		}
		above = append(above, i)
	}
	top, err := os.Stat("/")
	if err != nil {
		return nil, err
	}
	within := func(folder string) bool {
		i, err := os.Stat(folder)
		return err == nil && !os.SameFile(i, top) && slices.ContainsFunc(above, func(a os.FileInfo) bool { return os.SameFile(a, i) })
	}
	apart := []string{h.Root}
	if cwd, err := os.Getwd(); err == nil {
		apart = append(apart, cwd)
	}
	all, err := h.folders()
	if err != nil {
		return nil, err
	}
	apart = slices.AppendSeq(apart, maps.Values(all))
	if slices.ContainsFunc(apart, within) || workTree(real) != "" {
		return nil, errors.New("the folder for temporary files (TMPDIR) is in a source, in the current folder or in a git repository")
	}
	there, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, f := range there {
		p := filepath.Join(dir, f.Name())
		if info, err := f.Info(); names[p] == "" || err == nil && info.Size() == 0 {
			err = os.RemoveAll(p)
			if err != nil {
				return nil, err
			}
		}
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return nil, err
	}
	for _, from := range slices.Sorted(maps.Keys(names)) { // stderr, then stdout: r.txt.stderr is no name of the other
		if _, err := os.Stat(from); err != nil {
			continue
		}
		to := filepath.Join(dir, "0", names[from])
		if err := errors.Join(os.MkdirAll(filepath.Dir(to), 0o700), os.Rename(from, to), os.Chmod(to, 0o600)); err != nil {
			return nil, err
		}
		files = append(files, to)
	}
	slices.Sort(files)
	return files, nil
}

// ShellWord writes a word so that a shell takes it as one.
func ShellWord(s string) string {
	if s != "" && strings.Trim(s, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:,+@") == "" {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

const stderrExt = ".stderr"

// ranFile lies beside the output that setAside keeps and says which command printed it, for put. The command line is not
// printed: not every login in it is recognised.
const ranFile = "run.json"

var inSetAside = regexp.MustCompile(`^(.*/keep-[0-9]+)/0/`)

// ranThere gives the notes about the command for a file out of such a folder, and nil for any other file.
func ranThere(file string, taken map[string]string) (map[string]string, *Run) {
	m := inSetAside.FindStringSubmatch(file)
	if m == nil {
		return nil, nil
	}
	b, err := os.ReadFile(filepath.Join(m[1], ranFile))
	var r Run
	if err != nil || json.Unmarshal(b, &r) != nil || len(r.Command) == 0 {
		return nil, nil
	}
	line := make([]string, len(r.Command))
	for i, w := range r.Command {
		line[i] = ShellWord(w)
	}
	notes := map[string]string{unusedKey(taken, "command"): strings.Join(line, " ")}
	if x := r.Script; x != nil && len(x.SHA256) == 64 { // its bytes are not kept then
		notes[unusedKey(taken, "script")] = x.Origin + " sha256:" + x.SHA256[:16]
	}
	return notes, &r
}

func unusedKey(taken map[string]string, k string) string {
	for taken[k] != "" {
		k += "-"
	}
	return k
}

// Leftover gives the folders of runs before whose output was refused and is still there.
func Leftover() (dirs []string) {
	all, _ := filepath.Glob(filepath.Join(os.TempDir(), "keep-[0-9]*", ranFile))
	for _, f := range all {
		if d, err := filepath.Abs(filepath.Dir(f)); err == nil {
			dirs = append(dirs, d)
		}
	}
	return dirs
}

// failedFolder is where all that a failed command printed is stored, and where put wants it when it is handed over: under its
// own name it would pass for a version of a good answer.
const failedFolder = "failed"

// aside gives the folder for what a failed command printed under this name: below failed/, once.
func aside(under, name string) string {
	if strings.HasPrefix(path.Join(under, name), failedFolder+"/") {
		return under
	}
	return path.Join(failedFolder, under)
}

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
	if dir, err = filepath.Abs(dir); err != nil { // it is printed, for use from anywhere
		return nil, err
	}
	leave := false
	defer func() {
		if !leave {
			_ = os.RemoveAll(dir)
		}
	}()
	c := &captured{Run: Run{Command: o.Command, MustSay: o.MustSay}}
	if err := c.takeScript(dir, name, o); err != nil {
		return nil, err
	}
	out, errOut := filepath.Join(dir, "stdout"), filepath.Join(dir, "stderr")
	c.stop = make(chan os.Signal, 4) // heard until all is stored or set aside, so that nothing is left behind unsaid
	for _, sig := range []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT} {
		if !signal.Ignored(sig) { // as nohup has it
			signal.Notify(c.stop, sig)
		}
	}
	defer signal.Stop(c.stop)
	ran, broken := h.execute(&c.Run, c.stop, o.Timeout, out, errOut)
	if !ran {
		return nil, broken
	}
	// From here on the command has run, and it may not be one to run twice: what it printed stays, whatever goes wrong.
	lost := func(err error) error {
		e := ErrRan{Why: strings.TrimSpace(strings.TrimSuffix(err.Error(), nothingStored)), How: c.How()}
		if errors.As(err, new(ErrUnreached)) {
			e.unreached = ErrUnreached{errors.New(e.Why)} // no more of it: only the exit code hangs on this
		}
		files, err := h.setAside(dir, map[string]string{out: path.Base(name), errOut: path.Base(name) + stderrExt})
		if err != nil {
			e.NotKept = err.Error()
			return e
		}
		if len(files) == 0 {
			e.Nothing = true
			return e
		}
		if b, err := json.Marshal(c.Run); err == nil { // without it the output is still there, and only the command is forgotten
			_ = os.WriteFile(filepath.Join(dir, ranFile), b, 0o600)
		}
		leave, e.Output = true, dir
		e.Delete = "rm -r " + ShellWord(dir)
		failed := c.Failed() || broken != nil // put cannot see that, and would take it for an answer
		add := func(flag, value string) {     // in one word, since the value can begin with -
			e.Put += " --" + flag + "=" + ShellWord(value)
		}
		e.Put = "keep put " + s.Name
		under := path.Join(o.Under, path.Dir(name))
		if failed {
			under = aside(under, path.Base(name))
		}
		if under != "." {
			add("under", asWritten(under))
		}
		add("taken", c.End.Format(time.RFC3339Nano)) // as if it had been stored at once: another one may be of the same second
		if o.By != "" {
			add("by", o.By)
		}
		notes, _ := readNotes(o.Notes) // without the login that an address may have
		for _, k := range slices.Sorted(maps.Keys(notes)) {
			add("note", k+"="+notes[k])
		}
		if e.Failed = failed; failed {
			how := e.How
			if broken != nil {
				how += ", and what it printed is cut short"
			}
			e.Put += " --partial"
			add("note", unusedKey(notes, failedNote)+"="+how)
		}
		for _, f := range files {
			e.Put += " " + ShellWord(f)
		}
		return e
	}
	if broken != nil {
		return nil, lost(broken)
	}
	said := &Said{}
	if said.Lines, said.Bytes, said.Blank, err = count(out); err == nil {
		if said.Stderr, said.Quiet, err = firstLines(errOut); err == nil {
			said.Errors, _, _, err = count(errOut)
		}
	}
	if err == nil {
		c.NotSaid, said.Found, err = notIn(out, o.MustSay)
		said.Zero = len(o.MustSay) == 0 && said.Bytes <= 4096 && onlyZero(out)
		said.Header = len(o.MustSay) == 0 && said.Lines == 1 && said.Bytes <= 4096 && onlyHeader(out)
	}
	if err != nil {
		return nil, lost(fmt.Errorf("its output cannot be read: %w.", err))
	}
	c.NoAnswer = c.Ended() && said.Blank && !said.Quiet
	for _, f := range []struct{ from, path, what string }{{out, name, "standard output"}, {errOut, name + stderrExt, "standard error"}} {
		if i, err := os.Stat(f.from); err != nil {
			return nil, lost(fmt.Errorf("%w.", err))
		} else if i.Size() == 0 && f.from == errOut {
			continue
		}
		c.files = append(c.files, input{from: f.from, path: f.path, piped: true})
	}
	under := o.Under
	if c.Failed() { // under its own name it would pass for a version of a good answer
		under = aside(under, name)
	}
	r, err := h.Put(source, PutOptions{Under: under, Notes: o.Notes, By: o.By, Partial: c.Failed(), run: c})
	if r == nil && err != nil {
		return nil, lost(err)
	}
	if r != nil {
		if r.good {
			said.Before = strings.TrimPrefix(r.Set[0].Path, failedFolder+"/")
		}
		r.Said = said
		var refs []string
		for i, m := range r.Set {
			if m.Bytes > 0 && said.Read == "" {
				said.Read = r.Refs[i]
			}
			if m.Bytes > 0 && (i > 0 || !said.Blank && len(c.NotSaid) == 0) { // an empty file is not to be copied as evidence, nor what is known to lack the answer
				refs = append(refs, r.Refs[i])
			}
		}
		r.Refs = refs
	}
	return r, err
}

// canRun checks what put would refuse, before anything is run.
func (s *Source) canRun(h *Home, o *RunOptions) (name string, err error) {
	if s.Closed != "" {
		return "", fmt.Errorf("nothing may be stored in %s (closed in %s): %s. Nothing was run", s.Name, s.yaml(), s.Closed)
	}
	if s.Kind == Rows {
		return "", ErrUsage{"add is for files; a rows source takes <object>.jsonl files, with put"}
	}
	made := o.Name == "" && len(o.Command) > 0
	if made {
		o.Name = nameOfRun(o.Command)
	}
	name, ok := inside(o.Name)
	if !ok {
		return "", ErrUsage{"--name takes a name inside the source, such as page.txt"}
	}
	if parts := strings.Split(name, "/"); len(path.Base(name)+stderrExt) > 255 || slices.ContainsFunc(parts, func(p string) bool { return len(p) > 255 }) {
		return "", ErrUsage{"--name is too long for a file; the last part can have 248 bytes. Nothing was run"}
	}
	if litter(path.Base(name)) {
		return "", ErrUsage{"--name: keep passes over files called " + path.Base(name) + ". Nothing was run"}
	}
	if len(o.Command) == 0 {
		return "", ErrUsage{"there is no command; keep add TASK --source " + s.Name + " -- COMMAND ARGS..."}
	}
	if slices.Contains(o.MustSay, "") {
		return "", ErrUsage{"--must-say takes a text that has to be in the output; an empty one is in any. Nothing was run"}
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
	for _, d := range []string{s.Folder, s.arrivalsDir()} {
		if err := syscall.Access(d, 2); err != nil && !errors.Is(err, fs.ErrNotExist) { // 2: to write
			return "", fmt.Errorf("%s cannot be written to: %w. Nothing was run", d, err)
		}
	}
	all, _, err := s.load()
	if err != nil {
		return "", ErrUnreached{err}
	}
	if err := s.understood(all); err != nil {
		return "", err
	}
	if _, _, err := s.next(all); err != nil {
		return "", fmt.Errorf("%w Nothing was run", err)
	}
	if made {
		name = sameRun(all, under, name, o.Command)
	}
	full := path.Join(under, name)
	var places []string
	for _, full := range []string{full, path.Join(aside(under, name), name)} { // where it goes, and where if it fails
		if !citable(s.Name, full) {
			return "", uncitable(full)
		}
		if err := h.mayGo(s, []string{full}); err != nil {
			return "", fmt.Errorf("%w Nothing was run", err)
		}
		kept := filepath.Join(s.arrivalsDir(), number(0), "files", filepath.FromSlash(full))
		places = append(places, kept)
		if file := scriptOf(o.Command); file != "" {
			if script := full + scriptExt + "/" + filepath.Base(file); !citable(s.Name, script) {
				return "", uncitable(script)
			}
			places = append(places, filepath.Join(kept+scriptExt, filepath.Base(file)))
		}
	}
	if err := h.ignore(s); err != nil {
		return "", fmt.Errorf("%w. Nothing was run", err)
	}
	if n, err := s.inPlainGit(places); err != nil {
		return "", fmt.Errorf("%w. Nothing was run", err)
	} else if n > 0 {
		return "", fmt.Errorf("git would hold the files in plain text. Nothing was run. %s", s.outOfGit())
	}
	return name, nil
}

// execute runs the command in a session of its own, so that all of it can be ended. No shell. It says whether the command
// ran; an error after that is about what it printed.
func (h *Home) execute(r *Run, signals <-chan os.Signal, timeout time.Duration, stdout, stderr string) (ran bool, err error) {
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
			return false, err
		}
		files = append(files, f)
		pr, pw, err := os.Pipe() // our own, so that whatever still writes to it is waited for, as by a pipe in a shell
		if err != nil {
			return false, err
		}
		read, write = append(read, pr), append(write, pw)
	}
	cmd.Stdout, cmd.Stderr = write[0], write[1]

	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	r.Cwd, _ = os.Getwd()
	r.Start = h.Now().UTC()
	if err := cmd.Start(); err != nil {
		return false, ErrUnreached{fmt.Errorf("the command could not be started, so nothing was stored: %w", err)}
	}
	var copying sync.WaitGroup
	copied := make([]error, len(files))
	for i := range files {
		_ = write[i].Close()
		copying.Go(func() {
			if _, copied[i] = io.Copy(files[i], read[i]); copied[i] != nil {
				_, _ = io.Copy(io.Discard, read[i]) // so that the command can come to its end
			}
		})
	}
	done := make(chan error, 1)
	go func() {
		copying.Wait() // before Wait, so that the number of the group is still ours when it is ended
		done <- cmd.Wait()
	}()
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
		return true, fmt.Errorf("waiting for it failed: %w.", err)
	}
	r.Exit = cmd.ProcessState.ExitCode()
	if w, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && w.Signaled() {
		r.Signal = w.Signal().String()
	}
	for _, e := range copied {
		if e != nil && !(r.TimedOut && errors.Is(e, os.ErrClosed)) {
			return true, fmt.Errorf("not all of its output could be written down: %w.", e)
		}
	}
	return true, nil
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

// loginIn gives the name of the first listed field that the command line gives a value, or "". It never changes the line.
func loginIn(command []string) string {
	for _, arg := range command {
		if isKeyIn(arg) {
			return "private key"
		}
		if label := formOf(arg); label != "" {
			return label
		}
	}
	return findLogin(command)
}

func findLogin(command []string) string {
	holds := func(name, value string) bool {
		if plain := plainName(name); !isCredentialName(name) && ending.MatchString(plain) && !paging.MatchString(plain) && strings.Trim(value, "0123456789") != "" {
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
		return isCredentialName(name) && len(value) >= shortest && !filled && !filledIn.MatchString(value) && !noLogin(name, value)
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

// Said is what whoever ran a command is told at once about what it printed.
type Said struct {
	Zero   bool // it printed only 0, and nobody said what else had to be there
	Header bool // it printed one row of names, as of a table, and nothing below it; and nobody said what had to be there
	Lines  int
	Bytes  int64
	Blank  bool     // nothing on standard output but blanks
	Quiet  bool     // the same for standard error
	Stderr []string // its first lines
	Errors int      // how many it has
	Found  []string // for each text that had to be there, the line that has it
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
		l = printable(l)
		if l == "" {
			continue
		}
		if len(out) == 3 {
			break
		}
		if loginIn([]string{l}) != "" {
			l = hidden
		} else if r := []rune(l); len(r) > 200 {
			l = string(r[:200]) + "…"
		}
		out = append(out, l)
	}
	return out, len(out) == 0 && len(b) < 4096, nil
}

const before, behind = 16, 5 // so many bytes around a text say whether a number goes on there

// A number goes on over these. Not over a space: in "page 1 100 rows" there are two.
var (
	numberBefore = regexp.MustCompile("(?:[0-9]|[0-9][_'.]|[0-9](?:\u2019|\u00a0|\u202f|\u2009)|[0-9][eE][+-]?|0[xX][0-9A-Fa-f]*|0[bB]|(?:^|[\\s:=(\\[,\"'|{>])(?:[-+.]|\u2212)|(?:^|[\\s:=(\\[,\"'|{>])[-+]\\.)$")
	numberBehind = regexp.MustCompile("^(?:[0-9]|[_'.][0-9]|(?:\u2019|\u00a0|\u202f|\u2009)[0-9]|[eE][+-]?[0-9])")
)

// spelled says that a letter is one of a script that puts blanks between its words, so that two side by side are of one word.
func spelled(r rune) bool { return unicode.In(r, unicode.Latin, unicode.Greek, unicode.Cyrillic) }

var (
	noLetter = regexp.MustCompile(`(?:\x1b\[[0-9;]*m|\\[nrt]|\\u[0-9a-fA-F]{4})$`) // a colour, or an escape of JSON
	aUnit    = regexp.MustCompile(`^[kKmMgGtT](?:i?[bB])?(?:$|[^A-Za-z0-9])`)
	aCode    = regexp.MustCompile(`[0-9][A-Za-z0-9]*$`)
)

func inWordBefore(before, text []byte) bool {
	last, n := utf8.DecodeLastRune(before)
	first, _ := utf8.DecodeRune(text)
	if part(first) && joint(last) { // un_known, failed-rows, sub.total
		before = before[:len(before)-n]
		if last, _ := utf8.DecodeLastRune(before); part(last) && !(last <= '9' && first <= '9') {
			return !noLetter.Match(before[max(0, len(before)-16):])
		}
		return false
	}
	return spelled(last) && spelled(first) && !noLetter.Match(before[max(0, len(before)-16):])
}

func joint(r rune) bool { return r == '_' || r == '-' || r == '.' }

// part is what a word is made of. A joint between two digits is one of a day or of a range; that of a number is found by its own rule.
func part(r rune) bool { return spelled(r) || r >= '0' && r <= '9' }

// inWordBehind also says it of 5k and 5MB, but not of a day with its hour behind it, nor of the beginning of a hash.
func inWordBehind(text, behind []byte) bool {
	last, _ := utf8.DecodeLastRune(text)
	next, n := utf8.DecodeRune(behind)
	if part(last) && joint(next) {
		after, _ := utf8.DecodeRune(behind[n:])
		return part(after) && !(last <= '9' && after <= '9')
	}
	if last >= '0' && last <= '9' {
		return aUnit.Match(behind[:min(len(behind), 5)])
	}
	return spelled(next) && spelled(last) && !aCode.Match(text)
}

var zeros = regexp.MustCompile(`^\s*(?:(?:[^\n]*:)?[ \t]*0[ \t\r]*(?:\n\s*|$))+$`)

// onlyZero is what a count prints that found nothing: 0, or a.txt:0 for each file.
func onlyZero(file string) bool {
	b, err := os.ReadFile(file)
	return err == nil && zeros.Match(b)
}

// byLine takes off the line break that a text begins or ends with: what is left has to stand at the beginning or the end of a line.
// The first line of an output has no break before it, and the last one may have none behind it.
func byLine(text []byte) (rest []byte, begins, ends bool) {
	rest, begins = bytes.CutPrefix(text, []byte("\n"))
	if rest, ends = bytes.CutSuffix(rest, []byte("\n")); len(rest) == 0 {
		return text, false, false
	}
	return rest, begins, ends
}

var header = regexp.MustCompile(`^\x{feff}?` + field + `(?:(?:,` + field + `)+|(?:\t` + field + `)+)\s*$`)

const field = `"?[\pL_][\pL\pN_ -]{0,40}"?` // a name of a column; not a number, a path or a sentence

// onlyHeader is what a query prints as CSV or TSV that found nothing.
func onlyHeader(file string) bool {
	b, err := os.ReadFile(file)
	return err == nil && header.Match(b)
}

// says gives the place of a text, or -1: that stands by itself where it begins or ends with a number: 0 rows is not in 10 rows, nor in 1.0 rows,
// and rows: 1 is not in rows: 1,000. The same with letters: known is not in unknown. A place too near to an end of the block is left to the next one, which has it too.
func says(b, text []byte, first, last bool) int {
	text, begins, ends := byLine(text)
	digit := func(i int) bool { return i >= 0 && i < len(b) && b[i] >= '0' && b[i] <= '9' }
	for from := 0; ; {
		at := bytes.Index(b[from:], text)
		if at < 0 {
			return -1
		}
		at += from
		from = at + 1
		end := at + len(text)
		if !first && at < before || !last && end+behind > len(b) {
			continue
		}
		if begins && at > 0 && b[at-1] != '\n' || ends && end < len(b) && !bytes.HasPrefix(b[end:], []byte("\n")) && !bytes.HasPrefix(b[end:], []byte("\r\n")) {
			continue
		}
		if inWordBefore(b[:at], text) || inWordBehind(text, b[end:]) {
			continue
		}
		if digit(at) && (numberBefore.Match(b[max(0, at-before):at]) || at > 1 && b[at-1] == ',' && digit(at-2) && digit(at+1) && digit(at+2) && !digit(at+3)) {
			continue
		}
		if digit(end-1) && (numberBehind.Match(b[end:min(len(b), end+behind)]) || end < len(b) && b[end] == ',' && digit(end+1) && digit(end+2) && digit(end+3) && !digit(end+4)) {
			continue
		}
		return at
	}
}

// notIn gives those of the texts that a file does not have in it, byte for byte, and for the others the line that has it.
func notIn(file string, texts []string) (missing, lines []string, err error) {
	if len(texts) == 0 {
		return nil, nil, nil
	}
	f, err := os.Open(file)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	longest, found, base := 0, make([]int64, len(texts)), int64(0)
	for i, t := range texts {
		longest, found[i] = max(longest, len(t)), -1
	}
	longest += before + behind + 1
	buf, have, first := make([]byte, longest+1<<16), 0, true
	for {
		n, err := f.Read(buf[have:])
		have += n
		for i, t := range texts {
			if at := -1; found[i] < 0 {
				if at = says(buf[:have], []byte(t), first, err != nil); at >= 0 {
					found[i] = base + int64(at)
				}
			}
		}
		first = first && have < longest
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, nil, err
		}
		if tail := longest - 1; have > tail { // one may begin at the end of this block
			copy(buf, buf[have-tail:have])
			base += int64(have - tail)
			have = tail
		}
	}
	for i, t := range texts {
		text, _, _ := byLine([]byte(t))
		if found[i] < 0 {
			missing = append(missing, t)
		} else if l := lineAt(f, found[i], len(text)); l != "" {
			lines = append(lines, fmt.Sprintf("%q is in the line: %s", shortened(t), l))
		}
	}
	return missing, lines, nil
}

func shortened(t string) string {
	if r := []rune(t); len(r) > 60 {
		return string(r[:60]) + "…"
	}
	return t
}

// lineAt gives the line around a place in a file, and of a long one what is next to it: "accepted" may stand in "not accepted",
// which only a reader can tell.
func lineAt(f io.ReaderAt, at int64, size int) string {
	// The word that says it is a login can stand far before what is shown, so much more of the line is looked at.
	line := cutOut(f, at, size, 1<<16)
	if loginIn([]string{line}) != "" {
		return hidden
	}
	// It can also stand on a line before, and only its value on this one.
	b := make([]byte, min(at, 1<<16))
	n, _ := f.ReadAt(b, at-int64(len(b)))
	above := strings.FieldsFunc(string(b[:n]), func(r rune) bool { return r == '\n' || r == '\r' })
	if i := bytes.LastIndexAny(b[:n], "\r\n"); i >= 0 && i < n-1 && len(above) > 0 { // the beginning of this one
		above = above[:len(above)-1]
	}
	value := strings.TrimLeft(line, "… \t\"'")
	for i, looked := len(above)-1, 0; i >= 0 && looked < 3; i-- {
		name := strings.TrimSpace(above[i])
		if name == "" {
			continue
		}
		looked++
		if name = strings.TrimRight(name, " \t\"'|>\\-+"); strings.HasSuffix(name, ":") || strings.HasSuffix(name, "=") {
			if loginIn([]string{name + value}) != "" {
				return hidden
			}
		}
	}
	return cutOut(f, at, size, 120)
}

// cutOut gives the line around a place, up to so many bytes on each side.
func cutOut(f io.ReaderAt, at int64, size, around int) string {
	from := max(0, at-int64(around))
	b := make([]byte, int(at-from)+min(size, 2*around)+around)
	n, err := f.ReadAt(b, from)
	if err != nil && !errors.Is(err, io.EOF) {
		return ""
	}
	b, begin, end := b[:n], "…", "…"
	if i := bytes.LastIndexAny(b[:at-from], "\r\n"); i >= 0 {
		b, at, begin = b[i+1:], at-int64(i+1), ""
	} else if from == 0 {
		begin = ""
	}
	if i := int(at-from) + size; i > len(b) {
	} else if j := bytes.IndexAny(b[i:], "\r\n"); j >= 0 {
		b, end = b[:i+j], ""
	} else if n < cap(b) && errors.Is(err, io.EOF) {
		end = ""
	}
	l := printable(strings.ToValidUTF8(string(b), ""))
	if l == "" {
		return ""
	}
	return begin + l + end
}

const hidden = "(a line that seems to hold a login is not shown)"

var colour = regexp.MustCompile(`\x1b\[[0-9;]*[A-Za-z]`)

// printable leaves out what a terminal would act on.
func printable(l string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return ' '
		}
		if r < ' ' && r != '\t' || r == 0x7f || r == utf8.RuneError {
			return -1
		}
		return r
	}, colour.ReplaceAllString(l, "")))
}
