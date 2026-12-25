//go:build !windows

package desktop

import (
	"os"
	"os/exec"
	"syscall"
)

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func askToClose(p *os.Process) { p.Signal(syscall.SIGTERM) }
