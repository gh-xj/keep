package cli

import "syscall"

func changed(t *syscall.Stat_t) (sec, nsec int64) {
	return int64(t.Ctimespec.Sec), int64(t.Ctimespec.Nsec)
}
