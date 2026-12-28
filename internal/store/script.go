package store

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// A command line says little when it is python3 leaks.py: the question is in the file. So run keeps the
// file with the commands too, as it was before it ran, and no other file that is named on the line.

const (
	scriptExt = ".script"
	maxScript = 1 << 20 // above that it is hardly something somebody wrote; its place and hash will do
)

var (
	interpreter = regexp.MustCompile(`^(?:python[0-9.]*|bash|sh|zsh|dash|ksh|node|ruby|perl|Rscript)$`)
	shellCode   = regexp.MustCompile(`^-[A-Za-z]*[cs]`)
	// codeGiven: the program is on the line itself, comes by standard input, or is a module; or the command
	// moves to another folder first, where the name means another file. Then no file is taken: to miss a
	// script is a small thing, to keep somebody's data as one is not.
	codeGiven = map[string]*regexp.Regexp{
		"python": regexp.MustCompile(`^-[bBdEhiIOPqRsSuvVx?]*[cm]`), "node": regexp.MustCompile(`^(?:-e|-p|-pe|--eval|--print)(?:=|$)`), "uv": regexp.MustCompile(`^(?:-m|--module|--directory(?:=.*)?)$`),
		"bash": shellCode, "sh": shellCode, "zsh": shellCode, "dash": shellCode, "ksh": shellCode,
		"perl": regexp.MustCompile(`^-[acfhlnpstuvwWXSTU0-9]*[eEx]`), "ruby": regexp.MustCompile(`^-[acdhlnpsSvwWyU0-9]*[eCx]`), "Rscript": regexp.MustCompile(`^-e`),
	}
	thenValue  = map[string]*regexp.Regexp{"python": regexp.MustCompile(`^-[bBdEiIOPqRsSuvx]*[WX]$`), "sh": regexp.MustCompile(`^[-+][A-Za-z]*[oO]$`)} // bash -euo pipefail
	jsFile     = regexp.MustCompile(`\.[cm]?[jt]s$`)
	envSetting = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	// Switches with a value in the next word, by which it could be mistaken for the script.
	valued = map[string][]string{
		"python": {"-W", "-X"}, "bash": {"-o", "+o", "-O", "+O", "--rcfile", "--init-file"}, "zsh": {"-o", "+o"}, "sh": {"-o", "+o"}, "dash": {"-o", "+o"}, "ksh": {"-o", "+o"},
		"node": {"-r", "--require", "--import", "--loader", "--experimental-loader", "--env-file", "--env-file-if-exists", "-C", "--conditions", "--title", "--watch-path", "--test-reporter", "--disable-warning", "--icu-data-dir"}, "ruby": {"-I", "-r", "-E"}, "perl": {"-I"},
		"uv": {"-w", "--with", "--with-editable", "--with-requirements", "-p", "--python", "--project", "--env-file", "--extra", "--group", "--only-group", "--no-group", "--package", "--index", "--index-url", "--default-index", "--extra-index-url", "-i", "-f", "--find-links", "--cache-dir", "--config-file", "--color", "--refresh-package", "--resolution", "--prerelease", "--exclude-newer", "-P", "--upgrade-package"},
	}
)

