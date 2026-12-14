package app

import (
	"encoding/json"
	"testing"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// A QQ result keeps its MID across queue persistence and cannot address the NetEase track with the same number.
func TestQQTrackQueueIdentity(t *testing.T) {
	r := source.Ref{Source: source.SourceQQMusic, ID: "003rJSwm3TechU"}
	res, err := catalogSearchResultFromSource(source.SearchResult{Tracks: []source.Track{{Ref: r, NumericID: 123, Availability: source.Availability{Playable: true}, Artists: []source.Artist{{Ref: source.Ref{Source: r.Source, ID: "artist-mid"}, NumericID: 45}}}}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res.Songs[0])
	if err != nil {
		t.Fatal(err)
	}
	var restored netease.Track
	if err := json.Unmarshal(b, &restored); err != nil {
		t.Fatal(err)
	}
	if restored.Ref != r || restored.ID == 123 || restored.CatalogID() != 0 || restored.Thread() != "" {
		t.Fatalf("wrong restored identity %+v", restored)
	}
	if got := catalogRef(restored.Artists[0].ID); got != (source.Ref{Source: r.Source, ID: "45"}) {
		t.Fatalf("wrong artist link %+v", got)
	}
}
