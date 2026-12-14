package player

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	sourcepkg "milkfrog-music/internal/source"
)

// v2 sidecars identify the track, the source that served it, the actual
// quality and format, and when the URL lapses. Older sidecars do not identify
// their source and may contain a mismatched replacement; version 0 stays
// rejected, while version 1 is read for migration.
const (
	cacheVersion       = 2
	cacheVersionLegacy = 1
)

type cacheMetadata struct {
	netease.Stream
	Version     int                   `json:"version"`
	Source      sourcepkg.SourceID    `json:"source,omitempty"`
	TrackSource sourcepkg.SourceID    `json:"track_source,omitempty"`
	TrackID     string                `json:"track_id,omitempty"`
	Quality     sourcepkg.Quality     `json:"quality,omitempty"`
	Format      sourcepkg.AudioFormat `json:"format,omitempty"`
	ExpiresAt   time.Time             `json:"expires_at,omitempty"`
	Key         string                `json:"key,omitempty"`
}

// cacheMeta is what the player knows about a stream when it writes the cache.
// Source is the provider that actually served it; Ref is the track identity.
type cacheMeta struct {
	Ref       sourcepkg.Ref
	Source    sourcepkg.SourceID
	Quality   sourcepkg.Quality
	Format    sourcepkg.AudioFormat
	ExpiresAt time.Time
}

// Cache keeps the songs played on disk, so that they play again at once,
// and without the network: each as <id>-<level>.mp3 or .flac, with what
// its stream was beside it in <id>-<level>.json. Other sources use a
// hashed s-<source+id>-<level> name. Direct YouTube audio keeps a separate
// <id>-youtube.m4a entry. Once they take more than the limit, those played
// longest ago go first.
//
// New sidecars are v2: they record the track ref, the actual serving source,
// quality, format, a canonical key and StreamInfo.ExpiresAt. The filename
// stays in the old shape for SourceNetEase so v1 files keep playing; a v1
// sidecar is still read and only rewritten when the song is fetched again.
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

// cacheFileBase is the filename stem for a cached stream. NetEase numeric
// tracks keep the historical <id>-<level> name so every file written before
// the source engine still reads. Other sources hash source and id, so a
// path, Subsonic string id or any future opaque id is safe on disk and cannot
// collide with a NetEase track.
func cacheFileBase(ref sourcepkg.Ref, quality sourcepkg.Quality, format sourcepkg.AudioFormat) string {
	if ref.Source == "" {
		ref.Source = sourcepkg.SourceNetEase
	}
	slot := levelForQuality(quality)
	if format == sourcepkg.FormatM4A {
		slot = "youtube"
	}
	if slot == "" {
		slot = "unknown"
	}
	if id, ok := legacyNeteaseID(ref); ok {
		return cacheKey(id, slot)
	}
	sum := sha256.Sum256([]byte(string(ref.Source) + "\x00" + ref.ID))
	return "s-" + hex.EncodeToString(sum[:16]) + "-" + slot
}

func legacyNeteaseID(ref sourcepkg.Ref) (int64, bool) {
	if ref.Source != sourcepkg.SourceNetEase {
		return 0, false
	}
	id, err := strconv.ParseInt(ref.ID, 10, 64)
	return id, err == nil
}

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
	return c.lookupRef(sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: strconv.FormatInt(id, 10)}, qualityForLevel(level), fallback)
}

