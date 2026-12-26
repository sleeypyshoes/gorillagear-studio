package premiere

import (
	"os/exec"
	"syscall"
)

// quiet keeps a console window from opening.
func quiet(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
