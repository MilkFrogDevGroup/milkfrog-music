package unlock

import (
	"os/exec"
	"syscall"
)

// Background source lookups must not open console windows over the player.
func hideToolWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
