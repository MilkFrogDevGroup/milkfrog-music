package player

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	metatag "github.com/dhowden/tag"
	"milkfrog-music/internal/audiotags"
	"milkfrog-music/internal/localart"
	"milkfrog-music/internal/netease"
)

func exportCover(ctx context.Context, url string) ([]byte, error) {
	if strings.HasPrefix(url, localart.Prefix) {
		return localart.Read(url)
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	if strings.HasSuffix(req.URL.Hostname(), ".music.126.net") {
		req.URL.Scheme = "https"
		q := req.URL.Query()
		q.Set("param", "800y800")
		req.URL.RawQuery = q.Encode()
	}
	req.Header.Set("User-Agent", netease.UserAgent)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New(res.Status)
	}
	const limit = 8 << 20
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit || !strings.HasPrefix(http.DetectContentType(b), "image/") {
		return nil, errors.New("无效或过大的封面")
	}
	return b, nil
}

func tagSize(n int) []byte {
	return []byte{byte(n>>21) & 127, byte(n>>14) & 127, byte(n>>7) & 127, byte(n) & 127}
}
func tagText(v byte, s string) []byte {
	if v == 4 {
		return append([]byte{3}, s...)
	}
	data := []byte{1, 0xff, 0xfe}
	for _, c := range utf16.Encode([]rune(s)) {
		data = binary.LittleEndian.AppendUint16(data, c)
	}
	return data
}
func numberTag(n, total int) string {
	if n <= 0 {
		return ""
	}
	s := strconv.Itoa(n)
	if total > 0 {
		s += "/" + strconv.Itoa(total)
	}
	return s
}

// Fill missing fields without rewriting MPEG frames or stripping unknown existing ID3 frames.
// Converted audio inherits the source container's tags; the catalogue only fills gaps.
func tagExport(ctx context.Context, t netease.Track, source, audio, dir string) (path string, err error) {
	// The third-party tag reader can panic on a malformed frame's value type.
	defer func() {
		if r := recover(); r != nil {
			path = ""
			err = fmt.Errorf("无效的音频标签：%v", r)
		}
	}()
	f, err := os.Open(audio)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var h [10]byte
	if _, err = io.ReadFull(f, h[:]); err != nil {
		return "", err
	}
	hasID3 := string(h[:3]) == "ID3"
	v := byte(4)
	oldSize := 0
	if hasID3 {
		v = h[3]
		for _, b := range h[6:] {
			oldSize = (oldSize << 7) + int(b&127)
		}
	} else if _, err = f.Seek(0, 0); err != nil {
		return "", err
	}
	src, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil {
		return "", err
	}
	m, err := audiotags.Read(src, st.Size())
	if err != nil && !errors.Is(err, metatag.ErrNoTagsFound) {
		return "", err
	}
	var frames bytes.Buffer
	frame := func(id string, b []byte) {
		frames.WriteString(id)
		if v == 4 {
			frames.Write(tagSize(len(b)))
		} else {
			frames.Write(binary.BigEndian.AppendUint32(nil, uint32(len(b))))
		}
		frames.Write([]byte{0, 0})
		frames.Write(b)
	}
	existing := hasID3 && source == audio
	text := func(id, original, fallback string) {
		if original != "" {
			if existing {
				return
			}
			fallback = original
		}
		if fallback != "" {
			frame(id, tagText(v, fallback))
		}
	}
	var title, artist, album string
	var pic []byte
	if m != nil {
		title, artist, album = m.Title(), m.Artist(), m.Album()
		if p := m.Picture(); p != nil {
			pic = p.Data
		}
		if !existing {
			text("TPE2", m.AlbumArtist(), "")
			text("TCOM", m.Composer(), "")
			text("TCON", m.Genre(), "")
			text("TRCK", numberTag(m.Track()), "")
			text("TPOS", numberTag(m.Disc()), "")
			if y := m.Year(); y > 0 {
				text("TDRC", strconv.Itoa(y), "")
			}
			for _, field := range []struct{ id, value string }{{"USLT", m.Lyrics()}, {"COMM", m.Comment()}} {
				if field.value != "" {
					frame(field.id, append([]byte{3, 'u', 'n', 'd', 0}, field.value...))
				}
			}
		}
	}
	text("TIT2", title, t.Name)
	text("TPE1", artist, t.ArtistNames())
	text("TALB", album, t.Album.Name)
	if len(pic) == 0 && t.Album.PicURL != "" {
		pic, err = exportCover(ctx, t.Album.PicURL)
		if err != nil {
			return "", fmt.Errorf("获取专辑封面：%w", err)
		}
	} else if existing {
		pic = nil
	}
	if len(pic) > 0 {
		b := append([]byte{0}, http.DetectContentType(pic)...)
		b = append(b, 0, 3, 0)
		frame("APIC", append(b, pic...))
	}
	if frames.Len() == 0 {
		return audio, nil
	}
	if hasID3 && (v != 3 && v != 4 || h[5] != 0) {
		return "", errors.New("不支持无损更新此 ID3 标签")
	}
	size := frames.Len() + oldSize
	if size >= 1<<28 {
		return "", errors.New("音频标签过大")
	}
	// Writes only to the task directory. Existing tag payload (including padding),
	// the Xing seek table, audio and trailing tags follow the added frames verbatim.
	out, err := os.CreateTemp(dir, "tagged-*.mp3")
	if err != nil {
		return "", err
	}
	defer out.Close()
	header := append([]byte{'I', 'D', '3', v, 0, 0}, tagSize(size)...)
	if _, err = out.Write(header); err != nil {
		return "", err
	}
	if _, err = frames.WriteTo(out); err != nil {
		return "", err
	}
	if _, err = io.Copy(out, f); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	return out.Name(), out.Close()
}
