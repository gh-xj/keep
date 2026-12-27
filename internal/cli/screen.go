package cli

import (
	"bytes"
	"errors"
	"io"
	"os"
)

// An agent's shell is no terminal, so nobody can ask whether a person looks at standard output. But there
// it is the very same file as standard error, and with > FILE, a pipe or $(...) it is another one.

var errBinary = errors.New("this is no text, and standard output is where the messages go too")

// screen passes on what is text, and refuses the rest before its first byte.
type screen struct {
	io.Writer
	begun bool
}

func (s *screen) Write(b []byte) (int, error) {
	if !s.begun && !readable(b) {
		return 0, errBinary
	}
	s.begun = true
	return s.Writer.Write(b)
}

func readable(b []byte) bool {
	if bytes.HasPrefix(b, []byte("%PDF-")) {
		return false
	}
	for _, c := range b[:min(len(b), 8192)] {
		if c < ' ' && !bytes.ContainsRune([]byte("\t\n\v\f\r\b\a\x1b"), rune(c)) {
			return false
		}
	}
	return true
}

// guarded gives where content may be written to.
func (g *cli) guarded() io.Writer {
	out, ok := g.out.(*os.File)
	if !ok {
		return g.out
	}
	i, err := out.Stat()
	if err != nil {
		return g.out
	}
	device := i.Mode()&os.ModeCharDevice != 0
	if null, err := os.Stat(os.DevNull); err == nil && os.SameFile(i, null) {
		return g.out
	}
	if e, ok := g.err.(*os.File); ok && !device {
		if j, err := e.Stat(); err != nil || !os.SameFile(i, j) {
			return g.out
		}
	} else if !device {
		return g.out
	}
	return &screen{Writer: g.out}
}
