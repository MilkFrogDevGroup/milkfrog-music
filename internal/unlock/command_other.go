//go:build !windows

package unlock

import "os/exec"

func hideToolWindow(cmd *exec.Cmd) {}
