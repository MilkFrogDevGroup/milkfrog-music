package player

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/tphakala/go-mp3/pcm"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	"milkfrog-music/internal/source/subsonic"
	"milkfrog-music/internal/transfer"
	"milkfrog-music/internal/unlock"
)

// ExportOptions are captured when the user queues the song, not when it starts.
type ExportOptions struct {
	Quality, Order  string
	Unlock, YouTube bool
	Enabled         func(sourcepkg.SourceID) bool
}

type Exported struct {
	Path   string
	Frames int64
}

// ExportMP3 never opens a playback-cache entry or updates the player's provider health.
// dir is owned by one task, including any file delivered by the YouTube resolver.
func ExportMP3(ctx context.Context, t netease.Track, opt ExportOptions, dir string, report func(string)) (Exported, error) {
	if (t.Ref.Source.Private() || t.Ref.Source == sourcepkg.SourceQQMusic) && opt.Enabled != nil && !opt.Enabled(t.Ref.Source) {
		return Exported{}, errors.New("音源未启用")
	}
	if t.Ref.Source.Private() {
		return exportPrivate(ctx, t, dir, report)
	}
	if t.Ref.Source == sourcepkg.SourceQQMusic {
		report("验证下载权限 · QQ 音乐")
		src, err := sourcepkg.DefaultRegistry().Lookup(ctx, t.Ref.Source)
		if err != nil {
			return Exported{}, err
		}
		provider, ok := src.(sourcepkg.DownloadResolver)
		if !ok {
			return Exported{}, errors.New("音源不支持下载")
		}
		return exportQQ(ctx, t, streamRequest(t, opt.Quality), provider, dir, report)
	}
	opts := unlock.Options{Dir: dir, Order: opt.Order, YouTube: opt.YouTube, YouTubeProgress: func(stage unlock.YouTubeStage) {
		if stage == unlock.YouTubeDownloading {
			report("下载 · YouTube")
		}
	}}
	var names []string
	if opt.Enabled == nil || opt.Enabled(sourcepkg.SourceNetEase) {
		names = append(names, "网易云")
	}
	if opt.Unlock && t.ProgramID == 0 {
		for _, name := range unlock.SourceNames(opts) {
			if opt.Enabled == nil || opt.Enabled(sourcepkg.SourceID(name)) {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return Exported{}, errors.New("没有可用的下载音源")
	}
	q := unlock.Query{Name: t.Name, Duration: t.Length()}
	for _, a := range t.Artists {
		q.Artists = append(q.Artists, a.Name)
	}
	var failures []error
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return Exported{}, err
		}
		report("找源 · " + name)
		var info *netease.Stream
		var err error
		if name == "网易云" {
			var resolved *sourcepkg.StreamInfo
			resolved, err = songURL(ctx, t.ID, opt.Quality)
			if resolved != nil {
				info = legacyStream(resolvedStream{Info: *resolved})
			}
		} else {
			opts.Source = name
			var st *unlock.Stream
			st, err = findStream(ctx, q, opt.Quality, opts)
			if st != nil {
				info = &netease.Stream{URL: st.URL, Path: st.Path, Size: st.Size, Type: st.Type}
			}
		}
		if err == nil && info != nil {
			var result Exported
			result, err = exportSource(ctx, t, info, dir, name, report)
			if err == nil {
				return result, nil
			}
			failures = append(failures, fmt.Errorf("%s：%w", name, err))
		} else {
			failures = append(failures, fmt.Errorf("%s：未取得完整音源", name))
		}
	}
	if ctx.Err() != nil {
		return Exported{}, ctx.Err()
	}
	return Exported{}, errors.Join(failures...)
}

