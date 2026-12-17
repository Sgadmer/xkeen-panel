package xkeen

import (
	"os/exec"
	"syscall"
)

// A panel crash must not leave a temporary core behind.
func setProbeLifetime(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
