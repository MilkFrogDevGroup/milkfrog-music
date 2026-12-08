// Package localart addresses embedded pictures by content hash, never by a path supplied by a track.
package localart

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
)

const Prefix = "milkfrog-cover:"

func path(key string) (string, error) {
	hash := strings.TrimPrefix(key, Prefix)
	if len(hash) != 64 || !strings.HasPrefix(key, Prefix) {
		return "", os.ErrInvalid
	}
	if _, err := hex.DecodeString(hash); err != nil {
		return "", err
	}
	root, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "library", "artwork", hash), nil
}
func Read(key string) ([]byte, error) {
	p, e := path(key)
	if e != nil {
		return nil, e
	}
	return os.ReadFile(p)
}
func Store(b []byte) string {
	if len(b) == 0 || len(b) > 8<<20 {
		return ""
	}
	sum := sha256.Sum256(b)
	key := Prefix + hex.EncodeToString(sum[:])
	p, e := path(key)
	if e != nil {
		return ""
	}
	if _, e = os.Stat(p); e == nil {
		return key
	}
	if os.MkdirAll(filepath.Dir(p), 0700) != nil {
		return ""
	}
	f, e := os.CreateTemp(filepath.Dir(p), ".cover-*")
	if e != nil {
		return ""
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil || ce != nil || os.Rename(f.Name(), p) != nil {
		return ""
	}
	return key
}
