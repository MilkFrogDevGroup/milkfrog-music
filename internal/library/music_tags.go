package library

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mewkiz/flac"
	m4a "github.com/tphakala/go-m4a"
	"github.com/tphakala/go-mp3/pcm"
	"milkfrog-music/internal/audiotags"
	"milkfrog-music/internal/localart"
	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/netease"
)

func readMusicTrack(f musicFile) netease.Track {
	h, err := (PlatformStorage{}).Open(f.Location)
	if err != nil {
		return fileTrack(f)
	}
	defer h.Close()
	tags := readTags(h, f.Size, false)
	if tags.title != "" {
		f.Title = tags.title
	}
	if tags.artist != "" {
		f.Artist = tags.artist
	}
	if tags.album != "" {
		f.Album = tags.album
	}
	pic := localart.Store(tags.cover)
	if f.Duration <= 0 {
		f.Duration = musicDuration(h, f)
	}
	t := fileTrack(f)
	t.Album.PicURL = pic
	return t
}
func musicDuration(h *os.File, f musicFile) int64 {
	r := io.NewSectionReader(h, 0, f.Size)
	switch strings.ToLower(filepath.Ext(f.Filename)) {
	case ".flac":
		if d, e := flac.New(r); e == nil && d.Info.SampleRate > 0 {
			return int64(d.Info.NSamples) * 1000 / int64(d.Info.SampleRate)
		}
	case ".m4a":
		if d, e := m4a.NewReader(r); e == nil {
			return d.Info().Duration.Milliseconds()
		}
	case ".mp3":
		if d, e := pcm.NewDecoder(r); e == nil {
			info := d.Info()
			if info.SampleRate > 0 {
				return int64(info.TotalSamples) * 1000 / int64(info.SampleRate)
			}
		}
	}
	return 0
}

type fileTags struct {
	title, artist, album, lrc string
	cover                     []byte
}

// Some malformed ID3 frames have the wrong value type for a tag accessor. Isolate
// that third-party parser: one corrupt tag must not terminate the entire scan.
func readTags(f *os.File, size int64, wantLyrics bool) (out fileTags) {
	defer func() {
		if recover() != nil {
			out = fileTags{}
		}
	}()
	m, e := audiotags.Read(f, size)
	if e != nil {
		return
	}
	if wantLyrics {
		out.lrc = m.Lyrics()
		return
	}
	out.title = strings.TrimSpace(m.Title())
	out.artist = strings.TrimSpace(m.Artist())
	out.album = strings.TrimSpace(m.Album())
	if p := m.Picture(); p != nil {
		out.cover = p.Data
	}
	return
}

// Read lyrics on demand, not into every history/queue entry. Never open paths supplied by catalogue metadata.
func (m *Music) Lyrics(ctx context.Context, id int64) []lyrics.Line {
	f, _, e := m.Open(ctx, id)
	if e != nil {
		return nil
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return nil
	}
	raw := readTags(f, st.Size(), true).lrc
	if len(raw) > 0 && len(raw) <= 256<<10 {
		return lyrics.Build(raw, "", "")
	}
	return nil
}
