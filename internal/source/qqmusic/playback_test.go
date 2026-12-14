package qqmusic

import (
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"milkfrog-music/internal/source"
)

// MP3 denial used to hide an available M4A file for the very same recording.
func TestM4APlaybackFallback(t *testing.T) {
	old := accountHTTP
	defer func() { accountHTTP = old }()
	accountHTTP = &http.Client{Transport: testTransport(func(r *http.Request) (*http.Response, error) {
		var rpc struct {
			Req struct {
				Method string
				Param  struct{ Filename []string }
			} `json:"req_0"`
		}
		if err := json.NewDecoder(r.Body).Decode(&rpc); err != nil {
			t.Fatal(err)
		}
		data := `{"track_info":{"id":1,"mid":"track","file":{"media_mid":"media","size_128mp3":99,"size_320mp3":199,"size_96aac":88}}}`
		if rpc.Req.Method == "CgiGetVkey" {
			if !slices.Equal(rpc.Req.Param.Filename, []string{"M800media.mp3", "M500media.mp3", "C400media.m4a"}) {
				t.Fatal(rpc.Req.Param.Filename)
			}
			data = `{"sip":["https://audio.example/"],"midurlinfo":[{"result":104003},{"result":104003},{"result":0,"purl":"C400media.m4a?vkey=test"}]}`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"code":0,"req_0":{"code":0,"data":` + data + `}}`))}, nil
	})}
	info, err := (*session)(nil).resolveAudio(t.Context(), source.StreamRequest{Track: ref("track"), Quality: source.QualityHigh, AllowQualityFallback: true}, false)
	if err != nil || info.Format != source.FormatM4A || info.Size != 88 || info.Quality != source.QualityLow {
		t.Fatalf("stream=%+v err=%v", info, err)
	}
}
