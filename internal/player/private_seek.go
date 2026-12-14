package player

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	gomp3 "github.com/hajimehoshi/go-mp3"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
)

// Seek reads are separate from the contiguous download: a partial response must never enter the cache.
type privateRead struct {
	ctx                        context.Context
	url                        string
	ranged, offset, transcoded bool
	start                      int64
	data                       []byte
}

func (d *download) availableLocked(off int64) int64 {
	if r := d.remote; r != nil && off >= r.start && off < r.start+int64(len(r.data)) {
		return max(d.n, r.start+int64(len(r.data)))
	}
	return d.n
}

// Called under d.mu. Only a reader ahead of the sequential transfer requests a sibling range.
func (d *download) rangeLocked(off int64) {
	r := d.remote
	if r == nil || !r.ranged || d.done || off <= d.n+8192 || off >= d.size || d.availableLocked(off) > off {
		return
	}
	end := min(off+(512<<10), d.size) - 1
	d.mu.Unlock()
	defer d.mu.Lock()
	ctx, cancel := context.WithTimeout(r.ctx, 8*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "GET", r.url, nil)
	if e != nil {
		return
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, end))
	res, e := subsonic.Do(req)
	if e != nil {
		return
	}
	defer res.Body.Close()
	if res.StatusCode != 206 || !strings.HasPrefix(res.Header.Get("Content-Range"), fmt.Sprintf("bytes %d-", off)) {
		return
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, end-off+1))
	if e != nil || int64(len(b)) != end-off+1 {
		return
	}
	d.mu.Lock()
	if !d.done {
		r.start = off
		r.data = b
		d.cond.Broadcast()
	}
	d.mu.Unlock()
}

func (s *mp3Stream) seekTranscoded(frame int64) (bool, error) {
	d := s.dl
	d.mu.Lock()
	r := d.remote
	done := d.done
	d.mu.Unlock()
	if r == nil || !r.transcoded || done || frame == 0 {
		return false, nil
	}
	if !r.offset {
		return true, errors.New("服务器不支持转码定位，请等待缓冲完成")
	}
	seconds := frame / int64(s.rate)
	req, e := http.NewRequestWithContext(r.ctx, "GET", r.url+"&timeOffset="+strconv.FormatInt(seconds, 10), nil)
	if e != nil {
		return true, e
	}
	res, e := subsonic.Do(req)
	if e != nil {
		return true, e
	}
	dec, e := gomp3.NewDecoder(res.Body)
	if e != nil {
		res.Body.Close()
		return true, e
	}
	if dec.SampleRate() != s.rate {
		res.Body.Close()
		return true, errors.New("转码采样率已变化")
	}
	s.closeOffset()
	s.offsetBody = res.Body
	s.dec = dec
	s.pos = frame
	s.skip = int(frame-seconds*int64(s.rate)) * 4
	return true, nil
}

func (s *mp3Stream) closeOffset() {
	if s.offsetBody != nil {
		s.offsetBody.Close()
		s.offsetBody = nil
	}
}

// The decoder, rather than a filename or requested profile, determines the displayed quality.
func privateQuality(info *netease.Stream, st stream) {
	switch s := st.(type) {
	case *flacStream:
		info.Type, info.Level = "flac", "lossless"
		if s.info.BitsPerSample > 16 || s.SampleRate() > 48000 {
			info.Level = "hires"
		}
	case *mp3Stream:
		info.Type, info.Level = "mp3", "standard"
		h := s.dl.peek(s.start, 4)
		if samples := frameSamples(h); samples > 0 {
			kbps := (frameSize(h)*8*s.rate + samples*500) / (samples * 1000)
			if kbps > 192 {
				info.Level = "exhigh"
			} else if kbps > 128 {
				info.Level = "higher"
			}
		}
	}
}

// A successful getSong does not guarantee decodable bytes. Try one server transcode
// for a raw codec failure, then exclude this instance from the rest of this attempt.
func (p *Player) privateMediaFailed(ctx context.Context, t netease.Track, level string, enabled, youtube bool, lookup sourceLookup, report func(string), info *netease.Stream, cause error) (*netease.Stream, stream, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	u, e := url.Parse(info.URL)
	var upstream *sourcepkg.SourceError
	if e == nil && u.Scheme == "milkfrog" && u.Query().Get("format") == "raw" && !errors.As(cause, &upstream) {
		q := u.Query()
		q.Set("format", "mp3")
		q.Set("maxBitRate", "320")
		u.RawQuery = q.Encode()
		if report != nil {
			report("正在请求音乐库转码…")
		}
		dl := startDownload(u.String(), 0, nil, nil)
		stop := context.AfterFunc(ctx, dl.Close)
		st, err := openStream(dl, t.Duration)
		stop()
		if err == nil && ctx.Err() == nil {
			info.URL = u.String()
			info.Size = dl.expected()
			privateQuality(info, st)
			return info, st, nil
		}
		dl.Close()
		cause = err
		if ctx.Err() != nil {
			return nil, nil, ctx.Err()
		}
	}
	if !enabled || lookup.credential == nil || !sourcepkg.Linked(t.Ref.Source) || slices.Contains(lookup.failedPrivate, info.Provider) {
		return nil, nil, &playbackStageError{"decode-open", cause}
	}
	lookup.failedPrivate = append(lookup.failedPrivate, info.Provider)
	return p.openSourceContextRetry(ctx, t, level, enabled, youtube, lookup, report, false)
}
