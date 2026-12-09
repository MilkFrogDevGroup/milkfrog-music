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

// MusicRoot is the folder the scan reads, which the sidebar's tree hangs
// under. It is empty when there is no such folder to show.
func MusicRoot() string {
	root, err := systemMusicRoot()
	if err != nil {
		return ""
	}
	return root
}

// listMusic reads every configured root, skipping each that is not there, and
// reports the first failure only when none could be read. A file under two
// roots is one file.
func listMusic(ctx context.Context, roots []string) ([]musicFile, error) {
	if roots == nil {
		root, err := systemMusicRoot()
		if err != nil {
			return nil, err
		}
		roots = []string{root}
	}
	var files []musicFile
	seen := make(map[string]bool)
	var firstErr error
	for _, root := range roots {
		got, err := walkMusic(ctx, root)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		for _, f := range got {
			if seen[f.Location] {
				continue
			}
			seen[f.Location] = true
			files = append(files, f)
		}
	}
	if len(files) == 0 && firstErr != nil {
		return nil, firstErr
	}
	return files, nil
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
