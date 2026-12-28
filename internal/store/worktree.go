package store

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

// git worktree remove deletes a linked work tree with everything that git ignores in it, and git ignores the originals. So the
// .keep of a project is always the one of its main checkout. Git writes down in plain files which one that is.

// noKeep is the reason why a linked work tree has no .keep that lasts. sure says that there is none in the main checkout
// either; otherwise nobody knows where that is.
type noKeep struct {
	error
	sure bool
	name string // of the project, when the work tree has its rules
}

// lasting gives the .keep that stands for this one: itself, or in a linked work tree the one at the same place in the main checkout.
func (h *Home) lasting(folder string) (string, error) {
	at := folder
	for range 8 { // the main checkout can lie in a linked work tree of another repository
		real, err := filepath.EvalSymlinks(at)
		if err != nil {
			real = filepath.Join(resolved(filepath.Dir(at)), filepath.Base(at))
		}
		top, main, err := h.linked(real)
		if err != nil {
			return "", err
		}
		if top == "" {
			if at == folder {
				return folder, nil
			}
			if _, err := os.Stat(declarationOf(at)); notThere(err) {
				err := fmt.Errorf("this is a linked git work tree, which git worktree remove deletes with the originals in it, and its main checkout has no %s: merge or check out there what has it, or declare it there (cd %s && keep declare NAME --here --what WHAT --who WHO)", declarationOf(at), ShellWord(filepath.Dir(at)))
				if _, none := os.Lstat(at); notThere(none) {
					err = noKeep{error: err, sure: true}
				}
				return "", err
			}
			return at, nil
		}
		in, err := filepath.Rel(top, real)
		if err != nil {
			return "", err
		}
		at = filepath.Join(main, in)
	}
	return "", errors.New("git work trees lie in each other here, so there is no main checkout to store in: store from a clone of its own")
}

// standsAt is for comparing two folders.
func (h *Home) standsAt(folder string) string {
	if l, err := h.lasting(folder); err == nil && isProject(folder) {
		folder = l
	}
	return resolved(folder)
}

func notThere(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR)
}

// linked gives the linked work tree that a path is in, and its main checkout. Whatever else is on the way up, such as a
// submodule, goes with the work tree it is in.
func (h *Home) linked(p string) (top, main string, err error) {
	for d := p; ; d = filepath.Dir(d) {
		if i, err := os.Stat(filepath.Join(d, ".git")); err == nil && i.Mode().IsRegular() {
			common, err := commonDir(d)
			if err != nil {
				return "", "", err
			}
			if common != "" {
				main, err := h.mainCheckout(common)
				return d, main, err
			}
		}
		if filepath.Dir(d) == d {
			return "", "", nil
		}
	}
}

// gitDir gives the folder in which git keeps the branch of a work tree.
func gitDir(top string) string {
	dir := filepath.Join(top, ".git")
	b, _ := os.ReadFile(dir)
	to, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
	if !ok {
		return dir
	}
	return wholePath(to, top)
}

func wholePath(p, from string) string {
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	return filepath.Join(from, p)
}

// commonDir gives the repository of a linked work tree, or "" when a .git file means something else: only a linked one has commondir.
func commonDir(top string) (string, error) {
	dir := gitDir(top)
	b, err := os.ReadFile(filepath.Join(dir, "commondir"))
	if err == nil {
		return wholePath(strings.TrimSpace(string(b)), resolved(dir)), nil
	}
	_, gone := os.Stat(dir)
	if dir != filepath.Join(top, ".git") && (gone == nil && notThere(err) || filepath.Base(filepath.Dir(dir)) != "worktrees") {
		return "", nil
	}
	return "", noKeep{error: fmt.Errorf("%s is a git work tree whose repository cannot be read, so its main checkout is not known: git worktree repair, in the main checkout, mends that", top), sure: false}
}

