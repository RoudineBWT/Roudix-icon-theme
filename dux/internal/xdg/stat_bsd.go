//go:build freebsd || darwin || netbsd || openbsd || dragonfly

package xdg

import (
	"fmt"
	"syscall"
)

// FileState returns "dev:ino:size:mtime_ns:ctime_ns" for path, or "-" when stat fails.
func FileState(path string) string {
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return "-"
	}
	return fmt.Sprintf("%d:%d:%d:%d:%d", st.Dev, st.Ino, st.Size, st.Mtimespec.Nano(), st.Ctimespec.Nano())
}
