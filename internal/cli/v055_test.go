package cli

import (
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

// To open a named pipe is to wait for whoever writes into it: 1Password makes a .env of that kind.
func TestAPipeInAFolderIsNotOpened(t *testing.T) { // INV-20
	w := newWorld(t)
	line, _ := w.kept()
	w.write("a/x.md", line)
	w.write("a/.hidden", "nothing")
	for _, n := range []string{"a/.env.1p", "a/env"} {
		if err := syscall.Mkfifo(w.p(n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan string, 1)
	go func() {
		w.keep(0, "check", "--refs-in", w.p("a"))
		_, e := citing(t, w, 0, line, w.p("a"))
		done <- e
	}()
	var e string
	select {
	case e = <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("it waits for the pipe")
	}
	w.has(e, ".env.1p")
	_, search, ok := strings.Cut(e, "grep -rnIF ")
	if !ok {
		t.Fatal(e)
	}
	c := exec.Command("sh", "-c", "exec grep -rnIF "+strings.SplitN(search, "\n", 2)[0])
	timer := time.AfterFunc(20*time.Second, func() { _ = c.Process.Kill() })
	defer timer.Stop()
	if b, err := c.CombinedOutput(); err != nil || !strings.Contains(string(b), "x.md:1:") {
		t.Error(err, string(b), search)
	}
}
