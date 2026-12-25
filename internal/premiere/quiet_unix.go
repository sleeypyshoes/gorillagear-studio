//go:build !windows

package premiere

import "os/exec"

func quiet(*exec.Cmd) {}
