package library

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"milkfrog-music/internal/netease"
)

// Locations are read-only. In particular this index has no operation that unlinks an audio file.
type musicFile struct {
	Location, Filename, Title, Artist, Album string
	// Dir is the folder the song is filed under, for a scan that does not
	// read a plain path, as a phone's document trees do. Empty means the
	// folder of Location.
	Dir                      string
	Duration, Size, Modified int64
}
type musicEntry struct {
	Hidden  bool      `json:",omitempty"`
	Checked time.Time `json:",omitzero"`
	File    musicFile
	Track   netease.Track
}
type Music struct {
	mu        sync.RWMutex
	disk      sync.Mutex
	path      string
	entries   []musicEntry
	locations map[int64]string
	byLocal   map[int64]int
	revision  uint64
}

func OpenMusic(root string) (*Music, error) {
	m := &Music{path: filepath.Join(root, "system-music.json")}
	if err := readJSON(m.path, &m.entries); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	m.index()
	return m, nil
}
func (m *Music) index() {
	m.locations = make(map[int64]string, len(m.entries))
	m.byLocal = make(map[int64]int, len(m.entries))
	for i, e := range m.entries {
		if e.Hidden {
			continue
		}
		m.byLocal[e.Track.ID] = i
		m.locations[e.Track.ID] = e.File.Location
		if id := e.Track.CatalogID(); id > 0 && m.locations[id] == "" {
			m.locations[id] = e.File.Location
		}
	}
}
func (m *Music) snapshot() []musicEntry {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return slices.Clone(m.entries)
}
func (m *Music) Tracks() []netease.Track {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]netease.Track, 0, len(m.entries))
	for _, e := range m.entries {
		if !e.Hidden {
			out = append(out, e.Track)
		}
	}
	return out
}

// TrackFile is a scanned song with the folder it sits in: the sidebar's tree
// is built from what the scan already indexed, not from a second walk.
type TrackFile struct {
	Dir   string
	Track netease.Track
}

// TrackFiles lists the visible songs with their folders, in the order the
// index keeps them, which is by name.
func (m *Music) TrackFiles() []TrackFile {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]TrackFile, 0, len(m.entries))
	for _, e := range m.entries {
		if e.Hidden {
			continue
		}
		dir := e.File.Dir
		if dir == "" {
			dir = filepath.Dir(e.File.Location)
		}
		out = append(out, TrackFile{Dir: dir, Track: e.Track})
	}
	return out
}

// Track returns the current metadata for a queued or restored file, without changing its identity.
func (m *Music) Track(id int64) (netease.Track, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	i, ok := m.byLocal[id]
	if !ok {
		return netease.Track{}, false
	}
	return m.entries[i].Track, true
}
func (m *Music) location(id int64) string { m.mu.RLock(); defer m.mu.RUnlock(); return m.locations[id] }
func (m *Music) Revision() uint64         { m.mu.RLock(); defer m.mu.RUnlock(); return m.revision }
func (m *Music) Has(id int64) bool        { return m.location(id) != "" }
func (m *Music) Open(ctx context.Context, id int64) (*os.File, int64, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	p := m.location(id)
	if p == "" {
		return nil, 0, os.ErrNotExist
	}
	f, e := (PlatformStorage{}).Open(p)
	return f, 0, e
}

// Publish the new snapshot only after the durable write succeeds. Caller holds disk.
func (m *Music) save(es []musicEntry) error {
	if err := writeJSON(m.path, es); err != nil {
		return err
	}
	m.mu.Lock()
	if !slices.EqualFunc(m.entries, es, func(a, b musicEntry) bool {
		return a.File == b.File && a.Hidden == b.Hidden && a.Track.ID == b.Track.ID && a.Track.MatchedID == b.Track.MatchedID
	}) {
		m.revision++
	}
	m.entries = es
	m.index()
	m.mu.Unlock()
	return nil
}
func (m *Music) Forget(id int64) error {
	m.disk.Lock()
	defer m.disk.Unlock()
	es := m.snapshot()
	for i := range es {
		if es[i].Track.ID == id && !es[i].Hidden {
			es[i].Hidden = true
			return m.save(es)
		}
	}
	return os.ErrNotExist
}
func supported(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp3", ".flac", ".m4a":
		return true
	}
	return false
}

