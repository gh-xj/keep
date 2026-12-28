package store

import (
	"io/fs"
	"syscall"
)

// changed is when the file or anything about it was last touched; no program can set it back.
func changed(t *syscall.Stat_t) (sec, nsec int64) { return t.Ctimespec.Sec, t.Ctimespec.Nsec }

// inCloud reads the flag SF_DATALESS.
func inCloud(i fs.FileInfo) bool {
	t, ok := i.Sys().(*syscall.Stat_t)
	return ok && t.Flags&0x40000000 != 0
}
