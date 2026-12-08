package library

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

func writeJSON(path string, value any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".write-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(value)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	syncDir(filepath.Dir(path))
	return nil
}

func readJSON(path string, value any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(f).Decode(value)
}

func syncDir(path string) {
	if f, err := os.Open(path); err == nil {
		_ = f.Sync() // some platforms do not support fsync on directories
		f.Close()
	}
}

func token() string { return rand.Text() }

func copyWithContext(ctx interface{ Err() error }, dst io.Writer, src io.Reader) (int64, error) {
	return io.Copy(dst, checkedReader{ctx, src})
}

type checkedReader struct {
	ctx interface{ Err() error }
	io.Reader
}

func (r checkedReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.Reader.Read(p)
}