// The number a track is named by, as files are written: "01 -", "01.", "01 ",
// or a disc and a track, "1-01 ". A bare number needs a leading zero, so that
// "24 Hours" keeps its name.
var (
	trackNumberDisc  = regexp.MustCompile(`^\d{1,3}\s*[-.]\s*\d{1,3}[\s._-]+`)
	trackNumberMark  = regexp.MustCompile(`^\d{1,3}\s*[-.、)]\s+`)
	trackNumberPoint = regexp.MustCompile(`^\d{1,3}[.)]\s*`)
	trackNumberPad   = regexp.MustCompile(`^0\d[\s._-]+`)
)

// fileTitle is the name a file is written under, without the number in front
// of it: the title, or "Artist - Title" for a file named that way.
func fileTitle(stem string) string {
	stem = strings.TrimSpace(stem)
	for _, re := range []*regexp.Regexp{trackNumberDisc, trackNumberMark, trackNumberPoint, trackNumberPad} {
		if loc := re.FindStringIndex(stem); loc != nil {
			if rest := strings.TrimSpace(stem[loc[1]:]); rest != "" {
				return rest
			}
		}
	}
	return stem
}

func fileTrack(f musicFile) netease.Track {
	stem := fileTitle(strings.TrimSuffix(f.Filename, filepath.Ext(f.Filename)))
	title, artist := strings.TrimSpace(f.Title), strings.TrimSpace(f.Artist)
	if left, right, ok := strings.Cut(stem, " - "); ok && (title == "" || title == stem) {
		title = strings.TrimSpace(right)
		if artist == "" {
			artist = strings.TrimSpace(left)
		}
	}
	if title == "" {
		title = stem
	}
	sum := sha256.Sum256([]byte(f.Location))
	id := -1 - int64(binary.BigEndian.Uint64(sum[:8])&math.MaxInt64)
	t := netease.Track{ID: id, Name: title, Duration: f.Duration, Album: netease.Album{Name: f.Album}}
	if artist != "" {
		t.Artists = []netease.Artist{{Name: artist}}
	}
	return t
}
func key(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFKC.String(s))
}

// A title alone is weak evidence: require an artist, album or a close duration, and reject ambiguous best matches.
func catalogMatch(t netease.Track, candidates []netease.Track) (netease.Track, bool) {
	best, ambiguous := 0, false
	var found netease.Track
	for _, c := range candidates {
		if c.ID <= 0 || key(c.Name) != key(t.Name) {
			continue
		}
		score := 0
		if a := key(t.ArtistNames()); a != "" {
			if key(c.ArtistNames()) != a && !slices.ContainsFunc(c.Artists, func(ar netease.Artist) bool { return key(ar.Name) == a }) {
				continue
			}
			score += 4
		}
		if al := key(t.Album.Name); al != "" && al == key(c.Album.Name) {
			score += 2
		}
		if t.Duration > 0 && c.Duration > 0 {
			delta := t.Duration - c.Duration
			if delta < -3500 || delta > 3500 {
				continue
			}
			score++
		}
		if key(t.Name) == "" {
			continue
		}
		if score > best {
			best, found, ambiguous = score, c, false
		} else if score == best && c.ID != found.ID {
			ambiguous = true
		}
	}
	return found, best > 0 && !ambiguous
}

