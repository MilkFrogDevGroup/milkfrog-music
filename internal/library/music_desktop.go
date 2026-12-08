//go:build !android

package library

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

func systemMusicRoot() (string, error) {
	root, e := musicDirectory()
	if e != nil {
		return "", e
	}
	home, _ := os.UserHomeDir()
	if !filepath.IsAbs(root) || filepath.Clean(root) == filepath.Clean(home) || filepath.Dir(root) == root {
		return "", errors.New("未配置独立的系统音乐目录")
	}
	return root, nil
}

func listMusic(ctx context.Context) ([]musicFile, error) {
	root, err := systemMusicRoot()
	if err != nil {
		return nil, err
	}
	return walkMusic(ctx, root)
}
func walkMusic(ctx context.Context, root string) ([]musicFile, error) {
	var files []musicFile
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err = ctx.Err(); err != nil {
			return err
		}
		if path == root && !d.IsDir() {
			return errors.New("音乐目录不可用")
		}
		if path != root && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() || !supported(d.Name()) {
			return nil
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		files = append(files, musicFile{Location: path, Filename: d.Name(), Size: st.Size(), Modified: st.ModTime().UnixNano()})
		return nil
	})
	return files, err
}
