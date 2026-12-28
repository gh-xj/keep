package store

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestTheNameSaysWhatTheCommandIsAbout(t *testing.T) { // INV-33
	t.Chdir(t.TempDir())
	for _, f := range []string{"leaks.py", "notes.md", "fees.db", "src/a.go", "my file.txt"} {
		_ = os.MkdirAll(filepath.Dir(f), 0o700)
		if err := os.WriteFile(f, []byte("x\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	key := "q7Rk2" + "Zp9Xw4" + "Lt8Vb3" // made up
	word := "correct" + "horse9x7y"
	for _, c := range []struct {
		want    string
		command []string
	}{
		{"leaks.py", []string{"python3", "leaks.py"}},
		{"leaks.py", []string{"/usr/bin/python3", "-I", "leaks.py", "2025-11", "--key", key}},
		{"leaks.py-notes.md", []string{"uv", "run", "leaks.py", "notes.md"}},
		{"python3-notes.md", []string{"python3", "-m", "json.tool", "notes.md"}},
		{"python3-notes.md", []string{"python3", "-c", "print(open('notes.md').read())"}},
		{"python3-example.org", []string{"python3", "-c", "get('https://example.org/fees?key=" + key + "')"}},
		{"grep-notes.md", []string{"grep", "-n", "fee schedule", "notes.md"}},
		{"grep-src", []string{"grep", "-rn", "-e", "KNOWN", "-e", "WANTED", "src"}},
		{"grep-src", []string{"git", "grep", "-A", "3", "费用", "--", "src"}},
		{"rg-my-file.txt", []string{"rg", "-t", "go", "--", "TODO", "my file.txt"}},
		{"grep-notes.md", []string{"grep", "password=" + word, "notes.md"}},
		{"grep-notes.md", []string{"grep", "password " + word, "notes.md"}},
		{"grep-notes.md", []string{"grep", key, "notes.md"}},
		{"curl-example.org", []string{"curl", "-sS", "https://ann:" + word + "@www.example.org/a/rates.html?token=" + key + "#x"}},
		{"curl-example.org", []string{"curl", "-H", "X-Key: " + key, "--proxy", "http://proxy.example.net/", "https://example.org/items/" + key}},
		{"curl-example.org", []string{"curl", "https://example.org/token/" + "abcdefghij"}},
		{"grep-notes.md", []string{"bash", "-o", "pipefail", "-c", "cd src/.. && grep -n 'fee' notes.md 2>/dev/null | wc -l"}},
		{"sh", []string{"sh", "-c", "echo " + word}},
		{"cat", []string{"sh", "-c", "X=" + word + "; echo " + word + " | cat upload --password-stdin 2>&1"}},
		{"sqlite3-fees.db", []string{"sqlite3", "-json", "fees.db", "select * from fee"}},
		{"gh", []string{"gh", "pr", "view", "123", "--repo", "a/b"}},
		{"tool", []string{"tool", "login", "ann", "hunter"}},
		{"tool", []string{"tool", "--token", "hunter", "get", key, "ann:hunter"}},
		{"git-notes.md", []string{"env", "A=b", "git", "log", "-5", "notes.md"}},
		{"grep", []string{"grep", "fee"}},
		{"curl-example.org", []string{"curl", "https://example.org/invite/plainword"}},
		{"curl-meet.example.org", []string{"sh", "-c", "curl -s https://meet.example.org/abc-defg-hij | cat"}},
		{"grep-notes.md", []string{"grep", "src", "notes.md"}}, // searched for, though a folder is called so
		{"curl-example.org", []string{"curl", "https://example.org/accounts/12-34-5678"}},
		{"sh", []string{"sh", "-c", "# ann smith\nAnn 5551234"}},
		{"run", []string{"%"}},
	} {
		name := nameOfRun(c.command)
		if m := regexp.MustCompile(`^(.*)-[0-9a-f]{6}\.txt$`).FindStringSubmatch(name); m == nil || m[1] != c.want {
			t.Errorf("%q: %s, want %s", c.command, name, c.want)
		}
		if name != nameOfRun(c.command) || !citable("work", "W-1/"+name) {
			t.Error(name)
		}
	}
	if n := nameOfRun([]string{"grep", strings.Repeat("费用", 100)}); len(n) != len("grep-123456.txt") {
		t.Error(n)
	}
}
