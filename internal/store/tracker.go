package store

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var taskFirst = regexp.MustCompile(`^([A-Z][A-Z0-9]{0,9}-[0-9]+)(?:[-_/]|$)`)

// NoTask gives the task that a folder of a project names, when the project has a tracker (.work/items/TASK.yaml) and that has
// no such task; otherwise "". Closed ones keep their file there. Nothing in a file is read.
func (h *Home) NoTask(source, under string) string {
	m := taskFirst.FindStringSubmatch(strings.TrimPrefix(under, failedFolder+"/"))
	s, err := h.Open(source)
	if m == nil || err != nil || !s.project {
		return ""
	}
	at := filepath.Dir(resolved(s.Folder))
	places := []string{at}
	if here, err := os.Getwd(); err == nil { // a new task may so far be only in the linked work tree one stands in
		if top, main, err := h.linked(resolved(here)); err == nil && top != "" {
			if in, err := filepath.Rel(resolved(main), at); err == nil && filepath.IsLocal(in) {
				places = append(places, filepath.Join(top, in))
			}
		}
	}
	tracker := false
	for _, p := range places {
		if some, _ := filepath.Glob(filepath.Join(literal.Replace(p), ".work", "items", "*.yaml")); len(some) == 0 {
			continue
		}
		tracker = true
		if _, err := os.Stat(filepath.Join(p, ".work", "items", m[1]+".yaml")); !notThere(err) {
			return ""
		}
		for _, end := range []string{"", ".*", "-*"} { // put away by hand
			if old, _ := filepath.Glob(filepath.Join(literal.Replace(p), ".work", "archive", m[1]+end)); len(old) > 0 {
				return ""
			}
		}
	}
	if !tracker {
		return ""
	}
	return m[1]
}
