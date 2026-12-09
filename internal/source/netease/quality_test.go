package netease

import (
	"testing"
	"time"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// Every unified quality maps to exactly one NetEase level and back; unknown
// values fall back to the safest standard level.
func TestQualityLevelMapping(t *testing.T) {
	for _, tc := range []struct {
		quality source.Quality
		level   string
	}{
		{source.QualityLow, "standard"},
		{source.QualityMedium, "higher"},
		{source.QualityHigh, "exhigh"},
		{source.QualityLossless, "lossless"},
		{source.QualityHiRes, "hires"},
		{source.QualityUnknown, "standard"},
	} {
		if got := levelForQuality(tc.quality); got != tc.level {
			t.Errorf("%v: level %q", tc.quality, got)
		}
		if tc.quality != source.QualityUnknown {
			if got := qualityFromLevel(tc.level); got != tc.quality {
				t.Errorf("%q: quality %v", tc.level, got)
			}
		}
	}
	if got := qualityFromLevel("unknown"); got != source.QualityUnknown {
		t.Fatalf("unknown level: %v", got)
	}
}

// Loudness and a signed-URL lifetime survive the adapter instead of living in
// a player side channel; a URL without one stays unknown.
func TestStreamInfoCarriesGainPeakAndExpiry(t *testing.T) {
	stream := ncm.Stream{
		URL:   "https://cdn.example/song.mp3?expires=1700000000",
		Level: "exhigh",
		Type:  "mp3",
		Size:  12,
		Gain:  -6.6,
		Peak:  0.9,
	}
	info, ok := streamInfoFrom(refID(1), &stream, source.QualityHigh, false)
	if !ok {
		t.Fatal("stream rejected")
	}
	if info.Gain != -6.6 || info.Peak != 0.9 {
		t.Fatalf("gain/peak: %+v", info)
	}
	if want := time.Unix(1700000000, 0); !info.ExpiresAt.Equal(want) {
		t.Fatalf("expiry=%v want %v", info.ExpiresAt, want)
	}
	if got := streamExpiresAt("https://cdn.example/song.mp3"); !got.IsZero() {
		t.Fatalf("unknown expiry=%v", got)
	}
}

// The degradation chain is requested quality downwards, and exactly one
// attempt when the caller forbids falling back.
func TestQualityCandidates(t *testing.T) {
	got := qualityCandidates(source.QualityHiRes, true)
	want := []source.Quality{source.QualityHiRes, source.QualityLossless, source.QualityHigh, source.QualityMedium, source.QualityLow}
	if len(got) != len(want) {
		t.Fatalf("chain: %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("chain: %v", got)
		}
	}
	if got := qualityCandidates(source.QualityHiRes, false); len(got) != 1 || got[0] != source.QualityHiRes {
		t.Fatalf("no fallback: %v", got)
	}
	if got := qualityCandidates(source.QualityUnknown, true); len(got) != 1 || got[0] != source.QualityLow {
		t.Fatalf("unknown request: %v", got)
	}
}

// A stream's actual level decides StreamInfo.Quality, and a lower stream is
// rejected unless the caller allowed quality fallback.
func TestStreamInfoFromFixture(t *testing.T) {
	var res struct {
		Data []struct {
			ncm.Stream
			URL string `json:"url"`
		} `json:"data"`
	}
	decodeFixtureInto(t, "stream_ok.json", &res)
	stream := res.Data[0].Stream
	stream.URL = res.Data[0].URL

	info, ok := streamInfoFrom(refID(186016), &stream, source.QualityHigh, false)
	if !ok || info.Quality != source.QualityHigh || info.Format != source.FormatMP3 || info.Bitrate != 320000 {
		t.Fatalf("exhigh stream: %+v %v", info, ok)
	}
	if info.URL != "https://example.invalid/song.mp3" || info.Size != 4300000 || info.Delivery != source.DeliveryURL || !info.Seekable {
		t.Fatalf("stream fields: %+v", info)
	}
	if _, ok := streamInfoFrom(refID(186016), &stream, source.QualityLossless, false); ok {
		t.Fatal("a lower stream was accepted without fallback")
	}
	if info, ok := streamInfoFrom(refID(186016), &stream, source.QualityLossless, true); !ok || info.Quality != source.QualityHigh {
		t.Fatalf("fallback stream: %+v %v", info, ok)
	}
}

// A bit rate from the privilege table becomes the highest quality the
// listener may play.
func TestQualityFromBitrate(t *testing.T) {
	for _, tc := range []struct {
		bitrate int
		want    source.Quality
	}{
		{0, source.QualityUnknown},
		{128000, source.QualityLow},
		{192000, source.QualityMedium},
		{320000, source.QualityHigh},
		{999000, source.QualityLossless},
		{1900000, source.QualityHiRes},
	} {
		if got := qualityFromBitrate(tc.bitrate); got != tc.want {
			t.Errorf("%d: %v", tc.bitrate, got)
		}
	}
}
