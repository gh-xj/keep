package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Output is read in blocks: wherever one ends, a text is found, and a part of a longer one is not. (What the exit code is then, the
// tests of --must-say in internal/cli say.)
func TestMustSayWhereverTheBlockEnds(t *testing.T) { // INV-30
	out := filepath.Join(t.TempDir(), "out")
	for i := range 120 {
		at := strings.Repeat(".\n", 1<<15-50) + strings.Repeat("y", 40+i)
		for _, c := range []struct {
			printed string
			must    []string
			lacks   int
		}{
			{" 10 rows", []string{"0 rows"}, 1}, {" 0 rows", []string{"0 rows", "."}, 0},
			{"\n批准\nz", []string{"\n批准\n"}, 0}, {"批准\nz", []string{"\n批准\n"}, 1},
		} {
			if err := os.WriteFile(out, []byte(at+c.printed), 0o600); err != nil {
				t.Fatal(err)
			}
			if lacks, _, err := notIn(out, c.must); err != nil || len(lacks) != c.lacks {
				t.Fatalf("%q after %d bytes: lacks %q, %v", c.printed, len(at), lacks, err)
			}
		}
	}
}
