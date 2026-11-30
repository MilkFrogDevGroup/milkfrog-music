package unlock

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

// A cancelled lookup must stop ffmpeg/QuickJS descendants as well as Python.
func androidProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
}
