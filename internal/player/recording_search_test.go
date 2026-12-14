package player

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
	ncm "milkfrog-music/internal/source/netease"
	"milkfrog-music/internal/unlock"
)

type recordingCatalogue struct {
	sourcepkg.MusicSource
	search func(string) []sourcepkg.Track
}

func (recordingCatalogue) ID() sourcepkg.SourceID { return sourcepkg.SourceNetEase }
func (c recordingCatalogue) Search(_ context.Context, r sourcepkg.SearchRequest) (sourcepkg.SearchResult, error) {
	return sourcepkg.SearchResult{Tracks: c.search(r.Query)}, nil
}

// A translated QQ display title and a translated performer used to hide the original among covers and instrumental recordings.
func TestFindRecordingWithTranslatedMetadata(t *testing.T) {
	var track netease.Track
	if err := json.Unmarshal([]byte(`{"id":123,"name":"君との明日","ar":[{"name":"タイナカ彩智","tns":["田井中彩智"]}],"dt":226000}`), &track); err != nil {
		t.Fatal(err)
	}
	original := ncm.TrackFromLegacy(track)
	instrumental := original
	instrumental.Title += "-instrumental-"
	instrumental.Ref.ID = "instrumental"
	cover := original
	cover.Artists = []sourcepkg.Artist{{Name: "小狼"}}
	cover.Ref.ID = "cover"
	catalogue := recordingCatalogue{search: func(term string) []sourcepkg.Track {
		if term == "君との明日" {
			return []sourcepkg.Track{cover, instrumental, original}
		}
		return []sourcepkg.Track{cover, instrumental}
	}}
	ref, err := findRecording(t.Context(), catalogue, unlock.Query{Name: "君との明日 (和你的明天)", Artists: []string{"田井中彩智"}, Duration: 226 * time.Second})
	if err != nil || ref != original.Ref {
		t.Fatalf("selected %v, err=%v", ref, err)
	}
}

// These real QQ titles previously missed their matching recording in the NetEase catalogue.
func TestLiveTranslatedQQRecordingSearch(t *testing.T) {
	if os.Getenv("LIVE") == "" {
		t.Skip("requires NetEase")
	}
	src := ncm.New()
	for _, q := range []unlock.Query{
		{Name: "君との明日 (和你的明天)", Artists: []string{"田井中彩智"}, Duration: 226 * time.Second},
		{Name: "IGNITE (点燃)", Artists: []string{"藍井エイル"}, Duration: 244 * time.Second},
		{Name: "あなたがいた森 (你所在的森林)", Album: "ricordanza - Fate/stay night TV song collection -", Artists: []string{"树海"}, Duration: 299 * time.Second},
	} {
		ref, err := findRecording(t.Context(), src, q)
		if err != nil {
			t.Errorf("%s: %v", q.Name, err)
		} else {
			t.Logf("%s -> %s", q.Name, ref.ID)
		}
	}
}

// The original album was lost to a reissue because QQ rounds lengths down to whole seconds.
func TestForestRecordingPrefersOriginalAlbum(t *testing.T) {
	q := unlock.Query{Name: "あなたがいた森 (你所在的森林)", Artists: []string{"树海"}, Duration: 299 * time.Second, Album: "ricordanza - Fate/stay night TV song collection -"}
	row := func(id, album string, ms int64) sourcepkg.Track {
		return sourcepkg.Track{Ref: sourcepkg.Ref{Source: sourcepkg.SourceNetEase, ID: id}, Title: "あなたがいた森", Artists: []sourcepkg.Artist{{Name: "樹海", Aliases: []string{"じゅかい", "Jyukai"}}}, Album: &sourcepkg.Album{Title: album}, Duration: time.Duration(ms) * time.Millisecond}
	}
	catalogue := recordingCatalogue{search: func(string) []sourcepkg.Track {
		return []sourcepkg.Track{row("752182", "Wild flower", 298813), row("4941514", q.Album, 299800)}
	}}
	ref, err := findRecording(t.Context(), catalogue, q)
	if err != nil || ref.ID != "4941514" {
		t.Fatalf("selected %v, err=%v", ref, err)
	}
}
