package store

import (
	"encoding/hex"
	"syscall"
	"unsafe"
)

// hardware gives the UUID of this Mac, the one ioreg calls IOPlatformUUID; asking the kernel takes no program and no time.
func hardware() string {
	var id [16]byte
	var wait syscall.Timespec
	_, _, e := syscall.Syscall(syscall.SYS_GETHOSTUUID, uintptr(unsafe.Pointer(&id[0])), uintptr(unsafe.Pointer(&wait)), 0)
	if e != 0 || id == [16]byte{} {
		return ""
	}
	return hex.EncodeToString(id[:])
}
