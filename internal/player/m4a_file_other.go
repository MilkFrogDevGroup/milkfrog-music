//go:build !windows

package player

import "os"

func openM4AFile(path string) (*os.File, error) { return os.Open(path) }
