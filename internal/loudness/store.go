package loudness

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Store is separate from the approximate loudness/tempo/key analysis cache.
// Entries are addressed only by the SHA-256 of the complete encoded content.
type Store struct{ dir string }
type entry struct {
	Version int    `json:"version"`
	Digest  string `json:"sha256"`
	Result  Result `json:"measurement"`
}

func NewStore(dir string) *Store { return &Store{dir: dir} }
func validDigest(s string) bool  { b, err := hex.DecodeString(s); return err == nil && len(b) == 32 }
func (s *Store) Get(digest string) (Result, bool) {
	if s == nil || !validDigest(digest) {
		return Result{}, false
	}
	b, err := os.ReadFile(filepath.Join(s.dir, digest+".json"))
	var e entry
	if err != nil || json.Unmarshal(b, &e) != nil || e.Version != Version || e.Digest != digest || !e.Result.Valid() {
		return Result{}, false
	}
	return e.Result, true
}
func (s *Store) Put(digest string, r Result) error {
	if s == nil {
		return nil
	}
	if !validDigest(digest) || !r.Valid() {
		return errors.New("loudness: invalid cache result")
	}
	b, err := json.Marshal(entry{Version, digest, r})
	if err != nil {
		return err
	}
	if err = os.MkdirAll(s.dir, 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.dir, ".loudness-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(name, filepath.Join(s.dir, digest+".json"))
}
