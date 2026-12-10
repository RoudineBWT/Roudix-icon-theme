//go:build linux && arm64

package build

import (
	"runtime"
	"syscall"
	"unsafe"
)

const (
	atFDCWD        = ^uintptr(99) // AT_FDCWD (-100)
	sysRenameat2   = 276
	renameExchange = 2
)

func exchangePaths(a, b string) bool {
	ap, err := syscall.BytePtrFromString(a)
	if err != nil {
		return false
	}
	bp, err := syscall.BytePtrFromString(b)
	if err != nil {
		return false
	}
	_, _, errno := syscall.Syscall6(
		sysRenameat2,
		atFDCWD,
		uintptr(unsafe.Pointer(ap)),
		atFDCWD,
		uintptr(unsafe.Pointer(bp)),
		renameExchange,
		0,
	)
	runtime.KeepAlive(ap)
	runtime.KeepAlive(bp)
	return errno == 0
}
