//go:build !windows

package suite

import (
	"os"
	"syscall"
)

// ownFile says whether only this person, or the system, could have written
// the file or folder. A note that says which program to start is believed
// only then.
func ownFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	if info.Mode().Perm()&0o002 != 0 && info.Mode()&os.ModeSticky == 0 {
		return false // anyone on this machine may write it
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	return !ok || st.Uid == 0 || int(st.Uid) == os.Getuid()
}
