package store

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// More large files than one check can read: they take turns, the longest unread first, and when it
// takes too long it is a problem.
func TestMoreThanOneCheckCanRead(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 27, 18, 0, 0, 0, time.UTC)
	h := &Home{List: filepath.Join(dir, "s.yaml"), Root: dir, State: filepath.Join(dir, "state"), Now: func() time.Time { return now }}
	if err := h.Declare(&Source{Name: "film", What: "w", Who: "w", Kind: Files, Every: "none", Zone: "UTC"}); err != nil {
		t.Fatal(err)
	}
	var paths []string
	for n := range 4 {
		p := filepath.Join(dir, fmt.Sprintf("%d.mp4", n))
		if err := os.WriteFile(p, []byte{byte(n)}, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(p, large); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	if _, err := h.Put("film", PutOptions{Paths: paths}); err != nil {
		t.Fatal(err)
	}
	was := perCheck
	defer func() { perCheck = was }()
	perCheck = large // one file
	look := func(want int, problems int) *Report {
		t.Helper()
		rs, err := h.CheckAll([]string{"film"}, false)
		if err != nil {
			t.Fatal(err)
		}
		if r := rs[0]; r.Unread != want || len(r.Problems) != problems {
			t.Fatalf("not read %d, want %d; problems %v", r.Unread, want, r.Problems)
		}
		return rs[0]
	}
	for n := range 4 { // one a day, and none twice before each had its turn
		if r := look(3, 0); (r.Since == "") != (n < 3) {
			t.Fatalf("check %d: since %q", n+1, r.Since)
		}
		now = now.AddDate(0, 0, 1)
	}
	look(4, 0)
	now = now.AddDate(0, 0, tooLong) // nobody looked for three months
	look(3, 1)
	if err := os.RemoveAll(h.State); err != nil { // thrown away: no false alarm, it starts counting anew
		t.Fatal(err)
	}
	look(3, 0)
	film, err := h.Open("film")
	if err != nil {
		t.Fatal(err)
	}
	for range 300 { // the memory does not grow without end
		if err := h.remember(film, "000001/files/0.mp4", read{h.today(), "-"}); err != nil {
			t.Fatal(err)
		}
	}
	look(3, 0)
	if b, err := os.ReadFile(h.memoryOf(film)); err != nil || bytes.Count(b, []byte("\n")) > 10 {
		t.Fatalf("%d lines about 4 files, %v", bytes.Count(b, []byte("\n")), err)
	}
	perCheck = was
	look(1, 0) // the ones that are due; the one of a moment ago is not

	// Something touches all of them before every check: they still take turns, and the last one is found.
	perCheck = large
	files, _ := filepath.Glob(filepath.Join(film.Folder, "arrivals/000001/files/*.mp4"))
	if len(files) != 4 {
		t.Fatal(files)
	}
	touch := func() {
		for _, p := range files {
			if errors.Join(os.Chmod(p, 0o600), os.Chmod(p, 0o400)) != nil {
				t.Fatal(p)
			}
		}
	}
	touch()
	_ = os.Chmod(files[3], 0o600)
	if err := os.WriteFile(files[3], []byte{9}, 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Truncate(files[3], large)
	for n := range 5 {
		touch()
		now = now.AddDate(0, 0, 1)
		rs, _ := h.CheckAll([]string{"film"}, false)
		if len(rs[0].Problems) > 0 {
			return
		}
		if n == 4 {
			t.Fatal("the damaged one never had its turn")
		}
	}
}
