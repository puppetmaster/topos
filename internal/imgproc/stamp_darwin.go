//go:build darwin

package imgproc

import (
	"os"
	"syscall"
)

// ctimeNS : voir stamp_linux.go.
func ctimeNS(fi os.FileInfo) (int64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int64(st.Ctimespec.Sec)*1e9 + int64(st.Ctimespec.Nsec), true
}
