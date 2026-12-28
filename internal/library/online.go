//go:build !windows

package library

import "io/fs"

// onlineOnly says whether opening a file would first fetch it from a cloud.
func onlineOnly(fs.FileInfo) bool { return false }
