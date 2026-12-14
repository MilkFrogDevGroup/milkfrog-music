package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
)

type diskStorage struct{}

func (diskStorage) Create(dir, name string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", errors.New("请选择有效的下载目录")
	}
	p := filepath.Join(dir, name)
	f, err := os.OpenFile(p+".part", os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	if err = f.Close(); err != nil {
		os.Remove(p + ".part")
		return "", err
	}
	return p, nil
}

func (diskStorage) Write(ctx context.Context, p, src string) error {
	f, err := os.OpenFile(p+".part", os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return copyAudio(ctx, f, src)
}

func copyAudio(ctx context.Context, f *os.File, src string) error {
	defer f.Close()
	r, err := os.Open(src)
	if err != nil {
		return err
	}
	defer r.Close()
	if _, err = copyWithContext(ctx, f, r); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	return f.Close()
}

var errDuplicateName = errors.New("下载目录中已有同名文件，未覆盖")

func (diskStorage) Publish(p, name string) (string, error) {
	dest := filepath.Join(filepath.Dir(p), name)
	if err := publishExclusive(p+".part", dest); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", errDuplicateName
		}
		return "", err
	}
	syncDir(filepath.Dir(dest))
	return dest, nil
}

func (diskStorage) Open(p string) (*os.File, error) { return os.Open(p) }
func (diskStorage) Remove(p string) error           { return os.Remove(p) }
func (diskStorage) Recover(dir, name, p string) error {
	if name == "" || filepath.Base(name) != name {
		return errors.New("无效的下载记录")
	}
	if !filepath.IsAbs(dir) {
		return errors.New("无效的下载记录目录")
	}
	target := filepath.Join(dir, name)
	if p != "" && p != target {
		return errors.New("下载记录路径不匹配")
	}
	if err := os.Remove(target + ".part"); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if p != "" {
		if err := os.Remove(p); !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
