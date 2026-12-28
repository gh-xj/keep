package cli

import (
	"os"
	"regexp"
	"testing"
)

// 0.5.5 went out saying that it was 0.5.4.
func TestTheVersionIsTheNewestInTheChangelog(t *testing.T) {
	b, err := os.ReadFile("../../CHANGELOG.md")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^## (\S+)`).FindSubmatch(b)
	if m == nil || string(m[1]) != version {
		t.Errorf("the changelog begins with %s, the program says %s", m[1], version)
	}
}
