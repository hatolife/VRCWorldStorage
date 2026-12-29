//go:build !windows

package desktop

import "os/exec"

func hideConsole(cmd *exec.Cmd) {}
