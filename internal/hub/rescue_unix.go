//go:build !windows

package hub

import "syscall"

func sameDrive(a, b string) bool {
	var x, y syscall.Stat_t
	return syscall.Stat(nearestThere(a), &x) == nil && syscall.Stat(nearestThere(b), &y) == nil && x.Dev == y.Dev
}
