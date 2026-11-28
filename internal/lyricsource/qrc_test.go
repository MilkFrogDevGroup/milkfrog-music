package lyricsource

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

// A fixture encrypted by the original C# helper survives decryption, decompression and XML parsing intact.
func TestQRCFullReference(t *testing.T) {
	b, err := os.ReadFile("testdata/qrc_reference.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct{ Cipher, Plain string }
	if err := json.Unmarshal(bytes.TrimPrefix(b, []byte{239, 187, 191}), &v); err != nil {
		t.Fatal(err)
	}
	got, err := decryptQRC(v.Cipher)
	if err != nil || got != v.Plain {
		t.Fatalf("reference mismatch: %v", err)
	}
	orig, _, err := decodeQQXML(context.Background(), []byte("<root><!--<content>"+v.Cipher+"</content>--></root>"))
	if err != nil {
		t.Fatal(err)
	}
	lines := parseQRC(orig)
	if len(lines) != 2 || lines[0].Text != "Go 你好" || lines[1].Text != " next " || lines[0].Words[1].Start != 1500*time.Millisecond || lines[0].Words[1].End != 3*time.Second || lines[1].End != 6200*time.Millisecond {
		t.Fatalf("timings/spaces lost: %+v", lines)
	}
}

// Literal quotes and a short sung tail used to discard an entire QQ lyric.
func TestQRCQQQuotesAndShortTail(t *testing.T) {
	raw, err := extractQRCText(`<QrcInfos><LyricInfo><Lyric_1 LyricType="1" LyricContent="[1000,1000]Say (1000,500)"hi"(1500,1100)"/></LyricInfo></QrcInfos>`)
	if err != nil {
		t.Fatal(err)
	}
	lines := parseQRC(raw)
	if len(lines) != 1 || lines[0].At != time.Second || lines[0].Text != `Say "hi"` || len(lines[0].Words) != 2 || lines[0].Words[1].Start != 1500*time.Millisecond || lines[0].Words[1].End != 2600*time.Millisecond || lines[0].End != 2600*time.Millisecond {
		t.Fatalf("lost line or original word timing: %+v", lines)
	}
}

// Damaged or oversized QRC input must fail without yielding an alternate invalid timeline.
func TestQRCRejectsInvalidInputs(t *testing.T) {
	for _, s := range []string{"", "xyz", "00", strings.Repeat("0", 16), strings.Repeat("0", (4<<20)+2)} {
		if _, err := decryptQRC(s); err == nil {
			t.Fatalf("accepted malformed cipher of length %d", len(s))
		}
	}
	for _, s := range []string{
		"[999999999999999999999999,1]x(0,1)", "[86400000,1]x(86400000,1)",
		"[0,2000]x(0,99999999999999999999999)", "[1000,2000]x(0,500)",
		"[0,1000]x(0,2001)", "[0,1000]x(2001,1)", "[0,1000]x(800,100)y(200,100)",
		"[0,1000]x(0,500)unparsed", "[2000,1000]x(2000,500)\n[0,1000]y(0,500)",
	} {
		if got := parseQRC(s); len(got) != 0 {
			t.Fatalf("accepted invalid timeline: %q", s)
		}
	}
	for _, s := range []string{"<QrcInfos>", `<QrcInfos><Lyric_1 LyricContent="text"></QrcInfos>`, "<root/>"} {
		if _, err := extractQRCText(s); err == nil {
			t.Fatalf("accepted broken/missing XML content: %s", s)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := decryptQRCContext(ctx, strings.Repeat("0", 16)); err != context.Canceled {
		t.Fatalf("cancellation: %v", err)
	}
}

// The decompressed-size bound also applies to a small, valid compressed ciphertext.
func TestQRCRejectsDecompressionBomb(t *testing.T) {
	var buf bytes.Buffer
	z := zlib.NewWriter(&buf)
	_, _ = z.Write(bytes.Repeat([]byte("x"), maxLyricBytes+1))
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	src := buf.Bytes()
	src = append(src, make([]byte, (8-len(src)%8)%8)...)
	cipher := make([]byte, len(src))
	key := []byte(qqKey)
	a, b, c := qrcKeys(key, false), qrcKeys(key[8:], true), qrcKeys(key[16:], false)
	for i := 0; i < len(src); i += 8 {
		qrcDES(cipher[i:i+8], src[i:i+8], a)
		qrcDES(cipher[i:i+8], cipher[i:i+8], b)
		qrcDES(cipher[i:i+8], cipher[i:i+8], c)
	}
	if _, err := decryptQRC(hex.EncodeToString(cipher)); err == nil {
		t.Fatal("accepted decompression bomb")
	}
}
