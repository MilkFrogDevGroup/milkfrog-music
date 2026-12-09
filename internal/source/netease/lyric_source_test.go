package netease

import (
	"context"
	"net/http"
	"testing"

	"milkfrog-music/internal/source"
)

// GetLyric uses NetEase's word-timed YRC when both endpoints answer, and
// keeps the translation from the older lyric endpoint.
func TestGetLyricPrefersYRC(t *testing.T) {
	lrc := readFixture(t, "lyrics_lrc.json")
	yrc := readFixture(t, "lyrics_yrc.json")
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return jsonResponse(http.StatusOK, lrc), nil
		}
		return jsonResponse(http.StatusOK, yrc), nil
	})

	got, err := New().GetLyric(context.Background(), refID(186016))
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != source.SourceNetEase || got.Track.ID != "186016" || len(got.Lines) != 2 {
		t.Fatalf("lyric: %+v", got)
	}
	if !got.HasWordTiming || !got.HasTranslation || len(got.Lines[0].Words) != 3 {
		t.Fatalf("flags/lines: %+v", got)
	}
	if got.Lines[0].Text != "故事的小黄花" || got.Lines[0].Translation != "The little yellow flower" {
		t.Fatalf("first line: %+v", got.Lines[0])
	}
}

// Without YRC, GetLyric still returns the older line-timed lyrics.
func TestGetLyricFallsBackToLRC(t *testing.T) {
	lrc := readFixture(t, "lyrics_lrc.json")
	mockHTTP(t, func(r *http.Request) (*http.Response, error) {
		if r.Method == http.MethodGet {
			return jsonResponse(http.StatusOK, lrc), nil
		}
		return jsonResponse(http.StatusOK, []byte(`{"code":200,"yrc":{"lyric":""}}`)), nil
	})

	got, err := New().GetLyric(context.Background(), refID(186016))
	if err != nil {
		t.Fatal(err)
	}
	if got.HasWordTiming || !got.HasTranslation || len(got.Lines) != 2 || got.Lines[0].Text != "故事的小黄花" {
		t.Fatalf("lyric: %+v", got)
	}
}
