package store

import (
	"io/fs"
	"syscall"
)

// changed is when the file or anything about it was last touched; no program can set it back.
func changed(t *syscall.Stat_t) (sec, nsec int64) { return int64(t.Ctim.Sec), int64(t.Ctim.Nsec) }

func inCloud(fs.FileInfo) bool { return false }
