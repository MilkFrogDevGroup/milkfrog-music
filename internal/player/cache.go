package player

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"milkfrog-music/internal/netease"
)

// Older sidecars do not identify their source and may contain a mismatched replacement.
const cacheVersion = 1

type cacheMetadata struct {
	netease.Stream
	Version int `json:"version"`
}

// Cache keeps the songs played on disk, so that they play again at once,
// and without the network: each as <id>-<level>.mp3 or .flac, with what
// its stream was beside it in <id>-<level>.json. Direct YouTube
// audio keeps a separate <id>-youtube.m4a entry. Once they take more than
// the limit, those played longest ago go first.
type Cache struct {
	dir string

	mu    sync.Mutex
	limit int64 // in bytes; 0 keeps nothing
}

// NewCache returns a cache in dir of limit bytes.
func NewCache(dir string, limit int64) *Cache {
	return &Cache{dir: dir, limit: limit}
}

// SetLimit changes how much the cache may take, and drops what is over.
func (c *Cache) SetLimit(limit int64) {
	c.mu.Lock()
	c.limit = limit
	c.mu.Unlock()
	c.prune("")
}

func cacheKey(id int64, level string) string { return fmt.Sprintf("%d-%s", id, level) }

// Dir is where the cache keeps its songs, or "" without a cache.
func (c *Cache) Dir() string {
	if c == nil {
		return ""
	}
	return c.dir
}

// keepable reports whether a song of level and type ext may be kept: they
// name its file, so only those known, which keep it in the cache's folder.
func keepable(level, ext string) bool {
	return slices.Contains(netease.Levels, level) && (ext == "mp3" || ext == "flac" || ext == "m4a" && supportsM4A)
}

// lookup returns a cached song at level or better, or a direct YouTube fallback.
func (c *Cache) lookup(id int64, level string) (*download, *netease.Stream, bool) {
	return c.lookupAudio(id, level, true)
}

func (c *Cache) lookupAudio(id int64, level string, fallback bool) (*download, *netease.Stream, bool) {
	if c == nil {
		return nil, nil, false
	}
	at := max(slices.Index(netease.Levels, level), 0)
	keys := make([]string, 0, len(netease.Levels)-at+1)
	for _, lv := range netease.Levels[at:] {
		keys = append(keys, cacheKey(id, lv))
	}
	if supportsM4A && fallback {
		// Keep AAC separate so it doesn't replace a normal source at the same level.
		keys = append(keys, cacheKey(id, "youtube"))
	}
	for _, key := range keys {
		data, err := os.ReadFile(filepath.Join(c.dir, key+".json"))
		if err != nil {
			continue
		}
		var meta cacheMetadata
		if json.Unmarshal(data, &meta) != nil || meta.Version != cacheVersion || !keepable(meta.Level, meta.Type) {
			continue
		}
		if key != audioCacheKey(id, &meta.Stream) {
			continue
		}
		st := &meta.Stream
		path := filepath.Join(c.dir, key+"."+st.Type)
		f, err := openCachedAudio(path, st.Type)
		if err != nil {
			continue
		}
		if info, err := f.Stat(); err != nil || info.Size() != st.Size {
			f.Close()
			continue
		}
		// Played now: the last to go.
		now := time.Now()
		os.Chtimes(path, now, now)
		d := opened(f, st.Size)
		d.localM4A = st.Type == "m4a"
		return d, st, true
	}
	return nil, nil, false
}

func audioCacheKey(id int64, st *netease.Stream) string {
	if st.Type == "m4a" {
		return cacheKey(id, "youtube")
	}
	return cacheKey(id, st.Level)
}

// download fetches the song of the stream st into a file, to keep once it
// has all come in; or into memory, if the cache would not keep it.
func (c *Cache) download(id int64, st *netease.Stream) *download {
	part := c.part(st)
	if part == nil {
		return startDownload(st.URL, st.Size, nil, nil)
	}
	return startDownload(st.URL, st.Size, part, func(path string, n int64) (string, bool) {
		return c.keep(id, st, path, n)
	})
}

// openLocal opens the song at path, kept in the cache when it may be: a
// source that fetched it to a file rather than found a URL.
func (c *Cache) openLocal(id int64, st *netease.Stream, path string) (*download, error) {
	size := st.Size
	if info, err := os.Stat(path); err == nil {
		size = info.Size()
		st.Size = size
	}
	if c != nil && st.Type != "m4a" {
		if kept, ok := c.keep(id, st, path, size); ok {
			f, err := os.Open(kept)
			if err != nil {
				return nil, err
			}
			return opened(f, size), nil
		}
	}
	f, err := openCachedAudio(path, st.Type)
	if err != nil {
		return nil, err
	}
	d := openedAt(f, size, path)
	d.localM4A = st.Type == "m4a" && supportsM4A
	return d, nil
}

