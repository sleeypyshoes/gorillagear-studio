package suite

import (
	"os/exec"
	"syscall"
)

// Quiet keeps a console window from opening.
func Quiet(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
