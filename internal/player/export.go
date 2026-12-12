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
	"milkfrog-music/internal/unlock"
)

// ExportOptions are captured when the user queues the song, not when it starts.
type ExportOptions struct {
	Quality, Order  string
	Unlock, YouTube bool
}

type Exported struct {
	Path   string
	Frames int64
}

// ExportMP3 never opens a playback-cache entry or updates the player's provider health.
// dir is owned by one task, including any file delivered by the YouTube resolver.
func ExportMP3(ctx context.Context, t netease.Track, opt ExportOptions, dir string, report func(string)) (Exported, error) {
	opts := unlock.Options{Dir: dir, Order: opt.Order, YouTube: opt.YouTube, YouTubeProgress: func(stage unlock.YouTubeStage) {
		if stage == unlock.YouTubeDownloading {
			report("下载 · YouTube")
		}
	}}
	names := []string{"网易云"}
	if opt.Unlock && t.ProgramID == 0 {
		names = append(names, unlock.SourceNames(opts)...)
	}
	q := unlock.Query{Name: t.Name, Duration: t.Length()}
	for _, a := range t.Artists {
		q.Artists = append(q.Artists, a.Name)
	}
	var failures []error
	for i, name := range names {
		if err := ctx.Err(); err != nil {
			return Exported{}, err
		}
		report("找源 · " + name)
		var info *netease.Stream
		var err error
		if i == 0 {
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

func exportSource(ctx context.Context, t netease.Track, info *netease.Stream, dir, name string, report func(string)) (Exported, error) {
	path := info.Path
	if path == "" {
		report("下载 · " + name)
		path = filepath.Join(dir, "source")
		if err := fetchAudio(ctx, info, path, report, name); err != nil {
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
		return Exported{}, io.ErrUnexpectedEOF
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

	report("校验 · " + name)
	frames, err := verifyExport(ctx, dl, t.Length())
	return Exported{path, frames}, err
}

func fetchAudio(ctx context.Context, info *netease.Stream, path string, report func(string), name string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, info.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", netease.UserAgent)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]byte, 64<<10)
	var total int64
	last := -1
	for {
		n, e := res.Body.Read(buf)
		if n > 0 {
			if _, err = f.Write(buf[:n]); err != nil {
				return err
			}
			total += int64(n)
			if res.ContentLength > 0 {
				pct := int(total * 100 / res.ContentLength)
				if pct/5 != last {
					last = pct / 5
					report(fmt.Sprintf("下载 · %s %d%%", name, pct))
				}
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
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
		return io.ErrUnexpectedEOF
	}
	return nil
}

func verifyExport(ctx context.Context, dl *download, want time.Duration) (int64, error) {
	encoded, err := mp3Frames(ctx, dl)
	if err != nil {
		return 0, err
	}
	start := id3Size(dl)
	x := readXing(dl, start)
	if x != nil && x.frames > 0 && encoded < int64(frameSamples(dl.peek(start, 4)))*x.frames {
		return 0, io.ErrUnexpectedEOF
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
		return 0, io.ErrUnexpectedEOF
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
