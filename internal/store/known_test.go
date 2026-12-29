package store

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/gh-xj/keep/internal/citetext"
)

// A disk that goes bad by itself shows in nothing about a file. ls does not see it until the next check,
// or until a reader runs into it.
func TestListAfterAReaderFoundDamage(t *testing.T) { // INV-27
	dir := t.TempDir()
	h := &Home{List: filepath.Join(dir, "s.yaml"), Root: dir, State: filepath.Join(dir, "state"), Now: time.Now}
	for _, s := range []*Source{
		{Name: "file", What: "w", Who: "w", Kind: Files, Every: "none", Zone: "UTC"},
		{Name: "rows", What: "w", Who: "w", Kind: Rows, Every: "none", Quiet: "none", ID: []string{"i"}, Time: "t", Zone: "UTC"},
	} {
		if err := h.Declare(s); err != nil {
			t.Fatal(err)
		}
		in := filepath.Join(dir, "a.jsonl")
		if err := os.WriteFile(in, []byte(`{"i":1,"t":"2026-12-01"}`+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := h.Put(s.Name, PutOptions{Paths: []string{in}}); err != nil {
			t.Fatal(err)
		}
		problems := func(want int) {
			t.Helper()
			rs, err := h.Overview(nil)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rs {
				if r.Name == s.Name && len(r.Problems) != want {
					t.Fatalf("%s: %v", s.Name, r.Problems)
				}
			}
		}
		problems(0)
		good := h.known(s.Name)
		p := filepath.Join(s.Folder, "arrivals/000001/files/a.jsonl")
		b, _ := os.ReadFile(p)
		_ = os.Chmod(p, 0o600)
		if err := os.WriteFile(p, bytes.Replace(b, []byte("1"), []byte("2"), 1), 0o600); err != nil || good == nil {
			t.Fatal(err, good)
		}
		if err := h.learn(good, h.mark(s.Name)); err != nil { // as if the write had left no trace
			t.Fatal(err)
		}
		problems(0) // the one delay there is
		if _, err := h.Latest(s.Name, LatestOptions{To: filepath.Join(dir, "out-"+s.Name)}, io.Discard); err == nil {
			t.Fatal("damaged bytes were handed on")
		}
		problems(1)
		if err := h.learn(good, h.mark(s.Name)); err != nil { // and a citation that is opened
			t.Fatal(err)
		}
		problems(0)
		sum := hash(b)
		if s.Kind == Rows {
			sum = hash(bytes.TrimSpace(b))
		}
		if err := h.Finder().Open(citetext.Ref{Source: s.Name, Name: map[string]string{Files: "a.jsonl", Rows: "a#1"}[s.Kind], Sum: sum}, io.Discard); err == nil {
			t.Fatal("damaged bytes were handed on")
		}
		problems(1)
	}
}

// Twelve windows asked at once, and each read everything again.
func TestManyListsReadOnce(t *testing.T) { // INV-27
	dir := t.TempDir()
	h := &Home{List: filepath.Join(dir, "s.yaml"), Root: dir, State: filepath.Join(dir, "state"), Now: time.Now}
	if err := h.Declare(&Source{Name: "bank", What: "w", Who: "w", Kind: Files, Every: "none", Zone: "UTC"}); err != nil {
		t.Fatal(err)
	}
	in := filepath.Join(dir, "a.pdf")
	_ = os.WriteFile(in, bytes.Repeat([]byte("x"), 30<<20), 0o600) // long enough to read for all to meet
	if _, err := h.Put("bank", PutOptions{Paths: []string{in}}); err != nil {
		t.Fatal(err)
	}
	var all sync.WaitGroup
	checked := make([]time.Time, 12)
	for i := range checked {
		all.Go(func() {
			if rs, err := h.Overview([]string{"bank"}); err == nil {
				checked[i] = rs[0].Checked
			}
		})
	}
	all.Wait()
	for _, c := range checked {
		if c.IsZero() || !c.Equal(checked[0]) {
			t.Fatalf("read more than once: %v", checked)
		}
	}
}