// scriptOf gives the file that has the commands: the program itself when the line names a text file, or
// the first file after a known interpreter. "" when there is none, or nobody can tell.
func scriptOf(command []string) string {
	first := func(tool string, rest []string) (string, []string) { // the first word that is no switch
		for i := 0; i < len(rest); i++ {
			switch w := rest[i]; {
			case slices.Contains(valued[tool], w), thenValue[tool] != nil && thenValue[tool].MatchString(w), thenValue[tool] == nil && codeGiven[tool] == shellCode && thenValue["sh"].MatchString(w):
				i++
			case w == "-" || codeGiven[tool].MatchString(w):
				return "", nil
			case w == "--":
				if i+1 < len(rest) {
					return rest[i+1], rest[i+1:]
				}
				return "", nil
			case !strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "+"):
				return w, rest[i:]
			}
		}
		return "", nil
	}
	if len(command) == 0 {
		return ""
	}
	switch tool := filepath.Base(command[0]); {
	case tool == "env":
		rest := command[1:]
		for len(rest) > 0 && envSetting.MatchString(rest[0]) {
			rest = rest[1:]
		}
		if len(rest) < len(command) && len(rest) > 0 && !strings.HasPrefix(rest[0], "-") {
			return scriptOf(rest)
		}
	case tool == "uv" && len(command) > 1 && command[1] == "run":
		if word, rest := first("uv", command[2:]); strings.HasSuffix(word, ".py") || slices.ContainsFunc(command[2:], func(w string) bool { return w == "-s" || w == "--script" }) {
			return regular(word)
		} else if word != "" {
			return scriptOf(rest)
		}
	case interpreter.MatchString(tool):
		word, _ := first(strings.TrimRight(tool, "0123456789."), command[1:])
		if tool == "node" && !jsFile.MatchString(word) { // it has too many switches to know them all
			return ""
		}
		return regular(word)
	case strings.Contains(command[0], "/"):
		if file := regular(command[0]); file != "" && isText(file) {
			return file
		}
	}
	return ""
}

func regular(file string) string {
	if p, err := filepath.Abs(file); err != nil || strings.HasPrefix(p, "/dev/") || strings.HasPrefix(p, "/proc/") {
		return "" // bash /dev/stdin: to read it would take it from the command
	}
	if i, err := os.Stat(file); file == "" || err != nil || !i.Mode().IsRegular() {
		return ""
	}
	return file
}

func isText(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return false
	}
	defer f.Close()
	head := make([]byte, 8192)
	n, err := io.ReadFull(f, head)
	return n > 0 && (err == nil || err == io.ErrUnexpectedEOF) && bytes.IndexByte(head[:n], 0) < 0
}

// takeScript copies the script before anything runs, because it may change itself. Too large, or no
// text, as a .pyz is, which the door cannot read: then only its place and hash.
func takeScript(command []string, dir, name string) (*Script, *input, error) {
	file := scriptOf(command)
	if file == "" {
		return nil, nil, nil
	}
	info, err := os.Stat(file)
	if err != nil {
		return nil, nil, err
	}
	s := &Script{Origin: file, Modified: info.ModTime().UTC(), Bytes: info.Size()}
	if s.Origin, err = filepath.Abs(file); err != nil {
		return nil, nil, err
	}
	if info.Size() > maxScript || !isText(file) {
		s.SHA256, err = hashFile(file)
		return s, nil, err
	}
	base, ok := inside(filepath.Base(file))
	if !ok {
		base = "script"
	}
	from := filepath.Join(dir, "script")
	if s.SHA256, info, err = copyWhole(file, from); err != nil {
		return nil, nil, err
	}
	s.Bytes, s.Path = info.Size(), path.Join(name+scriptExt, base)
	return s, &input{from: from, path: s.Path, piped: true}, nil
}

// heldScript is the script of a run, as if it were a file that came in.
type heldScript struct {
	Member
	by *arrival
}

// scripts gives those whose bytes are kept, in the order of the arrivals, void ones apart.
func scripts(all []*arrival) (out []heldScript) {
	for _, a := range inOrder(all) {
		if a.Run != nil && a.Run.Script != nil && a.Run.Script.Path != "" {
			x := a.Run.Script
			out = append(out, heldScript{Member{Path: x.Path, Modified: x.Modified, At: x.At, SHA256: x.SHA256, Bytes: x.Bytes, Origin: x.Origin}, a})
		}
	}
	return out
}

// newestScripts gives each script by name, as last run.
func newestScripts(all []*arrival) map[string]kept {
	out := map[string]kept{}
	for _, x := range scripts(all) {
		out[x.Path] = kept(x)
	}
	return out
}

func (s *Source) scriptEntry(k kept) Entry {
	e := Entry{Name: k.Path, Ref: reference(s.Name, k.Path, k.SHA256), Bytes: k.Bytes, Modified: s.local(k.Modified), Arrival: k.by.Arrival, Taken: k.by.Taken.In(s.Loc), By: k.by.By, Notes: k.by.Notes, Origin: k.Origin}
	if len(k.by.Set) > 0 {
		e.ScriptOf = reference(s.Name, k.by.Set[0].Path, k.by.Set[0].SHA256)
	}
	return e
}

