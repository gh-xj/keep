package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// The name of a folder for large files gets into place whole, and takes the place of nothing: where another put was quicker, what it
// wrote stays as it is, also when that is nothing yet.
func TestAFolderForLargeFilesIsNamedOnceAndWhole(t *testing.T) { // INV-39
	at := t.TempDir()
	owner, s := filepath.Join(at, "source"), &Source{Name: "trips"}
	if err := s.nameIt(owner); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(owner)
	i, _ := os.Lstat(owner)
	if err != nil || string(b) != "trips\n" || i.Mode() != 0o600 {
		t.Fatalf("%q, %v, %v", b, i.Mode(), err)
	}
	if links := i.Sys().(*syscall.Stat_t).Nlink; links != 1 {
		t.Fatalf("it has %d names", links)
	}
	for _, text := range []string{"other\n", ""} {
		if err := os.WriteFile(owner, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := s.nameIt(owner); !errors.Is(err, fs.ErrExist) {
			t.Fatalf("a name that is taken: %v", err)
		}
		if b, _ := os.ReadFile(owner); string(b) != text {
			t.Fatalf("what stood there is now %q", b)
		}
	}
	if left, _ := os.ReadDir(filepath.Join(at, ".incoming")); len(left) > 0 {
		t.Fatalf("left in .incoming: %v", left)
	}
}

// An empty file source is moved aside and looked at there before it is deleted: another put can have written its name into it since
// it was found empty. That one is put back as it was, and has the folder.
func TestAnEmptyNameIsDeletedOnlyWhenItIsEmptyStill(t *testing.T) { // INV-39
	for name, c := range map[string]struct {
		was  []byte // nil: nothing is there
		free bool   // the folder can be named now; if not, what was there is there again
	}{
		"empty":                       {[]byte{}, true},
		"white space":                 {[]byte(" \n"), true},
		"another put took it away":    {nil, true},
		"another put wrote a name":    {[]byte("other\n"), false},
		"another put wrote this name": {[]byte("trips\n"), false},
	} {
		t.Run(name, func(t *testing.T) {
			at := t.TempDir()
			owner, s := filepath.Join(at, "source"), &Source{Name: "trips"}
			if c.was != nil {
				if err := os.WriteFile(owner, c.was, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.emptyAway(owner); c.free && err != nil || !c.free && !errors.Is(err, fs.ErrExist) {
				t.Fatal(err)
			}
			if b, err := os.ReadFile(owner); c.free != notThere(err) || !c.free && string(b) != string(c.was) {
				t.Fatalf("source says %q (%v)", b, err)
			}
			if left, _ := os.ReadDir(filepath.Join(at, ".incoming")); len(left) > 0 {
				t.Fatalf("left in .incoming: %v", left)
			}
		})
	}

	// and it is put back over nothing: where a third put has named the folder by then, both names stay
	at := t.TempDir()
	tmp, owner := filepath.Join(at, "source-1"), filepath.Join(at, "source")
	if err := errors.Join(os.WriteFile(tmp, []byte("other\n"), 0o600), os.WriteFile(owner, []byte("third\n"), 0o600)); err != nil {
		t.Fatal(err)
	}
	if err := placed(tmp, owner, []byte("other\n")); !errors.Is(err, fs.ErrExist) {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(tmp)
	b, _ := os.ReadFile(owner)
	if string(a) != "other\n" || string(b) != "third\n" {
		t.Fatalf("%q and %q", a, b)
	}
}
