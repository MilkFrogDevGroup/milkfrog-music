//go:build !windows

package library

import (
	"path/filepath"

	"github.com/egoist/mygo"
)

func legacyDownloadDir() (string, error) {
	p, err := mygo.App.Path(mygo.PathDownloads)
	return filepath.Join(p, "MilkFrog Music"), err
}

func musicDirectory() (string, error) { return mygo.App.Path(mygo.PathMusic) }