// A QQ grant may point at a truncated recording even when Content-Length
// matches the catalogue. Ask for a strictly lower grant on the same MID.
func exportQQ(ctx context.Context, t netease.Track, req sourcepkg.StreamRequest, provider sourcepkg.DownloadResolver, dir string, report func(string)) (Exported, error) {
	var previous error
	for {
		if err := ctx.Err(); err != nil {
			return Exported{}, err
		}
		info, err := provider.GetDownloadURL(ctx, req)
		if err != nil {
			if previous != nil {
				return Exported{}, fmt.Errorf("%w，降级失败：%w", previous, err)
			}
			return Exported{}, err
		}
		if info == nil || info.URL == "" || info.Track != req.Track || (req.Quality != sourcepkg.QualityUnknown && info.Quality > req.Quality) {
			return Exported{}, errors.New("QQ 音乐未返回匹配的下载文件")
		}
		name := "QQ 音乐"
		if info.Bitrate > 0 {
			name += fmt.Sprintf(" · %d kbps", info.Bitrate/1000)
		} else if info.Format == sourcepkg.FormatFLAC {
			name += " · FLAC"
		}
		attempt, err := os.MkdirTemp(dir, "qq-")
		if err != nil {
			return Exported{}, err
		}
		result, err := exportSource(ctx, t, legacyStream(resolvedStream{Info: *info}), attempt, name, report)
		if err == nil {
			return result, nil
		}
		os.RemoveAll(attempt)
		if ctx.Err() != nil {
			return Exported{}, ctx.Err()
		}
		var invalid *invalidAudioError
		if !req.AllowQualityFallback || !errors.As(err, &invalid) {
			return Exported{}, err
		}
		switch info.Quality {
		case sourcepkg.QualityLossless:
			req.Quality = sourcepkg.QualityHigh
		case sourcepkg.QualityHigh:
			req.Quality = sourcepkg.QualityLow
		default:
			return Exported{}, err
		}
		previous = err
		report("音频不完整，正在降低音质重试 · QQ 音乐")
	}
}

type invalidAudioError struct {
	reason string
	err    error
}

func (e *invalidAudioError) Error() string { return e.reason }
func (e *invalidAudioError) Unwrap() error { return e.err }

func audioCheckError(err error, reason string) error {
	var fileErr *os.PathError
	var invalid *invalidAudioError
	if err == nil || errors.As(err, &invalid) || errors.As(err, &fileErr) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &invalidAudioError{reason, err}
}

func exportSource(ctx context.Context, t netease.Track, info *netease.Stream, dir, name string, report func(string)) (Exported, error) {
	path := info.Path
	if path == "" {
		report("下载 · " + name)
		path = filepath.Join(dir, "source")
		if err := fetchAudio(ctx, info, path, nil, name); err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return Exported{}, audioCheckError(err, "下载数据不完整")
			}
			return Exported{}, err
		}
	}
	f, err := os.Open(path)
	if err != nil {
		return Exported{}, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return Exported{}, err
	}
	if st.Size() == 0 || info.Size > 0 && st.Size() != info.Size {
		return Exported{}, audioCheckError(io.ErrUnexpectedEOF, "下载文件大小与音源不符")
	}
	source := path
	dl := opened(f, st.Size())
	head := dl.peek(0, 12)
	off := id3Size(dl)
	flac := string(dl.peek(off, 4)) == "fLaC"
	dl.localM4A = len(head) >= 8 && string(head[4:8]) == "ftyp"
	if flac || dl.localM4A {
		report("转码 · " + name)
		path = filepath.Join(dir, "converted.mp3")
		if err = transcode(ctx, dl, path, t.Length()); err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return Exported{}, audioCheckError(err, "原始音频不完整")
			}
			return Exported{}, err
		}
	}
	report("保存歌曲信息 · " + name)
	path, err = tagExport(ctx, t, source, path, dir)
	if err != nil {
		return Exported{}, fmt.Errorf("保存歌曲信息：%w", err)
	}
	if path != source {
		tagged, e := os.Open(path)
		if e != nil {
			return Exported{}, e
		}
		defer tagged.Close()
		st, e := tagged.Stat()
		if e != nil {
			return Exported{}, e
		}
		dl = opened(tagged, st.Size())
	}

	report("完整性校验 · " + name)
	frames, err := verifyExport(ctx, dl, t.Length())
	return Exported{path, frames}, audioCheckError(err, "音频解码失败")
}