// lookupRef is the v2-aware cache lookup. It searches the requested quality
// and better, because a cache may hold a higher quality than the listener
// asked for, and validates the stored identity before using it.
func (c *Cache) lookupRef(ref sourcepkg.Ref, quality sourcepkg.Quality, fallback bool) (*download, *netease.Stream, bool) {
	return c.lookupProvider(ref, quality, fallback, "")
}
func (c *Cache) lookupProvider(ref sourcepkg.Ref, quality sourcepkg.Quality, fallback bool, provider sourcepkg.SourceID) (*download, *netease.Stream, bool) {
	if c == nil {
		return nil, nil, false
	}
	qualities := qualitiesAtLeast(quality)
	keys := make([]string, 0, len(qualities)+1)
	for _, q := range qualities {
		keys = append(keys, cacheFileBase(ref, q, ""))
	}
	legacyNetEase := false
	if ref.Source == "" || ref.Source == sourcepkg.SourceNetEase {
		_, legacyNetEase = legacyNeteaseID(sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: ref.ID})
	}
	if supportsM4A && (fallback || !legacyNetEase) {
		// Keep AAC separate so it doesn't replace a normal source at the same
		// level. A NetEase numeric track's AAC is the YouTube fallback, gated by
		// the switches; another source's own M4A is always its own file.
		keys = append(keys, cacheFileBase(ref, sourcepkg.QualityUnknown, sourcepkg.FormatM4A))
	}
	for _, key := range keys {
		data, err := os.ReadFile(filepath.Join(c.dir, key+".json"))
		if err != nil {
			continue
		}
		var meta cacheMetadata
		if json.Unmarshal(data, &meta) != nil || !validCacheMeta(&meta, ref, key) {
			continue
		}
		if provider != "" && meta.Source != provider && !(meta.Version == cacheVersionLegacy && provider == sourcepkg.SourceNetEase) {
			continue
		}
		if meta.Source.Private() && meta.Source != ref.Source && !sourcepkg.Linked(meta.Source) {
			continue
		}
		if ref.Source.Private() && meta.Source != ref.Source && !sourcepkg.Linked(ref.Source) {
			continue
		}
		st := &meta.Stream
		st.Provider = meta.Source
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

// validCacheMeta accepts v1 (source unknown, NetEase only) and v2 (identity,
// quality and format checked). Version 0 is the old unverified accompaniment
// format and stays rejected.
func validCacheMeta(meta *cacheMetadata, ref sourcepkg.Ref, key string) bool {
	if !keepable(meta.Level, meta.Type) {
		return false
	}
	quality := meta.Quality
	if quality == sourcepkg.QualityUnknown {
		quality = qualityForLevel(meta.Level)
	}
	format := meta.Format
	if format == "" {
		format = cacheFormat(meta.Type)
	}
	if key != cacheFileBase(ref, quality, format) {
		return false
	}
	switch meta.Version {
	case cacheVersionLegacy:
		return ref.Source == sourcepkg.SourceNetEase
	case cacheVersion:
		if meta.TrackSource != ref.Source || meta.TrackID != ref.ID || meta.Source == "" {
			return false
		}
		if meta.Key == "" || meta.Key != streamCacheKey(ref, quality, format) {
			return false
		}
		return meta.ExpiresAt.IsZero() || time.Now().Before(meta.ExpiresAt)
	default:
		return false
	}
}

// streamCacheKey is the v2 identity: track source, track id, actual quality,
// and format. The actual serving provider is stored separately as Source.
func streamCacheKey(ref sourcepkg.Ref, quality sourcepkg.Quality, format sourcepkg.AudioFormat) string {
	return string(ref.Source) + "/" + ref.ID + "/" + strconv.Itoa(int(quality)) + "/" + string(format)
}

func neteaseCacheMeta(id int64, level string) cacheMeta {
	return cacheMeta{
		Ref:     sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: strconv.FormatInt(id, 10)},
		Source:  sourcepkg.SourceNetEase,
		Quality: qualityForLevel(level),
	}
}

func audioCacheKey(id int64, st *netease.Stream) string {
	return cacheFileBase(sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: strconv.FormatInt(id, 10)},
		qualityForLevel(st.Level), cacheFormat(st.Type))
}

// download fetches the song of the stream st into a file, to keep once it
// has all come in; or into memory, if the cache would not keep it.
func (c *Cache) download(id int64, st *netease.Stream) *download {
	return c.downloadRef(id, st, neteaseCacheMeta(id, st.Level))
}

func (c *Cache) downloadRef(id int64, st *netease.Stream, meta cacheMeta) *download {
	snapshot := *st
	st = &snapshot
	part := c.part(st)
	if part == nil {
		return startDownload(st.URL, st.Size, nil, nil)
	}
	return startDownload(st.URL, st.Size, part, func(path string, n int64) (string, bool) {
		return c.keepRef(id, st, meta, path, n)
	})
}

