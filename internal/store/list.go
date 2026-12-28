package store

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// readFileList reads put --list: a file a line, then a tab and its address, or more notes as key=value. It gives
// the paths and, by the name each file gets in the arrival, its notes.
func (s *Source) readFileList(list []byte) (paths []string, notes map[string]map[string]string, err error) {
	if list == nil {
		return nil, nil, nil
	}
	if s.Kind == Rows {
		return nil, nil, ErrUsage{"--list is for files; a rows source keeps what each row says"}
	}
	notes = map[string]map[string]string{}
	for n, l := range strings.Split(string(list), "\n") {
		if l = strings.TrimRight(l, "\r"); strings.TrimSpace(l) == "" {
			continue
		}
		f := strings.Split(l, "\t")
		if len(f) < 2 {
			return nil, nil, ErrUsage{fmt.Sprintf("--list, line %d: a file, a tab, and its address: printf '%%s\\t%%s\\n' page.html https://example.org/page", n+1)}
		}
		for i, v := range f[1:] {
			if strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "http://") {
				f[i+1] = "from=" + v
			}
		}
		its, err := readNotes(f[1:])
		if err != nil {
			return nil, nil, ErrUsage{fmt.Sprintf("--list, line %d: after the file come its address or notes, a tab before each; as for --note: %s", n+1, strings.TrimPrefix(err.Error(), "--note "))}
		}
		if i, err := os.Stat(f[0]); err == nil && !i.Mode().IsRegular() {
			return nil, nil, ErrUsage{fmt.Sprintf("--list, line %d: that is a folder; an address belongs to one file", n+1)}
		}
		paths = append(paths, f[0])
		if old, ok := notes[filepath.Base(f[0])]; ok && !maps.Equal(old, its) { // one of them would be lost
			return nil, nil, fmt.Errorf("--list, line %d: two files would be called %s, with another address or other notes. %s", n+1, filepath.Base(f[0]), nothingStored)
		}
		notes[filepath.Base(f[0])] = its // two of one name with other bytes are refused by gather
	}
	if len(paths) == 0 {
		return nil, nil, ErrUsage{"--list: there is no file in it. " + nothingStored}
	}
	return paths, notes, nil
}
