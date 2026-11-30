//go:build !android

package unlock

import "os/exec"

func androidProcessGroup(*exec.Cmd) {}
