package citetext

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const sum = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestItOpensNothingAndKnowsNoStore(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	seen := 0
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		seen++
		f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range f.Imports {
			if p := strings.Trim(x.Path.Value, `"`); strings.Contains(p, "gh-xj/keep") || slices.Contains([]string{"os", "io/fs", "io/ioutil", "os/exec", "path/filepath", "syscall"}, p) {
				t.Errorf("%s imports %s", name, p)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no file was looked at")
	}
}

func TestReferencesOfAText(t *testing.T) { // INV-20
	refs, err := RefsIn(strings.NewReader("x\nsee keep:notes/a.txt sha256:" + sum[:16] + " says: \"seven\"\nkeep:notes/b.txt alone\nkeep:notes/c.txt\n  sha256:" + sum[:16] + "\n"))
	if err != nil || len(refs) != 3 {
		t.Fatal(refs, err)
	}
	for i, want := range []Ref{{Name: "a.txt", Line: 2, Quotes: true}, {Line: 3, Bare: true}, {Name: "c.txt", Line: 4}} {
		if r := refs[i]; r.Source != "notes" || r.Name != want.Name || r.Line != want.Line || r.Quotes != want.Quotes || r.Bare != want.Bare || r.Cut {
			t.Errorf("%d: %+v", i, r)
		}
	}
	if r, short := TooShort("keep:notes/a.txt sha256:0123"); !short || r.Sum != "0123" {
		t.Error(r, short)
	}
}

func TestPlacesAndTheirLabels(t *testing.T) { // INV-20
	never := func(Ref) bool { return false }
	a := Ask(Ref{Source: "notes", Name: "a b.txt"}, false, never, never)
	a.Want(sum)
	a.Traces("notes", []Came{{"a b.txt", "https://example.com/x/", sum}, {"c.txt", "https://www.example.com/x", strings.Repeat("f", 64)}})
	if err := a.Compile(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(a.Moved, []string{"keep:notes/c.txt"}) {
		t.Error(a.Moved)
	}
	text := "It is seven [k1].\n\n[k1] keep:notes/a%20b.txt sha256:" + sum[:16] + "\n\nExample.com/x\n\nkeep:notes/a b.txt"
	places, _ := WithLabels(a.In(text), strings.Split(text, "\n"))
	var got []string
	for _, p := range places {
		got = append(got, p.How)
	}
	if want := []string{"uses [k1]", "", "only its address", "without a hash"}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}

// A line that uses several labels of one original is named after the first, in every run.
func TestSeveralLabelsOnOneLine(t *testing.T) {
	lines := strings.Split("[k2] keep:web/a.html sha256:0123456789abcdef\n[k3] keep:web/a.html sha256:0123456789abcdef\n[k4] keep:web/a.html sha256:0123456789abcdef\n\nIt was so [k3][k2], and [k2-k4].", "\n")
	found := []Place{{Line: 1, How: "x"}, {Line: 2, How: "x"}, {Line: 3, How: "x"}}
	for range 50 {
		places, _ := WithLabels(slices.Clone(found), lines)
		if last := places[len(places)-1]; last.Line != 5 || last.How != "uses [k3]" {
			t.Fatalf("%+v", places)
		}
	}
}
