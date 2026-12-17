package player

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"time"

	"github.com/tphakala/go-mp3/pcm"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

const localPlaybackError = "本地音频无法打开，请检查文件或目录授权，也可跳到下一首"

// LocalFilesChanged invalidates future decoders, not the one that is playing.
func (p *Player) LocalFilesChanged(id int64) {
	next, ok := p.following()
	if id != 0 && (!ok || next.ID != id) {
		return
	}
	p.disarmMix()
	p.dropPreparation()
	p.RefreshPreparation()
	p.HearAhead()
	p.armMix()
}

// A saved file is a non-owning lease. Neither the playback cache nor a
// decoder is allowed to unlink or move its backing file.
func (p *Player) openForPlayback(ctx context.Context, t netease.Track, key preparationKey, lookup sourceLookup, report func(string)) (*netease.Stream, stream, error) {
	if p.LocalAudio != nil && t.ProgramID == 0 && (trackRef(t).Source != sourcepkg.SourceLocal || lookup.allowed(sourcepkg.SourceLocal)) {
		f, frames, err := p.LocalAudio(ctx, t.ID)
		if err == nil {
			st, err := f.Stat()
			if err == nil {
				dl := opened(f, st.Size())
				dl.savedFrames = frames
				typ := "mp3"
				if frames == 0 {
					dl.imported = true
					dl.localM4A = string(dl.peek(4, 4)) == "ftyp"
					if dl.localM4A {
						typ = "m4a"
					} else if string(dl.peek(id3Size(dl), 4)) == "fLaC" {
						typ = "flac"
					}
				}
				s, err := openStream(dl, t.Duration)
				if err == nil {
					return &netease.Stream{Size: st.Size(), Type: typ}, s, nil
				}
			}
			f.Close()
		}
	}
	if key.localOnly || (t.ID < 0 && t.CatalogID() == 0 && (!key.unlock || lookup.credential == nil)) {
		return nil, nil, errors.New(localPlaybackError)
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if trackRef(t).Source == sourcepkg.SourceLocal {
		if key.unlock && lookup.credential != nil {
			lookup.localFailed = true
		} else if t.ID < 0 {
			t.ID = t.CatalogID()
			t.Ref = sourcepkg.Ref{}
		}
	}
	return p.openSourceContext(ctx, t, key.quality, key.unlock, key.youtube, lookup, report)
}

type savedMP3 struct {
	dl          *download
	dec         *pcm.Decoder
	frames, pos int64
	buf         []byte
	spec        *spectrum
	drop        func()
}

func openSavedMP3(dl *download, shared bool) (*savedMP3, error) {
	dec, err := pcm.NewDecoder(io.NewSectionReader(dl.file, 0, dl.n), pcm.WithF32())
	if err != nil {
		return nil, err
	}
	s := &savedMP3{dl: dl, dec: dec, frames: dl.savedFrames, drop: dl.Close}
	if shared {
		s.drop = dl.release
	} else {
		s.enableSpectrum()
	}
	return s, nil
}

func (s *savedMP3) SampleRate() int                { return s.dec.Info().SampleRate }
func (s *savedMP3) Channels() int                  { return 2 }
func (s *savedMP3) Len() int64                     { return s.frames }
func (s *savedMP3) declaredFrames() int64          { return s.frames }
func (s *savedMP3) source() (*download, *spectrum) { return s.dl, s.spec }
func (s *savedMP3) enableSpectrum()                { s.spec = newSpectrum(s.SampleRate(), s.frames) }
func (s *savedMP3) Err() error                     { return s.dl.Err() }
func (s *savedMP3) Close() error {
	if s.drop != nil {
		s.drop()
		s.drop = nil
	}
	return nil
}

func (s *savedMP3) SetPosition(frame int64) error {
	pos, err := s.dec.SeekToSample(min(max(0, frame), s.frames))
	s.pos = pos
	return err
}

func (s *savedMP3) Read(dst []float32) (int, error) {
	channels := s.dec.Info().Channels
	want := min(int64(len(dst)/2), s.frames-s.pos)
	if want <= 0 {
		return 0, io.EOF
	}
	size := int(want) * channels * 4
	if cap(s.buf) < size {
		s.buf = make([]byte, size)
	}
	n, err := io.ReadFull(s.dec, s.buf[:size])
	frames := n / (4 * channels)
	for i := 0; i < frames; i++ {
		at := i * 4 * channels
		dst[i*2] = math.Float32frombits(binary.LittleEndian.Uint32(s.buf[at:]))
		dst[i*2+1] = math.Float32frombits(binary.LittleEndian.Uint32(s.buf[at+(channels-1)*4:]))
	}
	if err != nil && s.pos+int64(frames) < s.frames {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		s.dl.mu.Lock()
		s.dl.err = err
		s.dl.mu.Unlock()
	}
	s.spec.feed(s.pos, dst[:frames*2], 2)
	s.pos += int64(frames)
	return frames * 2, err
}

func (p *Player) localDuration() time.Duration {
	if p.stream != nil {
		if dl, _ := p.stream.source(); dl != nil && (dl.savedFrames > 0 || dl.imported) && p.stream.Len() > 0 {
			return time.Duration(p.stream.Len()) * time.Second / time.Duration(p.stream.SampleRate())
		}
	}
	return 0
}

// Enrichment can finish while a file already plays. Replace only display data;
// audio, queue entry IDs, first-mix bookkeeping and the playhead stay untouched.
func (p *Player) RefreshLocalMetadata() {
	if p.track == nil || p.track.ID >= 0 || p.LocalTrack == nil {
		return
	}
	t, ok := p.LocalTrack(p.track.ID)
	if !ok || t.MatchedID == p.track.MatchedID && t.Album.PicURL == p.track.Album.PicURL {
		return
	}
	p.track = &t
	if p.at >= 0 && p.at < len(p.order) {
		p.queue[p.order[p.at]] = t
	}
	p.startLyrics(t, p.gen)
	p.announce(&t, nil)
	if t.Album.PicURL != "" {
		go func() {
			b, e := fetchCover(netease.Sized(t.Album.PicURL, 600))
			if e == nil {
				p.post(func() {
					if p.track == &t {
						p.announce(&t, b)
					}
				})
			}
		}()
	}
}
