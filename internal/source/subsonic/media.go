package subsonic

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"milkfrog-music/internal/lyrics"
	s "milkfrog-music/internal/source"
)

// Only logical resource names escape the adapter. Authentication happens on each read.
func (c *Client) resource(op, id string) string {
	return "milkfrog://" + strings.TrimPrefix(string(c.ID()), "subsonic:") + "/" + op + "?id=" + url.QueryEscape(id)
}

func (c *Client) cover(id string) string {
	if id == "" {
		return ""
	}
	return c.resource("getCoverArt", id)
}

func (c *Client) GetStreamURL(ctx context.Context, r s.StreamRequest) (*s.StreamInfo, error) {
	d, e := c.byID(ctx, "getSong", r.Track)
	if e != nil {
		return nil, e
	}
	x := d.Song
	if x.ID != r.Track.ID {
		return nil, c.invalid()
	}
	format := strings.ToLower(x.Suffix)
	rate := x.BitRate
	size := x.Size
	trans := c.cfg.Rate != 0 || format != "mp3" && format != "flac" && format != "m4a"
	u := c.resource("stream", x.ID)
	if trans {
		format = "mp3"
		rate = c.cfg.Rate
		if rate == 0 {
			rate = 320
		}
		size = 0
		u += "&format=mp3&maxBitRate=" + strconv.Itoa(rate)
	} else {
		u += "&format=raw"
	}
	q := s.QualityLow
	switch {
	case format == "flac":
		q = s.QualityLossless
	case rate > 192:
		q = s.QualityHigh
	case rate > 128:
		q = s.QualityMedium
	}
	return &s.StreamInfo{Source: c.ID(), Track: r.Track, URL: u, Format: s.AudioFormat(format), Delivery: s.DeliveryProxy, Transcoded: trans, Quality: q, Bitrate: rate * 1000, Size: size, Seekable: !trans || c.cfg.Extensions["transcodeOffset"] != 0}, nil
}

func (c *Client) GetDownloadURL(ctx context.Context, r s.StreamRequest) (*s.StreamInfo, error) {
	if !c.valid(r.Track) {
		return nil, c.invalid()
	}
	return &s.StreamInfo{Source: c.ID(), Track: r.Track, URL: c.resource("download", r.Track.ID), Delivery: s.DeliveryProxy}, ctx.Err()
}

func Do(req *http.Request) (*http.Response, error) {
	if req.URL.Scheme != "milkfrog" {
		return http.DefaultClient.Do(req)
	}
	id := s.SourceID("subsonic:" + req.URL.Host)
	ctx := req.Context()
	src, e := s.DefaultRegistry().Lookup(ctx, id)
	if e != nil {
		return nil, e
	}
	c, ok := src.(*Client)
	if !ok {
		return nil, errors.New("私人音乐库不可用")
	}
	return c.media(req)
}

// Keep the authenticated transport alive only for the lifetime of this instance and read.
type mediaBody struct {
	io.ReadCloser
	once    sync.Once
	release func()
}

