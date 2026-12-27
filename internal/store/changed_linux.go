package store

import "syscall"

// changed is when the file or anything about it was last touched; no program can set it back.
func changed(t *syscall.Stat_t) (sec, nsec int64) { return int64(t.Ctim.Sec), int64(t.Ctim.Nsec) }