// AAC decoders need a seekable, complete file, including when the cache is disabled.
func (c *Cache) fetchM4A(ctx context.Context, id int64, st *netease.Stream, meta cacheMeta, report func(string)) (*download, error) {
	part := c.part(st)
	if part == nil {
		dir := c.Dir()
		if dir != "" && os.MkdirAll(dir, 0700) != nil {
			dir = ""
		}
		var err error
		part, err = os.CreateTemp(dir, "milkfrog-*.part")
		if err != nil {
			return nil, err
		}
	}
	path := part.Name()
	err := part.Close()
	if err == nil {
		err = fetchAudio(ctx, st, path, report, "M4A")
	}
	if err == nil {
		var d *download
		d, err = c.openLocalRef(id, st, meta, path)
		if err == nil {
			return d, nil
		}
	}
	os.Remove(path)
	return nil, err
}

// openLocal opens the song at path, kept in the cache when it may be: a
// source that fetched it to a file rather than found a URL.
func (c *Cache) openLocal(id int64, st *netease.Stream, path string) (*download, error) {
	return c.openLocalRef(id, st, neteaseCacheMeta(id, st.Level), path)
}

func (c *Cache) openLocalRef(id int64, st *netease.Stream, meta cacheMeta, path string) (*download, error) {
	size := st.Size
	if info, err := os.Stat(path); err == nil {
		size = info.Size()
		st.Size = size
	}
	if c != nil && st.Type != "m4a" {
		if kept, ok := c.keepRef(id, st, meta, path, size); ok {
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
	c.keepM4ARef(id, st, neteaseCacheMeta(id, st.Level), d)
}

func (c *Cache) keepM4ARef(id int64, st *netease.Stream, meta cacheMeta, d *download) {
	if c == nil || !d.localM4A {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.part != "" {
		if _, ok := c.keepRef(id, st, meta, d.part, d.size); ok {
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
	return c.keepRef(id, st, neteaseCacheMeta(id, st.Level), part, n)
}

func (c *Cache) keepRef(id int64, st *netease.Stream, meta cacheMeta, part string, n int64) (string, bool) {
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
	if meta.Ref.Source == "" {
		meta.Ref = sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: strconv.FormatInt(id, 10)}
	}
	if meta.Ref.ID == "" {
		meta.Ref.ID = strconv.FormatInt(id, 10)
	}
	if meta.Source == "" {
		meta.Source = sourcepkg.SourceNetEase
	}
	if meta.Quality == sourcepkg.QualityUnknown {
		meta.Quality = qualityForLevel(kept.Level)
	}
	if meta.Format == "" {
		meta.Format = cacheFormat(kept.Type)
	}
	key := cacheFileBase(meta.Ref, meta.Quality, meta.Format)
	metadata, _ := json.Marshal(cacheMetadata{
		Stream:      kept,
		Version:     cacheVersion,
		Source:      meta.Source,
		TrackSource: meta.Ref.Source,
		TrackID:     meta.Ref.ID,
		Quality:     meta.Quality,
		Format:      meta.Format,
		ExpiresAt:   meta.ExpiresAt,
		Key:         streamCacheKey(meta.Ref, meta.Quality, meta.Format),
	})
	path := filepath.Join(c.dir, key+"."+kept.Type)
	if os.Rename(part, path) != nil {
		return part, false
	}
	os.WriteFile(filepath.Join(c.dir, key+".json"), metadata, 0o600)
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
		// Only the cache's own songs: the historical <id>-<level>, or the
		// hashed <source>-<id> name used by other sources. A source may
		// leave the file it fetched beside them.
		base := strings.TrimSuffix(e.Name(), ext)
		if !cacheFileBaseName(base, ext) {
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

func cacheFileBaseName(base, ext string) bool {
	if id, slot, ok := strings.Cut(base, "-"); ok && cacheSlot(slot, ext) {
		if _, err := strconv.ParseInt(id, 10, 64); err == nil {
			return true
		}
	}
	parts := strings.Split(base, "-")
	if len(parts) != 3 || parts[0] != "s" || len(parts[1]) != 32 || !cacheSlot(parts[2], ext) {
		return false
	}
	_, err := hex.DecodeString(parts[1])
	return err == nil
}

func cacheSlot(slot, ext string) bool {
	return ext == ".m4a" && slot == "youtube" || ext != ".m4a" && (slices.Contains(netease.Levels, slot) || slot == "unknown")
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
