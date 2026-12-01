//go:build !windows && !android

package unlock

import "os/exec"

func hideToolWindow(cmd *exec.Cmd) {}
