package lyricsource

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"milkfrog-music/internal/lyrics"
)

const qqKey = "!@#)(*$%123ZXC!@!@#)(NHL"
const maxLyricBytes = 2 << 20
const maxLyricTime = 24 * time.Hour

func decryptQRC(s string) (string, error) { return decryptQRCContext(context.Background(), s) }
func decryptQRCContext(ctx context.Context, s string) (string, error) {
	s = strings.TrimSpace(s)
	if len(s) == 0 || len(s) > 4<<20 {
		return "", errors.New("invalid qrc size")
	}
	b, err := hex.DecodeString(s)
	if err != nil || len(b)%8 != 0 {
		return "", errors.New("invalid qrc hex")
	}
	out := make([]byte, len(b))
	// Bounded chunks keep cancellation responsive even for a maximal payload.
	for i := 0; i < len(b); i += 4096 {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		end := min(i+4096, len(b))
		qrcDecryptBlocks(out[i:end], b[i:end])
	}
	z, err := zlib.NewReader(bytes.NewReader(out))
	if err != nil {
		return "", err
	}
	defer z.Close()
	plain, err := readBounded(z, maxLyricBytes)
	if err != nil {
		return "", err
	}
	plain = bytes.TrimPrefix(plain, []byte{0xef, 0xbb, 0xbf})
	if !utf8.Valid(plain) {
		return "", errors.New("invalid qrc utf8")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return string(plain), nil
}

// The public endpoint emits this malformed metadata element (an attribute
// without a tag name). Remove only this known shape, keeping lyric XML strict.
var qqMiniVersion = regexp.MustCompile(`<miniversion="[0-9]+"\s*/>`)

func decodeQQXML(ctx context.Context, b []byte) (string, string, error) {
	t, err := decodeQQTracks(ctx, b)
	return t.original, t.translation, err
}

type qqTracks struct{ original, translation, romanization string }

func decodeQQTracks(ctx context.Context, b []byte) (qqTracks, error) {
	if len(b) > 4<<20 {
		return qqTracks{}, errors.New("qq lyric response too large")
	}
	// QQ wraps its payload in XML comments; the public helper removes these.
	b = bytes.ReplaceAll(bytes.ReplaceAll(b, []byte("<!--"), nil), []byte("-->"), nil)
	b = qqMiniVersion.ReplaceAll(b, nil)
	dec := xml.NewDecoder(bytes.NewReader(b))
	var tracks qqTracks
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return qqTracks{}, errors.New("invalid qq lyric xml")
		}
		if err := ctx.Err(); err != nil {
			return qqTracks{}, err
		}
		st, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		name := strings.ToLower(st.Name.Local)
		if name != "content" && name != "contentts" && name != "contentroma" {
			continue
		}
		var text string
		if err := dec.DecodeElement(&text, &st); err != nil {
			return qqTracks{}, errors.New("invalid qq lyric element")
		}
		plain, err := decryptQRCContext(ctx, text)
		if err != nil {
			if ctx.Err() != nil {
				return qqTracks{}, ctx.Err()
			}
			if !strings.HasPrefix(strings.TrimSpace(text), "[") {
				continue
			}
			plain = text
		}
		plain, err = extractQRCText(plain)
		if err != nil {
			continue
		}
		switch name {
		case "content":
			tracks.original = plain
		case "contentts":
			tracks.translation = plain
		case "contentroma":
			tracks.romanization = plain
		}
	}
	if tracks.original == "" {
		return qqTracks{}, errors.New("qq lyric unavailable")
	}
	return tracks, nil
}

func extractQRCText(s string) (string, error) {
	if len(s) > maxLyricBytes {
		return "", errors.New("qrc plaintext too large")
	}
	if !strings.HasPrefix(strings.TrimSpace(s), "<") {
		return s, nil
	}
	// QQ sometimes writes literal double quotes inside the LyricContent
	// attribute. Repair only the known self-closing lyric element; the rest
	// of the document still has to pass strict XML parsing.
	const attr = `<Lyric_1 LyricType="1" LyricContent="`
	if opening := strings.Index(s, attr); opening >= 0 {
		start := opening + len(attr)
		const close = `"/>`
		if end := strings.Index(s[start:], close); end >= 0 {
			end += start
			if strings.HasPrefix(strings.TrimSpace(s[end+len(close):]), "</LyricInfo>") {
				// A literal ampersand before a space cannot start an XML entity.
				// Keep valid escapes and reject malformed entities everywhere else.
				content := strings.NewReplacer(`"`, "&quot;", "& ", "&amp; ").Replace(s[start:end])
				s = s[:start] + content + s[end:]
			}
		}
	}
	dec := xml.NewDecoder(strings.NewReader(s))
	var text string
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errors.New("invalid qrc xml")
		}
		if st, ok := tok.(xml.StartElement); ok && strings.EqualFold(st.Name.Local, "Lyric_1") {
			for _, a := range st.Attr {
				if strings.EqualFold(a.Name.Local, "LyricContent") {
					text = a.Value
				}
			}
		}
	}
	if text == "" {
		return "", errors.New("qrc lyric attribute missing")
	}
	return text, nil
}

var qrcHeader = regexp.MustCompile(`^\[(\d+),(\d+)\]`)
var qrcWord = regexp.MustCompile(`(.*?)\((\d+),(\d+)\)`)

func qrcTime(s string) (time.Duration, bool) {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 || v > int64(maxLyricTime/time.Millisecond) {
		return 0, false
	}
	return time.Duration(v) * time.Millisecond, true
}

func parseQRC(s string) []lyrics.Line {
	if len(s) > maxLyricBytes {
		return nil
	}
	var out []lyrics.Line
	for _, raw := range strings.Split(s, "\n") {
		raw = strings.TrimSuffix(raw, "\r") // Never trim lyric spaces.
		header := qrcHeader.FindStringSubmatch(raw)
		if header == nil {
			continue
		}
		at, ok := qrcTime(header[1])
		if !ok {
			return nil
		}
		dur, ok := qrcTime(header[2])
		if !ok || at+dur > maxLyricTime {
			return nil
		}
		raw = raw[len(header[0]):]
		matches := qrcWord.FindAllStringSubmatchIndex(raw, -1)
		if len(matches) == 0 {
			continue
		}
		line := lyrics.Line{At: at, End: at + dur, Timed: true}
		var textBuilder strings.Builder
		offset := 0
		for _, m := range matches {
			if m[0] != offset {
				return nil
			}
			text := raw[m[2]:m[3]]
			start, ok := qrcTime(raw[m[4]:m[5]])
			if !ok {
				return nil
			}
			d, ok := qrcTime(raw[m[6]:m[7]])
			// Some QQ lines have a header shorter than the last sung word.
			// Accept a short tail, but not a word before the line or far
			// past the declared end.
			if !ok || start+d > maxLyricTime || start < at || start+d > at+dur+time.Second {
				return nil
			}
			if len(line.Words) > 0 && start < line.Words[len(line.Words)-1].Start {
				return nil
			}
			// Keep the actual word end, not the shorter line header.
			line.End = max(line.End, start+d)
			line.Words = append(line.Words, lyrics.Word{Text: text, Start: start, End: start + d})
			textBuilder.WriteString(text)
			offset = m[1]
		}
		if strings.TrimSpace(raw[offset:]) != "" || len(out) > 0 && at < out[len(out)-1].At {
			return nil
		}
		line.Text = textBuilder.String()
		if strings.TrimSpace(line.Text) != "" {
			out = append(out, line)
		}
	}
	return out
}
