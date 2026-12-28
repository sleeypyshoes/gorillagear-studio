package library

import (
	"io/fs"
	"syscall"
)

// onlineOnly says whether opening a file would first fetch it from a cloud, as
// OneDrive does. Looking through a folder must not download all of it.
func onlineOnly(info fs.FileInfo) bool {
	const offline, onOpen, onData = 0x1000, 0x40000, 0x400000
	d, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && d.FileAttributes&(offline|onOpen|onData) != 0
}
