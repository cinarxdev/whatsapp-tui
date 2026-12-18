//go:build !windows

package proc

import "os/exec"

func Hide(*exec.Cmd) {}

func Start(cmd *exec.Cmd) error { return cmd.Start() }