func fetchAudio(ctx context.Context, info *netease.Stream, path string, report func(string), name string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	ctx, touch, done := transfer.Watch(ctx, "下载超过 45 秒无进展，请重试")
	defer done()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", netease.UserAgent)
	res, err := subsonic.Do(req)
	if err != nil {
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return &playbackHTTPError{res.StatusCode}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, 64<<10)
	var total int64
	size := res.ContentLength
	if size <= 0 {
		size = info.Size
	}
	transfer.Report(ctx, transfer.Progress{Total: size})
	last := -1
	for {
		n, e := res.Body.Read(buf)
		if n > 0 {
			touch()
			if _, err = f.Write(buf[:n]); err != nil {
				return err
			}
			total += int64(n)
			transfer.Report(ctx, transfer.Progress{Done: total, Total: size})
			if report != nil && size > 0 {
				if pct := int(total * 100 / size); pct/5 != last {
					last = pct / 5
					report(fmt.Sprintf("下载 · %s %d%%", name, pct))
				}
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			if cause := context.Cause(ctx); cause != nil {
				return cause
			}
			return e
		}
	}
	if res.ContentLength >= 0 && total != res.ContentLength || info.Size > 0 && total != info.Size {
		return io.ErrUnexpectedEOF
	}
	return f.Close()
}

func checkLength(frames int64, rate int, want time.Duration) error {
	if frames <= 0 || rate <= 0 {
		return io.ErrUnexpectedEOF
	}
	actual := time.Duration(frames) * time.Second / time.Duration(rate)
	if want > 0 && actual+min(2*time.Second, want/50) < want {
		return audioCheckError(io.ErrUnexpectedEOF, fmt.Sprintf("音频时长不足（%.1f 秒，应为 %.1f 秒）", actual.Seconds(), want.Seconds()))
	}
	return nil
}

func verifyExport(ctx context.Context, dl *download, want time.Duration) (int64, error) {
	encoded, err := mp3Frames(ctx, dl)
	if err != nil {
		return 0, audioCheckError(err, "MP3 音频帧缺失或不完整")
	}
	start := id3Size(dl)
	x := readXing(dl, start)
	if x != nil && x.frames > 0 && encoded < int64(frameSamples(dl.peek(start, 4)))*x.frames {
		return 0, audioCheckError(io.ErrUnexpectedEOF, "MP3 帧数少于文件索引记录")
	}
	dec, err := pcm.NewDecoder(io.NewSectionReader(dl.file, 0, dl.n))
	if err != nil {
		return 0, err
	}
	b := make([]byte, 32768)
	var total int64
	for {
		if err = ctx.Err(); err != nil {
			return 0, err
		}
		n, e := dec.Read(b)
		total += int64(n)
		transfer.Report(ctx, transfer.Progress{Done: total, Total: encoded * 2 * int64(dec.Info().Channels), Frames: true})
		if e == io.EOF {
			break
		}
		if e != nil {
			return 0, e
		}
		if n == 0 {
			return 0, io.ErrNoProgress
		}
	}
	info := dec.Info()
	frames := total / int64(2*info.Channels)
	if x != nil && x.frames > 0 && uint64(frames) != info.TotalSamples {
		return 0, audioCheckError(io.ErrUnexpectedEOF, "解码长度与音频索引不符")
	}
	return frames, checkLength(frames, info.SampleRate, want)
}

func transcode(ctx context.Context, dl *download, path string, want time.Duration) error {
	s, err := openShared(dl, 0)
	if err != nil {
		return err
	}
	defer s.Close()
	rate := s.SampleRate()
	target := rate
	if rate != 32000 && rate != 44100 && rate != 48000 {
		target = 48000
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc, err := pcm.NewEncoder(f, pcm.Config{SampleRate: target, Channels: 2, Bitrate: 320000})
	if err != nil {
		return err
	}
	var count int64
	var phase int
	var sum [2]float64
	ch := s.Channels()
	if ch < 1 {
		return errors.New("player: decoded stream has no channels")
	}
	samples := make([]float32, 8192/ch*ch)
	out := make([]byte, 0, 32768)
	// Area-average each output frame across the input interval (also handles
	// hires FLAC). Wide sources are folded to stereo with the playback table;
	// mono is duplicated, as the stereo encoder expects.
	for {
		if err = ctx.Err(); err != nil {
			return err
		}
		n, e := s.Read(samples)
		out = out[:0]
		for j := 0; j+ch <= n; j += ch {
			leftIn, rightIn := stereoFromFrame(ch, samples[j:j+ch])
			left := target
			for left > 0 {
				w := min(left, rate-phase)
				sum[0] += leftIn * float64(w)
				sum[1] += rightIn * float64(w)
				phase += w
				left -= w
				if phase == rate {
					for ch := range 2 {
						v := int16(min(32767, max(-32768, math.Round(sum[ch]*32768/float64(rate)))))
						out = binary.LittleEndian.AppendUint16(out, uint16(v))
						sum[ch] = 0
					}
					phase = 0
				}
			}
		}
		count += int64(n / ch)
		transfer.Report(ctx, transfer.Progress{Done: count, Total: s.Len(), Frames: true})
		if len(out) > 0 {
			if _, err = enc.Write(out); err != nil {
				return err
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if n == 0 {
			return io.ErrNoProgress
		}
	}
	if err = s.Err(); err != nil {
		return err
	}
	if s.Len() <= 0 || s.Len() != count {
		return io.ErrUnexpectedEOF
	}
	if err = checkLength(count, rate, want); err != nil {
		return err
	}
	if err = enc.Close(); err != nil {
		return err
	}
	return f.Close()
}

// Private libraries grant download separately from streaming. Never rewrite the original tags.
func exportPrivate(ctx context.Context, t netease.Track, dir string, report func(string)) (Exported, error) {
	src, e := sourcepkg.DefaultRegistry().Lookup(ctx, t.Ref.Source)
	if e != nil {
		return Exported{}, e
	}
	p, ok := src.(sourcepkg.DownloadResolver)
	if !ok {
		return Exported{}, errors.New("音源不支持下载")
	}
	info, e := p.GetDownloadURL(ctx, streamRequest(t, ""))
	if e != nil {
		return Exported{}, e
	}
	path := filepath.Join(dir, "original")
	if report != nil {
		report("下载 · 私人音乐库")
	}
	if e = fetchAudio(ctx, legacyStream(resolvedStream{Info: *info}), path, nil, "私人音乐库"); e != nil {
		return Exported{}, e
	}
	f, e := os.Open(path)
	if e != nil {
		return Exported{}, e
	}
	defer f.Close()
	st, e := f.Stat()
	if e != nil {
		return Exported{}, e
	}
	d := opened(f, st.Size())
	d.imported = true
	if report != nil {
		report("校验 · 私人音乐库")
	}
	d.localM4A = string(d.peek(4, 4)) == "ftyp"
	ext := ".mp3"
	var frames int64
	if d.localM4A || string(d.peek(id3Size(d), 4)) == "fLaC" {
		ext = ".flac"
		if d.localM4A {
			ext = ".m4a"
		}
		decoder, err := openShared(d, t.Duration)
		if err != nil {
			return Exported{}, err
		}
		defer decoder.Close()
		buf := make([]float32, 8192)
		var n int64
		for {
			if err = ctx.Err(); err != nil {
				return Exported{}, err
			}
			got, err := decoder.Read(buf)
			n += int64(got)
			transfer.Report(ctx, transfer.Progress{Done: n, Total: decoder.Len() * int64(decoder.Channels()), Frames: true})
			if err == io.EOF {
				break
			}
			if err != nil {
				return Exported{}, err
			}
			if got == 0 {
				return Exported{}, io.ErrNoProgress
			}
		}
		e = checkLength(n/int64(decoder.Channels()), decoder.SampleRate(), t.Length())
	} else {
		frames, e = verifyExport(ctx, d, t.Length())
	}
	if e != nil {
		return Exported{}, fmt.Errorf("文件不完整或格式不受支持：%w", e)
	}
	f.Close()
	if e = os.Rename(path, path+ext); e != nil {
		return Exported{}, e
	}
	return Exported{path + ext, frames}, nil
}
