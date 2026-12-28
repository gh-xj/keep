package cli

import (
	"strings"
	"testing"
)

// Only the part of a long line next to the text is shown, and the word that says it holds a login can stand before that.
func TestTheLineShownOfALongLoginIsHidden(t *testing.T) {
	w := newWorld(t)
	w.papers()
	line := w.write("in/out.txt", "password=example-Fake-"+strings.Repeat("a1", 100)+" 500\n")
	_, e := w.keep(0, "add", "--source", "work", ".", "--name", "x", "--must-say", "500", "--", "cat", line)
	if strings.Contains(e, "a1a1") || !strings.Contains(e, "not shown") {
		t.Fatal(e)
	}
}