// takeScript puts the script by, through the same door as anything that comes in.
func (c *captured) takeScript(s *Source, dir, name string, o RunOptions) (err error) {
	const not = "Nothing was run, and nothing was stored"
	if c.waived, err = readWaivers(o.NotALogin); err != nil {
		return err
	}
	if c.Script, c.script, err = takeScript(o.Command, dir, name); err != nil {
		return fmt.Errorf("the script cannot be kept: %w. %s", err, not)
	}
	if c.script == nil {
		return nil
	}
	d := s.door(c.waived)
	field, never, err := d.ask(c.script.from)
	if err == nil && field == "" && !c.waived.told && !d.off {
		field, err = loginInLines(c.script.from, d.pass)
	}
	c.maybe = d.maybe
	switch {
	case err != nil:
		return fmt.Errorf("%s: %w. %s", c.Script.Origin, err, not)
	case c.waived.told || c.waived.repeats(c.script.from):
		return ErrUsage{"--not-a-login: a reason repeats the value itself, or a number or code from the file, and it would be written down. Say in words what the value is. " + not}
	case field != "":
		field = strings.TrimLeft(field, "-")
		way := ""
		if !never {
			way = fmt.Sprintf(" Only if that value is no login at all, run it again with --not-a-login '%s=WHY'; that is kept on record.", field)
		}
		return fmt.Errorf("%s: the script is kept with what it prints, and its field %q holds a login credential. Let it read the login from its environment or a file.%s %s", c.Script.Origin, field, way, not)
	}
	return nil
}

// What stands after token = in a program is mostly no value but more program. That is taken out of a line
// before it is read like a command line. Whatever is in quotes stays, and a bare word with a digit in it.
var (
	bareCode = regexp.MustCompile(`([:=][ \t]*)(?:[A-Za-z_][A-Za-z0-9_]*(?:\.[A-Za-z_][A-Za-z0-9_]*)*[(\[]|[A-Za-z_]+(?:\.[A-Za-z_]+)*(?:[ \t)}\],;]|$)|\[\^[^\]]*\][*+]?)`) // get(x, args.password, password=password)
	filler   = regexp.MustCompile(`([:=]"?)(?:\$\{?[A-Za-z_][A-Za-z0-9_]*\}?|\{[A-Za-z_][A-Za-z_.]*\}|REDACTED\b|\\[0-9])`)                                                  // token=$TOKEN&x=1, {token}
	clock    = regexp.MustCompile(`%[A-Za-z](?::%[A-Za-z]+)+`)                                                                                                               // date '+%H:%M:%SZ'
	afterEnd = regexp.MustCompile(`[:=][ \t]*["']`)
)

func withoutCode(line string) string {
	line = clock.ReplaceAllString(line, " ")
	// "token=" + token: this quote closes a string, so what follows it is no value.
	for from := 0; ; {
		m := afterEnd.FindStringIndex(line[from:])
		if m == nil {
			break
		}
		sign, at := from+m[0], from+m[1]-1
		if from = at + 1; strings.Count(line[:at], line[at:at+1])%2 == 1 {
			line = line[:sign] + strings.Repeat(" ", at-sign) + line[at:]
		}
	}
	return bareCode.ReplaceAllString(filler.ReplaceAllString(line, "${1}$$X "), "${1}$$X ") // $X is what a line of a shell has there
}

// loginInLines looks at each line of a script as at a command line. It gives a name that --not-a-login takes.
func loginInLines(file string, pass func(name, value string) bool) (string, error) {
	b, err := os.ReadFile(file) // no larger than maxScript
	if err != nil {
		return "", err
	}
	text := strings.NewReplacer("\\\r\n", " ", "\\\n", " ").Replace(string(b)) // one command over several lines
	for l := range strings.Lines(text) {
		if _, field := loginAs([]string{withoutCode(strings.TrimRight(l, "\r\n"))}, pass); field != "" {
			return field, nil
		}
	}
	return "", nil
}