// Scan commits the offline catalogue before making any network request. Unchanged matched files need no new lookup.
// roots are the folders to read, in their order; empty means the system music folder.
// force looks again at those checked in the last day: a listener who asked to match again wants the ones that failed
// retried, whoever looked recently.
func (m *Music) Scan(ctx context.Context, roots []string, owned []Entry, progress func(int), search func(context.Context, string) ([]netease.Track, error), force bool) (int, int, error) {
	files, err := listMusic(ctx, roots)
	if err != nil {
		return 0, 0, err
	}
	return m.scanFiles(ctx, files, owned, progress, search, force)
}
func (m *Music) scanFiles(ctx context.Context, files []musicFile, owned []Entry, progress func(int), search func(context.Context, string) ([]netease.Track, error), force bool) (int, int, error) {
	var err error
	skip := map[string]bool{}
	for _, e := range owned {
		skip[e.Location] = true
	}
	old := map[string]musicEntry{}
	for _, e := range m.snapshot() {
		old[e.File.Location] = e
	}
	es := make([]musicEntry, 0, len(files))
	for _, f := range files {
		if err := ctx.Err(); err != nil {
			return 0, 0, err
		}
		if skip[f.Location] || !supported(f.Filename) || f.Size <= 0 {
			continue
		}
		if e, ok := old[f.Location]; ok && e.File == f {
			es = append(es, e)
			continue
		}
		t := readMusicTrack(f)
		es = append(es, musicEntry{File: f, Track: t})
	}
	slices.SortFunc(es, func(a, b musicEntry) int {
		if d := strings.Compare(a.Track.Name, b.Track.Name); d != 0 {
			return d
		}
		return strings.Compare(a.File.Location, b.File.Location)
	})
	m.disk.Lock()
	// Keep removals made while tags were being read. A changed file is a new import.
	for _, e := range m.snapshot() {
		if e.Hidden {
			old[e.File.Location] = e
		}
	}
	visible := 0
	for i := range es {
		if e, ok := old[es[i].File.Location]; ok && e.File == es[i].File && e.Hidden {
			es[i].Hidden = true
		}
		if !es[i].Hidden {
			visible++
		}
	}
	if !slices.EqualFunc(es, m.snapshot(), func(a, b musicEntry) bool { return a.File == b.File && a.Hidden == b.Hidden }) {
		err = m.save(es)
	}
	m.disk.Unlock()
	if err != nil {
		return 0, 0, err
	}
	progress(visible)
	matched := 0
	var updates []musicEntry
	flush := func() error {
		if len(updates) == 0 {
			return nil
		}
		m.disk.Lock()
		defer m.disk.Unlock()
		current := m.snapshot()
		byID := map[int64]musicEntry{}
		for _, e := range updates {
			byID[e.Track.ID] = e
		}
		for i, e := range current {
			if u, ok := byID[e.Track.ID]; ok && !e.Hidden && u.File == e.File {
				current[i] = u
			}
		}
		updates = nil
		return m.save(current)
	}
	for _, e := range es {
		if e.Hidden {
			continue
		}
		t := e.Track
		if t.CatalogID() > 0 {
			matched++
			continue
		}
		if !force && time.Since(e.Checked) < 24*time.Hour {
			continue
		}
		if err = ctx.Err(); err != nil {
			break
		}
		q, cancel := context.WithTimeout(ctx, 6*time.Second)
		var hits []netease.Track
		hits, err = search(q, strings.TrimSpace(t.Name+" "+t.ArtistNames()))
		cancel()
		if err != nil {
			break
		}
		if c, ok := catalogMatch(t, hits); ok {
			t.MatchedID = c.ID
			t.Artists = c.Artists
			if t.Album.PicURL != "" {
				c.Album.PicURL = t.Album.PicURL
			}
			t.Album = c.Album
			if t.Duration == 0 {
				t.Duration = c.Duration
			}
			e.Track = t
			matched++
		}
		e.Checked = time.Now()
		updates = append(updates, e)
		if len(updates) >= 20 {
			if err = flush(); err != nil {
				break
			}
			progress(visible)
		}
	}
	if saveErr := flush(); saveErr != nil {
		return visible, matched, saveErr
	}
	return visible, matched, err
}
