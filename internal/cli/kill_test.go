package cli

import (
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gh-xj/keep/internal/store"
)

// TestMain lets the test binary stand in for keep, so a real process can be killed.
func TestMain(m *testing.M) {
	if os.Getenv("KEEP_AS_PROGRAM") == "1" {
		wait := func(here bool) { // as long as that file exists
			if at := os.Getenv("KEEP_HALT"); at != "" && here {
				for err := os.WriteFile(at, nil, 0o600); err == nil; _, err = os.Stat(at) {
					time.Sleep(time.Millisecond)
				}
			}
		}
		store.Halt = func(placed bool) { wait(os.Getenv("KEEP_HALT_PLACED") == fmt.Sprint(placed)) }
		names := 0
		store.Made = func(path string) { // the first, the second ... that is source, or that is built to become it
			if name := filepath.Base(path); name == "source" || strings.HasPrefix(name, "source-") {
				names++
				wait(os.Getenv("KEEP_HALT_SOURCE") == fmt.Sprint(names))
			}
		}
		os.Exit(Execute(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func program(args ...string) *exec.Cmd {
	c := exec.Command(os.Args[0], args...)
	c.Env = append(os.Environ(), "KEEP_AS_PROGRAM=1")
	return c
}

// INV-4: killed at any moment, an arrival is complete or not there, and the next one works.
// Eight sources side by side, five kills each, so 40 random moments take seconds.
func TestKilledHalfway(t *testing.T) {
	w := newWorld(t)
	for i := range 30 {
		var b strings.Builder
		for j := range 20 {
			b.WriteString(msg(j, "2026-12-26T10:00:00Z", fmt.Sprint("chat ", i)))
		}
		w.write(fmt.Sprintf("in/c%03d.jsonl", i), b.String())
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	whole, none := 0, 0
	for n := range 8 {
		wg.Go(func() {
			home := w.p(fmt.Sprint("home", n))
			run := func(args ...string) (string, error) {
				c := program(args...)
				c.Env = append(c.Env, "KEEP_SOURCES="+home+"/sources.yaml", "KEEP_ROOT="+home+"/root")
				b, err := c.CombinedOutput()
				return string(b), err
			}
			if out, err := run("declare", "chat", "--what", "m", "--who", "p", "--kind", "rows", "--every", "1d", "--quiet", "30h", "--id", "id,ts", "--time", "ts"); err != nil {
				t.Errorf("%v %s", err, out)
				return
			}
			began := time.Now()
			if out, err := run("put", "chat", w.p("in")); err != nil {
				t.Errorf("%v %s", err, out)
				return
			}
			full := time.Since(began)
			for i := range 5 {
				_ = os.RemoveAll(home + "/root/chat/arrivals") // start over; .last would rightly report the loss
				_ = os.Remove(home + "/root/chat/.last")
				_ = os.RemoveAll(home + "/root/chat/.incoming")
				c := program("put", "chat", w.p("in"))
				c.Env = append(c.Env, "KEEP_SOURCES="+home+"/sources.yaml", "KEEP_ROOT="+home+"/root")
				if err := c.Start(); err != nil {
					t.Error(err)
					return
				}
				time.Sleep(time.Duration(rand.Int63n(int64(full * 11 / 10))))
				_ = c.Process.Kill()
				_ = c.Wait()
				got, _ := filepath.Glob(home + "/root/chat/arrivals/*")
				mu.Lock()
				if len(got) == 0 {
					none++
				} else {
					whole++
				}
				mu.Unlock()
				if len(got) == 0 {
					if out, err := run("put", "chat", w.p("in")); err != nil {
						t.Errorf("after a kill: %v %s", err, out)
					}
				}
				if out, err := run("check"); err != nil {
					t.Errorf("after a kill: %v %s", err, out)
				}
				if out, err := run("latest", "chat", "--to", fmt.Sprint(home, "/out", i)); err != nil || !strings.Contains(out, "30 files") || !strings.Contains(out, "600 rows") {
					t.Errorf("after a kill: %v %s", err, out)
				}
			}
		})
	}
	wg.Wait()
	t.Logf("40 kills: %d left nothing, %d were already whole", none, whole)
	if none == 0 {
		t.Fatal("no kill landed inside a put, so this proves nothing")
	}
}

func TestTwoWriters(t *testing.T) {
	w := newWorld(t)
	w.chat()
	var wg sync.WaitGroup
	for i := range 12 {
		p := w.write(fmt.Sprintf("in%d/a.jsonl", i), msg(i, "2026-12-26T10:00:00Z", "x")+msg(99, "2026-12-26T11:00:00Z", "same"))
		wg.Go(func() {
			if b, err := program("put", "chat", p).CombinedOutput(); err != nil {
				t.Errorf("%v %s", err, b)
			}
		})
	}
	wg.Wait()
	w.keep(0, "check")
	out, _ := w.keep(0, "latest", "chat", "a")
	if n := strings.Count(out, "\n"); n != 13 {
		t.Fatalf("%d rows, want 13:\n%s", n, out)
	}
}
