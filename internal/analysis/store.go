package analysis

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
)

// A Store keeps what was heard of each song, a file apiece, so that a song
// is analyzed once however often it plays.
type Store struct {
	dir string
}

// NewStore returns a store in dir, which it makes when it writes.
func NewStore(dir string) *Store { return &Store{dir: dir} }

// Dir is where the store keeps what it heard, or "" without one.
func (s *Store) Dir() string {
	if s == nil {
		return ""
	}
	return s.dir
}

// Get returns what was heard of the song id, if it was heard already, as
// this version of the analysis hears it.
func (s *Store) Get(id int64) (Analysis, bool) {
	if s == nil || s.dir == "" {
		return Analysis{}, false
	}
	b, err := os.ReadFile(s.path(id))
	if err != nil {
		return Analysis{}, false
	}
	var a Analysis
	if json.Unmarshal(b, &a) != nil || a.Version != Version || a.ID != id {
		return Analysis{}, false
	}
	return a, true
}

// Put keeps what was heard of a song.
func (s *Store) Put(a Analysis) error {
	if s == nil || s.dir == "" {
		return nil
	}
	a.Version = Version
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	path := s.path(a.ID)
	// Written beside it, then moved over: a song is never half heard.
	if err := os.WriteFile(path+".part", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".part", path)
}

// Forget drops what was heard of a song.
func (s *Store) Forget(id int64) error {
	if s == nil || s.dir == "" {
		return nil
	}
	err := os.Remove(s.path(id))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *Store) path(id int64) string {
	return filepath.Join(s.dir, strconv.FormatInt(id, 10)+".json")
}