func (b *mediaBody) Close() error { b.once.Do(b.release); return b.ReadCloser.Close() }
func (c *Client) media(req *http.Request) (*http.Response, error) {
	op := strings.TrimPrefix(req.URL.Path, "/")
	ctx, cancel := context.WithCancel(req.Context())
	stop := context.AfterFunc(c.lifetime, cancel)
	acquired, handedOff := false, false
	release := func() {
		stop()
		cancel()
		if acquired {
			<-c.covers
		}
	}
	defer func() {
		if !handedOff {
			release()
		}
	}()
	q := req.URL.Query()
	for k := range q {
		switch k {
		case "id", "size", "maxBitRate", "format", "timeOffset":
		default:
			return nil, c.invalid()
		}
	}
	switch op {
	case "getCoverArt":
		select {
		case c.covers <- struct{}{}:
			acquired = true
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	case "stream", "download":
	default:
		return nil, c.invalid()
	}
	if q.Get("id") == "" {
		return nil, c.invalid()
	}
	res, e := c.request(ctx, op, q, req.Header)
	if e != nil {
		return nil, e
	}
	res.Request = req
	res.Header.Del("X-MilkFrog-Offset")
	if op == "stream" && c.cfg.Extensions["transcodeOffset"] > 0 {
		res.Header.Set("X-MilkFrog-Offset", "1")
	}
	ct := res.Header.Get("Content-Type")
	if strings.Contains(ct, "json") {
		defer res.Body.Close()
		_, e = c.decode(op, res.Body)
		if e == nil {
			e = c.invalid()
		}
		return nil, e
	}
	if strings.HasPrefix(ct, "text/") || strings.Contains(ct, "xml") {
		res.Body.Close()
		return nil, c.fail(op, s.CodeUnavailable, "未取得媒体文件")
	}
	res.Body = &mediaBody{ReadCloser: res.Body, release: release}
	handedOff = true
	return res, nil
}

type lyricSet struct {
	Kind, Lang string
	Synced     bool
	Offset     int64
	Line       []struct {
		Start, End int64
		Value      string
	}
	CueLine []struct {
		Index int
		Value string
		End   int64
		Cue   []struct {
			Start, End int64
			Value      string
		}
	}
}

func (c *Client) GetLyric(ctx context.Context, r s.Ref) (*s.Lyric, error) {
	if !c.valid(r) {
		return nil, c.invalid()
	}
	out := &s.Lyric{Source: c.ID(), Track: r}
	if v := c.cfg.Extensions["songLyrics"]; v > 0 {
		q := params{"id": {r.ID}}
		if v >= 2 {
			q.Set("enhanced", "true")
		}
		d, e := c.call(ctx, "getLyricsBySongId", q)
		if e == nil {
			structured(out, d.LyricsList.StructuredLyrics)
			if len(out.Lines) > 0 {
				return out, nil
			}
		}
	}
	t, e := c.GetTrack(ctx, r)
	if e != nil {
		return nil, e
	}
	q := params{"title": {t.Title}}
	if len(t.Artists) > 0 {
		q.Set("artist", t.Artists[0].Name)
	}
	d, e := c.call(ctx, "getLyrics", q)
	if e != nil {
		return nil, e
	}
	for _, l := range lyrics.Build(d.Lyrics.Value, "", "") {
		out.Lines = append(out.Lines, s.LyricLine{Start: l.At, End: l.End, Text: l.Text})
	}
	if len(out.Lines) == 0 && d.Lyrics.Value != "" {
		out.Lines = []s.LyricLine{{Text: d.Lyrics.Value}}
	}
	return out, nil
}

func ms(n int64) time.Duration { return time.Duration(max(0, n)) * time.Millisecond }
func structured(out *s.Lyric, sets []lyricSet) {
	var main *lyricSet
	trans := map[time.Duration]string{}
	for i := range sets {
		x := &sets[i]
		switch x.Kind {
		case "main", "":
			if len(x.Line) > 0 && (main == nil || !main.Synced && x.Synced) {
				main = x
			}
		case "translation":
			if x.Synced {
				for _, l := range x.Line {
					at := ms(l.Start - x.Offset)
					if trans[at] == "" || strings.HasPrefix(x.Lang, "zh") {
						trans[at] = l.Value
					}
				}
			}
		}
	}
	if main == nil {
		return
	}
	for i, l := range main.Line {
		at := ms(l.Start - main.Offset)
		end := ms(l.End - main.Offset)
		if end <= at {
			end = at + 5*time.Second
			if i+1 < len(main.Line) {
				end = ms(main.Line[i+1].Start - main.Offset)
			}
		}
		line := s.LyricLine{Start: at, End: end, Text: l.Value}
		if main.Synced {
			line.Translation = trans[at]
		}
		out.HasTranslation = out.HasTranslation || line.Translation != ""
		out.Lines = append(out.Lines, line)
	}
	for _, row := range main.CueLine {
		if row.Index < 0 || row.Index >= len(out.Lines) {
			continue
		}
		l := &out.Lines[row.Index]
		if len(l.Words) > 0 || row.Value != l.Text {
			continue
		}
		for i, w := range row.Cue {
			end := ms(w.End - main.Offset)
			if w.End == 0 {
				end = l.End
				if i+1 < len(row.Cue) {
					end = ms(row.Cue[i+1].Start - main.Offset)
				}
			}
			l.Words = append(l.Words, s.LyricWord{Text: w.Value, Start: ms(w.Start - main.Offset), End: end})
			out.HasWordTiming = true
		}
	}
}
