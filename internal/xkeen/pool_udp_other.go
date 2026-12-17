//go:build !linux

package xkeen

import "os/exec"

func setProbeLifetime(cmd *exec.Cmd) {}