func openCachedAudio(path, format string) (*os.File, error) {
	if format == "m4a" && supportsM4A {
		return openM4AFile(path)
	}
	return os.Open(path)
}

// Keep a direct download only once its track has been opened successfully.
// The AAC file handle allows renaming while its decoders are reading.
func (c *Cache) keepM4A(id int64, st *netease.Stream, d *download) {
	if c == nil || !d.localM4A {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.part != "" {
		if _, ok := c.keep(id, st, d.part, d.size); ok {
			d.part = ""
		}
	}
}

// part makes a file for a song of the stream st to come into, or returns
// nil if the cache would not keep it. Each has a name of its own: the same
// song played again while it still comes in has another.
func (c *Cache) part(st *netease.Stream) *os.File {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	limit := c.limit
	c.mu.Unlock()
	// A song of more than a quarter of it would push out too many.
	if limit <= 0 || st.Size > limit/4 {
		return nil
	}
	if os.MkdirAll(c.dir, 0o700) != nil {
		return nil
	}
	f, err := os.CreateTemp(c.dir, "*.part")
	if err != nil {
		return nil
	}
	return f
}

// keep keeps the song of the stream st, n bytes, from the file part, which
// is closed, and drops what is over the limit then. It returns where the
// song is: kept, or still at part.
func (c *Cache) keep(id int64, st *netease.Stream, part string, n int64) (string, bool) {
	c.mu.Lock()
	limit := c.limit
	c.mu.Unlock()
	if n > limit/4 {
		return part, false
	}
	kept := *st
	if kept.Type == "" {
		kept.Type = "mp3"
	}
	kept.Size = n
	if !keepable(kept.Level, kept.Type) {
		return part, false
	}
	key := audioCacheKey(id, &kept)
	meta, _ := json.Marshal(cacheMetadata{Stream: kept, Version: cacheVersion})
	path := filepath.Join(c.dir, key+"."+kept.Type)
	if os.Rename(part, path) != nil {
		return part, false
	}
	os.WriteFile(filepath.Join(c.dir, key+".json"), meta, 0o600)
	c.prune(path)
	return path, true
}

// Size returns how many bytes the songs kept take.
func (c *Cache) Size() int64 {
	var n int64
	for _, f := range c.songs() {
		n += f.size
	}
	return n
}

// Clear drops every song kept.
func (c *Cache) Clear() {
	for _, f := range c.songs() {
		c.remove(f.path)
	}
}

type cachedSong struct {
	path string
	size int64
	used time.Time
}

func (c *Cache) songs() []cachedSong {
	entries, _ := os.ReadDir(c.dir)
	var out []cachedSong
	for _, e := range entries {
		ext := filepath.Ext(e.Name())
		if ext != ".mp3" && ext != ".flac" && ext != ".m4a" {
			continue
		}
		// Only the cache's own songs, <id>-<level>: a source may leave
		// the file it fetched beside them.
		base := strings.TrimSuffix(e.Name(), ext)
		id, level, ok := strings.Cut(base, "-")
		if !ok || !(ext == ".m4a" && level == "youtube" || ext != ".m4a" && slices.Contains(netease.Levels, level)) {
			continue
		}
		if _, err := strconv.ParseInt(id, 10, 64); err != nil {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, cachedSong{filepath.Join(c.dir, e.Name()), info.Size(), info.ModTime()})
	}
	return out
}

func (c *Cache) remove(path string) {
	os.Remove(path)
	os.Remove(strings.TrimSuffix(path, filepath.Ext(path)) + ".json")
}

// prune drops the songs played longest ago until the rest fit the limit,
// but keep, the song just kept.
func (c *Cache) prune(keep string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.dropParts()
	songs := c.songs()
	slices.SortFunc(songs, func(a, b cachedSong) int { return a.used.Compare(b.used) })
	var total int64
	for _, f := range songs {
		total += f.size
	}
	for _, f := range songs {
		if total <= c.limit {
			return
		}
		if f.path != keep {
			c.remove(f.path)
			total -= f.size
		}
	}
}

// dropParts removes the files of songs that never all came in, left by an
// app that quit as they came: one coming in is written to every moment.
func (c *Cache) dropParts() {
	parts, _ := filepath.Glob(filepath.Join(c.dir, "*.part"))
	for _, path := range parts {
		if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) > time.Hour {
			os.Remove(path)
		}
	}
	// A source that fetched a song into the cache's folder and was quit
	// before the player took it leaves it here.
	fetched, _ := filepath.Glob(filepath.Join(c.dir, "yt-*"))
	for _, path := range fetched {
		if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
			os.Remove(path)
		}
	}
}
