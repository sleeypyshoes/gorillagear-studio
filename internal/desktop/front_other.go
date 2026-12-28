//go:build !windows

package desktop

func raise(string, bool) bool { return false }

func letFront() {}
