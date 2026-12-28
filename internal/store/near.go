package store

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Near gives the projects that somebody who declares another source may have meant: those around the current folder, nearest
// first, those below look-in, and those on the list. listed says that they can be named already.
func (h *Home) Near() (out []Loose, listed bool) {
	folders, _ := h.folders()
	on := map[string]bool{}
	for _, f := range folders {
		on[h.standsAt(f)] = true
	}
	seen := map[string]bool{}
	listed = true
	add := func(folder string) {
		folder, err := h.lasting(folder)
		if err != nil || seen[resolved(folder)] {
			return
		}
		if s, err := readSource(folder); err == nil && s.Closed == "" {
			seen[resolved(folder)] = true
			listed = listed && on[resolved(folder)]
			out = append(out, Loose{Name: s.Name, Folder: folder})
		}
	}
	if at, err := os.Getwd(); err == nil {
		for d := resolved(at); ; d = filepath.Dir(d) {
			add(filepath.Join(d, projectFolder))
			if filepath.Dir(d) == d {
				break
			}
		}
	}
	rest := []string{}
	for _, l := range h.loose() {
		if l.Err == nil && l.Stray == 0 {
			rest = append(rest, l.Folder)
		}
	}
	for _, f := range folders {
		if isProject(f) {
			rest = append(rest, f)
		}
	}
	slices.Sort(rest)
	for _, f := range rest {
		add(f)
	}
	return out, listed
}

// submoduleOf gives the work tree of which the folder is in a submodule, or "". git submodule deinit empties a submodule and
// takes what git ignores with it.
func submoduleOf(folder string) string {
	if isProject(folder) { // which may not be there yet
		folder = filepath.Dir(folder)
	}
	top := workTree(folder)
	if top == "" || filepath.Dir(top) == top {
		return ""
	}
	outer := workTree(filepath.Dir(top))
	if outer == "" {
		return ""
	}
	b, _ := os.ReadFile(filepath.Join(outer, ".gitmodules"))
	for _, l := range strings.Split(string(b), "\n") {
		key, value, _ := strings.Cut(l, "=")
		if strings.TrimSpace(key) == "path" && resolved(filepath.Join(outer, filepath.FromSlash(strings.Trim(strings.TrimSpace(value), `"`)))) == top {
			return outer
		}
	}
	if i, err := os.Stat(filepath.Join(top, ".git")); err == nil && i.Mode().IsRegular() && strings.Contains(filepath.ToSlash(gitDir(top)), "/modules/") {
		return outer
	}
	return ""
}

func noSubmodule(outer, name string) error {
	return fmt.Errorf("this is a git submodule of %s, and git submodule deinit deletes it with the originals in it. Declare the project around it instead: cd %s && keep declare %s --here --what WHAT --who WHO. Nothing was declared", outer, ShellWord(outer), cmp.Or(name, "NAME"))
}
