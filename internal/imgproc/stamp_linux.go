//go:build linux

package imgproc

import (
	"os"
	"syscall"
)

// ctimeNS renvoie la date de changement d'inode (ns) : elle avance à chaque
// écriture et ne peut pas être posée par l'utilisateur (contrairement à mtime).
func ctimeNS(fi os.FileInfo) (int64, bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return int64(st.Ctim.Sec)*1e9 + int64(st.Ctim.Nsec), true
}
