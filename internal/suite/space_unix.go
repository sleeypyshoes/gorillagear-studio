//go:build !windows

package suite

import "syscall"

// Space is how much of the drive holding path is free for this person, and its size, in bytes.
func Space(path string) (free, total uint64, err error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, 0, err
	}
	size := uint64(s.Bsize)
	return uint64(s.Bavail) * size, uint64(s.Blocks) * size, nil
}
