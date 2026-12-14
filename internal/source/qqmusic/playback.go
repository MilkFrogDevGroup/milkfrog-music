package qqmusic

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"milkfrog-music/internal/source"
)

// Keep a numeric per-file response code and a local reason without retaining playback URLs.
type streamFailure struct {
	reason string
	result int
}

func (e streamFailure) Error() string                 { return "QQ 音乐未返回所选音质的完整音轨" }
func (e streamFailure) APIStatusCode() int            { return e.result }
func (e streamFailure) PlaybackFailureReason() string { return e.reason }

type audioFile struct {
	prefix  string
	format  source.AudioFormat
	quality source.Quality
	bitrate int
	size    int64
}

func (*Source) GetStreamURL(ctx context.Context, r source.StreamRequest) (*source.StreamInfo, error) {
	return resolveAudio(ctx, r, false)
}
func (*Source) GetDownloadURL(ctx context.Context, r source.StreamRequest) (*source.StreamInfo, error) {
	return resolveAudio(ctx, r, true)
}
func resolveAudio(ctx context.Context, r source.StreamRequest, download bool) (*source.StreamInfo, error) {
	s, err := savedSession()
	if err != nil {
		return nil, err
	}
	return s.resolveAudio(ctx, r, download)
}

func (s *session) resolveAudio(ctx context.Context, r source.StreamRequest, download bool) (*source.StreamInfo, error) {
	module, method := "vkey.GetVkeyServer", "CgiGetVkey"
	if download {
		if s == nil {
			return nil, &source.SourceError{Source: r.Track.Source, Op: "下载", Code: source.CodeUnauthorized, Err: errors.New("请登录 QQ 音乐以验证下载权限")}
		}
		module, method = "vkey.GetEDownUrlServer", "CgiGetEDownUrl"
	}
	t, err := s.detail(ctx, r.Track)
	if err != nil {
		return nil, err
	}
	media := t.File.MediaMID
	if media == "" {
		media = t.MID
	}
	var seed [4]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return nil, err
	}
	uid := "0"
	login := 0
	if s != nil {
		uid = s.ID.String()
		login = 1
	}
	quality := r.Quality
	if quality == source.QualityUnknown {
		quality = source.QualityHigh
	}
	var files []audioFile
	var names, mids []string
	candidates := []audioFile{
		{"F000", source.FormatFLAC, source.QualityLossless, 0, t.File.SizeFLAC},
		{"M800", source.FormatMP3, source.QualityHigh, 320000, t.File.Size320},
		{"M500", source.FormatMP3, source.QualityLow, 128000, t.File.Size128},
	}
	if !download {
		// Some catalogues omit AAC size even when C400 returns a playable file.
		candidates = append(candidates, audioFile{"C400", source.FormatM4A, source.QualityLow, 96000, t.File.Size96AAC})
	}
	for _, f := range candidates {
		if f.quality > quality || f.quality < quality && !r.AllowQualityFallback || f.size <= 0 && f.format != source.FormatM4A {
			continue
		}
		files = append(files, f)
		names = append(names, f.prefix+media+"."+string(f.format))
		mids = append(mids, t.MID)
	}
	failure := streamFailure{reason: "no-requestable-format"}
	if len(files) > 0 {
		var d struct {
			Sip        []string
			MidURLInfo []struct {
				Purl, Filename string
				Result         int
			}
		}
		err := s.rpc(ctx, module, method, map[string]any{"guid": strconv.FormatUint(uint64(binary.BigEndian.Uint32(seed[:])), 10), "uin": uid, "loginflag": login, "platform": "20", "songmid": mids, "songtype": make([]int, len(files)), "filename": names}, &d)
		if err != nil {
			return nil, err
		}
		failure.reason = "empty-file-response"
		for _, item := range d.MidURLInfo {
			if item.Result != 0 && failure.result == 0 {
				failure.result = item.Result
			}
			failure.reason = "no-playback-url"
			if item.Purl != "" && item.Result == 0 {
				failure.reason = "unusable-playback-url"
				break
			}
		}
		for i, f := range files {
			for _, item := range d.MidURLInfo {
				if item.Result != 0 || item.Purl == "" {
					continue
				}
				path, err := url.Parse(item.Purl)
				if err != nil || path.IsAbs() || path.Host != "" || strings.TrimPrefix(path.Path, "/") != names[i] {
					continue
				}
				for _, host := range d.Sip {
					base, err := url.Parse(host)
					if err != nil || base.Hostname() == "" || base.Scheme != "http" && base.Scheme != "https" {
						continue
					}
					base.Scheme = "https"
					return &source.StreamInfo{Track: r.Track, Source: source.SourceQQMusic, Delivery: source.DeliveryURL, URL: base.ResolveReference(path).String(), Format: f.format, Quality: f.quality, Bitrate: f.bitrate, Size: f.size, Seekable: true}, nil
				}
			}
		}
	}
	if download {
		return nil, &source.SourceError{Source: r.Track.Source, Op: "下载", Code: source.CodeForbidden, Err: errors.New("QQ 音乐未返回可保存的完整音频")}
	}
	return nil, &source.SourceError{Source: source.SourceQQMusic, Op: "GetStreamURL", Code: source.CodeUnavailable, Err: failure}
}
