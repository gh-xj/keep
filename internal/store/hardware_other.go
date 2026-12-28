//go:build !darwin

package store

import (
	"os"
	"strings"
)

func hardware() string {
	b, _ := os.ReadFile("/etc/machine-id")
	if id := strings.TrimSpace(string(b)); id != "uninitialized" {
		return id
	}
	return ""
}
