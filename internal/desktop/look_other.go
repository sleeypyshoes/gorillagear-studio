//go:build !windows

package desktop

// Only Windows lets one program say this about the windows of another.
func (l Look) dress(profile string) {}
