package store

import (
	"syscall"
	"unsafe"
)

// downloadedFrom gives the addresses macOS noted when the file was downloaded.
func downloadedFrom(file string) []string {
	p, err := syscall.BytePtrFromString(file)
	if err != nil {
		return nil
	}
	name, _ := syscall.BytePtrFromString("com.apple.metadata:kMDItemWhereFroms")
	b := make([]byte, 1<<16)
	n, _, e := syscall.Syscall6(syscall.SYS_GETXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0, 0)
	if e != 0 {
		return nil
	}
	return addresses(b[:n])
}