// mainCheckout finds it in the settings of the repository. A repository that lies apart from its checkout (git init
// --separate-git-dir) does not say where that is, but the project that was declared there does.
func (h *Home) mainCheckout(common string) (string, error) {
	bare, tree := false, ""
	for _, f := range []string{"config", "config.worktree"} {
		b, _ := os.ReadFile(filepath.Join(common, f))
		section := ""
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); strings.HasPrefix(l, "[") {
				section, l, _ = strings.Cut(l, "]")
			}
			key, value, given := strings.Cut(l, "=")
			value = strings.Trim(strings.TrimSpace(value), `"`)
			switch strings.ToLower(section + strings.TrimSpace(key)) {
			case "[corebare":
				v := strings.ToLower(value)
				bare = !given || v == "true" || v == "yes" || v == "on" || v == "1"
			case "[coreworktree": // of a submodule
				tree = value
			}
		}
	}
	switch {
	case bare:
		return "", noKeep{error: fmt.Errorf("this is a linked git work tree, which git worktree remove deletes with the originals in it, and %s has no main checkout: store from a clone of its own, or name a source outside of the project", common), sure: true}
	case tree != "":
		return wholePath(tree, common), nil
	}
	folders, _, _ := h.list() // not h.folders, which asks where we are
	for _, f := range folders {
		for d := resolved(f); isProject(f) && filepath.Dir(d) != d; d = filepath.Dir(d) {
			if resolved(gitDir(d)) == resolved(common) {
				return d, nil
			}
		}
	}
	if filepath.Base(common) == ".git" && checkedOut(common) {
		return filepath.Dir(common), nil
	}
	return "", noKeep{error: fmt.Errorf("this is a linked git work tree, which git worktree remove deletes with the originals in it, and its repository %s lies apart and does not say where the main checkout is: declare the project there once (keep declare --here), and it is found by the list", common), sure: false}
}

// checkedOut says that the folder around a repository called .git is its main checkout. With --separate-git-dir a repository
// elsewhere can be called so too; git writes nothing down about that, and takes the folder around it for the checkout itself.
// What tells is the index: at least half of the names at its top are there. The beginning of it is enough.
func checkedOut(common string) bool {
	f, err := os.Open(filepath.Join(common, "index"))
	if err != nil {
		return false
	}
	defer f.Close()
	names, there := map[string]bool{}, 0
	for _, p := range indexed(bufio.NewReader(f), hashSize(common), 1000) {
		top, _, _ := strings.Cut(p, "/")
		if names[top] {
			continue
		}
		names[top] = true
		if _, err := os.Lstat(filepath.Join(filepath.Dir(common), top)); err == nil {
			there++
		}
	}
	return there > 0 && there*2 >= len(names)
}

func hashSize(common string) int {
	b, _ := os.ReadFile(filepath.Join(common, "config"))
	if objectFormat.Match(b) {
		return 32
	}
	return 20
}

var objectFormat = regexp.MustCompile(`(?mi)^\s*objectformat\s*=\s*"?sha256`)

// indexed reads the first paths of a git index (gitformat-index) that are meant to be on the disk. What it does not understand ends it.
func indexed(r *bufio.Reader, hash, most int) (out []string) {
	var head struct {
		Sign           [4]byte
		Version, Count uint32
	}
	if binary.Read(r, binary.BigEndian, &head) != nil || string(head.Sign[:]) != "DIRC" || head.Version < 2 || head.Version > 4 {
		return nil
	}
	last, fixed := "", make([]byte, 40+hash+2)
	for range head.Count {
		if len(out) == most {
			break
		}
		if _, err := io.ReadFull(r, fixed); err != nil {
			return out
		}
		size, sparse := len(fixed), false
		if fixed[size-2]&0x40 != 0 { // more flags
			size += 2
			more := make([]byte, 2)
			_, _ = io.ReadFull(r, more)
			sparse = more[0]&0x40 != 0 // skip-worktree: a sparse checkout leaves it out on purpose
		}
		same := 0
		if head.Version == 4 { // so much of the end of the path before is left out, and the rest stays
			drop := 0
			for more := true; more; {
				b, err := r.ReadByte()
				if err != nil {
					return out
				}
				drop, more = drop<<7|int(b&0x7f), b&0x80 != 0
				if more {
					drop++
				}
			}
			if same = len(last) - drop; drop < 0 || same < 0 {
				return out
			}
		}
		rest, err := r.ReadString(0)
		if err != nil {
			return out
		}
		last = last[:same] + rest[:len(rest)-1]
		if !sparse {
			out = append(out, last)
		}
		if head.Version < 4 { // filled up to a multiple of 8
			_, _ = r.Discard((8 - (size+len(rest))%8) % 8)
		}
	}
	return out
}
