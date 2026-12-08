package library

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

func publishExclusive(old, new string) error {
	a, err := windows.UTF16PtrFromString(old)
	if err != nil {
		return err
	}
	b, err := windows.UTF16PtrFromString(new)
	if err != nil {
		return err
	}
	return windows.MoveFile(a, b)
}

func legacyDownloadDir() (string, error) {
	p, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, 0)
	return filepath.Join(p, "MilkFrog Music"), err
}

func musicDirectory() (string, error) { return windows.KnownFolderPath(windows.FOLDERID_Music, 0) }
