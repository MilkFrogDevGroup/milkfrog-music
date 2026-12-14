package app

import (
	"os"
	"testing"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/qqmusic"
)

// Personal playlist summaries must open QQ tracks through the same adapter used by the player UI.
func TestLiveQQPersonalPlaylists(t *testing.T) {
	if os.Getenv("LIVE_QQ_CATALOG") == "" {
		t.Skip("requires the acceptance QQ Music session")
	}
	reg := source.NewRegistry()
	if err := reg.Register(qqmusic.Factory{}); err != nil {
		t.Fatal(err)
	}
	catalog := registryCatalog{selected: source.SourceQQMusic, registry: func() source.Registry { return reg }}
	status, lists, err := (&qqmusic.Source{}).AccountOverview(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if status.User == nil || status.User.AvatarURL == "" {
		t.Fatal("missing signed-in avatar")
	}
	if _, err := netease.Fetch(artworkSize(status.User.AvatarURL, 120)); err != nil {
		t.Fatal("fetching avatar", err)
	}
	if len(lists) == 0 {
		t.Skip("account has no personal playlists")
	}
	for _, p := range lists {
		pl, err := catalog.Playlist(t.Context(), p.Ref)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("summary %d, detail %d, rows %d", p.TrackCount, pl.TrackCount, len(pl.Tracks))
		if p.TrackCount >= 0 && p.TrackCount != pl.TrackCount {
			t.Fatal("missing playlist tracks")
		}
		for _, tr := range pl.Tracks {
			if tr.Ref.Source != source.SourceQQMusic || tr.Ref.ID == "" {
				t.Fatal("lost QQ track identity")
			}
		}
	}
}
