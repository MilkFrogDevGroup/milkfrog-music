//go:build !android

package library

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

type PlatformStorage struct{ diskStorage }

// Both the download worker and the folder button resolve the same destination.
func downloadDirectory(dir string) (string, error) {
	if dir == "" {
		p, err := systemMusicRoot()
		if err != nil {
			return "", err
		}
		return p, os.MkdirAll(p, 0755)
	}
	if !filepath.IsAbs(dir) {
		return "", errors.New("请选择有效的下载目录")
	}
	st, err := os.Stat(dir)
	if err != nil {
		return "", err
	}
	if !st.IsDir() {
		return "", errors.New("保存位置不是目录")
	}
	return dir, nil
}
func (PlatformStorage) Create(dir, name string) (string, error) {
	p, err := downloadDirectory(dir)
	if err != nil {
		return "", err
	}
	return diskStorage{}.Create(p, name)
}
func OpenDownloadDirectory(dir string) error {
	p, err := downloadDirectory(dir)
	if err != nil {
		return err
	}
	return mygo.Shell.OpenPath(p)
}
func defaultRecoveryDir(old bool) (string, error) {
	if old {
		return legacyDownloadDir()
	}
	return systemMusicRoot()
}

func PickDirectory(parent *mygo.Window, title string) (string, error) {
	if title == "" {
		title = "选择目录"
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: parent, Title: title, Directory: true, CreateDirectories: true})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// SkinFile is a skin the listener picked from the system file browser.
type SkinFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// PickSkinFile is the phone's file browser; the desktop adds skin folders
// in the settings instead.
func PickSkinFile() (SkinFile, error) {
	return SkinFile{}, errors.New("当前平台不支持从文件导入皮肤")
}
