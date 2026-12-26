//go:build !windows

package suite

import "os/exec"

// Quiet keeps a console window from opening.
func Quiet(*exec.Cmd) {}
