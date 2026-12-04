package youtube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/tphakala/go-m4a/aacm4a"
)

// itag 140 is AAC-LC in an MP4 container, which the player's own decoder reads.
// 139 is the lower bitrate of the same codec, for videos that lack 140.
var audioTags = []int{140, 139}

// Track is a downloaded audio file, and what the tools that used to do this
// would have reported.
type Track struct {
	Path     string
	Title    string
	Channel  string
	Itag     int
	Bytes    int64
	Status   int
	Duration float64
}

// Fetch downloads the audio of one video to path. The player response says
// which streams there are; the transfer is ours.
func Fetch(ctx context.Context, id, path string) (*Track, error) {
	p, err := PlayerFor(ctx, id)
	if err != nil {
		return nil, err
	}
	format, ok := p.AudioFormat()
	if !ok {
		return nil, errors.New("youtube: no AAC audio format")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	status, n, err := download(ctx, format.URL, path)
	if err != nil {
		return nil, err
	}
	return &Track{
		Path: path, Title: p.Title, Channel: p.Author,
		Itag: format.Itag, Bytes: n, Status: status, Duration: p.Duration,
	}, nil
}

// download asks for the whole range, so a throttled or refused tail shows up
// here as a short file instead of a broken one later.
func download(ctx context.Context, link, path string) (int, int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Range", "bytes=0-")
	req.Header.Set("User-Agent", playerUserAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, 0, fmt.Errorf("youtube: get: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256))
		return resp.StatusCode, 0, fmt.Errorf("youtube: media answered %d: %s", resp.StatusCode, body)
	}
	f, err := os.Create(path)
	if err != nil {
		return resp.StatusCode, 0, err
	}
	n, copyErr := io.Copy(f, resp.Body)
	closeErr := f.Close()
	if copyErr != nil {
		return resp.StatusCode, n, copyErr
	}
	if closeErr != nil {
		return resp.StatusCode, n, closeErr
	}
	if n < 100<<10 {
		return resp.StatusCode, n, fmt.Errorf("youtube: short media: %d bytes", n)
	}
	return resp.StatusCode, n, nil
}

// Verify decodes the file with the app's own AAC decoder, as playback would,
// and reports what came out. A file that doesn't decode here would not play.
func Verify(path string) (*Track, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	dec, info, err := aacm4a.NewDecoder(f)
	if err != nil {
		return nil, fmt.Errorf("youtube: decode header: %w", err)
	}
	buf := make([]byte, 4096)
	var pcm int64
	var loud bool
	for pcm < 4<<20 {
		n, err := dec.Read(buf)
		if n > 0 {
			pcm += int64(n)
			if !loud {
				for _, b := range buf[:n] {
					if b != 0 {
						loud = true
						break
					}
				}
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("youtube: decode: %w", err)
		}
	}
	if !loud {
		return nil, errors.New("youtube: decoded silence")
	}
	return &Track{
		Path: path, Bytes: pcm, Duration: info.Duration.Seconds(),
	}, nil
}
