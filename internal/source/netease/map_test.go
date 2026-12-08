package netease

import (
	"testing"
	"time"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// A normal search song keeps its ID, credits, album, duration and playability.
func TestMapSearchSong(t *testing.T) {
	res := decodeFixture[searchResponse](t, "search.json")
	if len(res.Result.Songs) != 3 {
		t.Fatalf("songs: %d", len(res.Result.Songs))
	}
	got := mapTrack(res.Result.Songs[0])
	if got.Ref != (source.Ref{Source: source.SourceNetEase, ID: "186016"}) || got.Title != "晴天" || got.Kind != source.TrackMusic {
		t.Fatalf("identity: %+v", got)
	}
	if len(got.Artists) != 1 || got.Artists[0].Ref.ID != "6452" || got.Artists[0].Name != "周杰伦" {
		t.Fatalf("artists: %+v", got.Artists)
	}
	if got.Album == nil || got.Album.Ref.ID != "18916" || got.Album.Title != "叶惠美" || got.Album.CoverURL == "" {
		t.Fatalf("album: %+v", got.Album)
	}
	if got.Duration != 269*time.Second || got.CoverURL == "" || got.WebURL == "" {
		t.Fatalf("duration/cover/url: %+v", got)
	}
	if len(got.Aliases) != 1 || got.Aliases[0] != "Sunny Day" || got.RecommendationReason != "每日推荐" {
		t.Fatalf("aliases/reason: %+v", got)
	}
	if !got.Availability.Playable || got.Availability.MaxQuality != source.QualityHigh {
		t.Fatalf("availability: %+v", got.Availability)
	}
}

// The player's legacy track becomes a unified Track at the adapter boundary,
// so supplemental-source queries read title, artists and duration from it.
func TestTrackFromLegacy(t *testing.T) {
	got := TrackFromLegacy(ncm.Track{
		ID:       5,
		Name:     "Song",
		Artists:  []ncm.Artist{{ID: 7, Name: "Artist"}},
		Duration: 12_000,
	})
	if got.Ref.ID != "5" || got.Title != "Song" || len(got.Artists) != 1 || got.Artists[0].Name != "Artist" || got.Duration != 12*time.Second {
		t.Fatalf("track=%+v", got)
	}
}

// Missing arrays and album fields do not panic or invent values, and a VIP
// song without playable rights says why it cannot play.
func TestMapMissingFieldsAndMultipleArtists(t *testing.T) {
	res := decodeFixture[searchResponse](t, "search.json")
	multi := mapTrack(res.Result.Songs[1])
	if len(multi.Artists) != 2 || multi.Artists[1].Name != "乙" {
		t.Fatalf("multiple artists: %+v", multi.Artists)
	}
	if multi.Album != nil || multi.Duration != 0 || len(multi.Aliases) != 0 {
		t.Fatalf("missing album/duration/aliases: %+v", multi)
	}
	if multi.Availability.Playable || !multi.Availability.RequiresSubscription || multi.Availability.MaxQuality != source.QualityUnknown {
		t.Fatalf("VIP availability: %+v", multi.Availability)
	}
	sparse := mapTrack(res.Result.Songs[2])
	if len(sparse.Artists) != 0 || sparse.Album != nil || sparse.Duration != 0 {
		t.Fatalf("empty arrays: %+v", sparse)
	}
	if !sparse.Availability.Playable {
		t.Fatalf("free sparse song: %+v", sparse.Availability)
	}
}

// fee, privilege, takedown and program markers become the app's own
// availability semantics, with no NetEase fields escaping.
func TestMapAvailability(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   ncm.Track
		want source.Availability
	}{
		{"free", ncm.Track{Fee: 8}, source.Availability{Playable: true}},
		{"vip", ncm.Track{Fee: 1}, source.Availability{Playable: false, RequiresSubscription: true, Reason: "需要会员或购买"}},
		{"paid album", ncm.Track{Fee: 4}, source.Availability{Playable: false, RequiresSubscription: true, Reason: "需要会员或购买"}},
		{"taken down", ncm.Track{Fee: 8, Privilege: &ncm.Privilege{St: -200, Pl: 128000}}, source.Availability{Playable: false, Reason: "已下架"}},
		{"no rights", ncm.Track{Fee: 1, Privilege: &ncm.Privilege{St: 0, Pl: 0}}, source.Availability{Playable: false, RequiresSubscription: true, Reason: "需要会员或购买"}},
		{"subscriber lossless", ncm.Track{Fee: 1, Privilege: &ncm.Privilege{St: 0, Pl: 999000}}, source.Availability{Playable: true, MaxQuality: source.QualityLossless}},
		{"subscriber hires", ncm.Track{Fee: 1, Privilege: &ncm.Privilege{St: 0, Pl: 1900000}}, source.Availability{Playable: true, MaxQuality: source.QualityHiRes}},
		{"episode", ncm.Track{Fee: 1, ProgramID: 9}, source.Availability{Playable: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mapAvailability(tc.in); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}

// A playlist maps its owner, privacy, subscription and cover, and its
// trackIds stay available as refs even when only one track is loaded.
func TestMapPlaylist(t *testing.T) {
	res := decodeFixture[playlistResponse](t, "playlist.json")
	got := mapPlaylist(res.Playlist)
	if got.Ref.ID != "24381616" || got.Title != "测试歌单" || got.CoverURL == "" {
		t.Fatalf("identity: %+v", got)
	}
	if got.Owner.Ref.ID != "42" || got.Owner.Name != "小明" {
		t.Fatalf("owner: %+v", got.Owner)
	}
	if got.TrackCount != 3 || got.PlayCount != 12 || !got.IsPrivate || !got.IsSubscribed || got.IsLiked {
		t.Fatalf("flags: %+v", got)
	}
	ids := playlistTrackIDs(res.Playlist)
	want := []int64{186016, 1002, 1003}
	if len(ids) != len(want) {
		t.Fatalf("track ids: %v", ids)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("track ids: %v", ids)
		}
	}
}

// Album and artist profiles map their own cover, header, aliases and
// release time without retaining NetEase's img1v1Url or briefDesc names.
func TestMapAlbumAndArtist(t *testing.T) {
	album := mapAlbumProfile(ncm.AlbumProfile{
		Album:       ncm.Album{ID: 7, Name: "专辑", PicURL: "cover"},
		Artists:     []ncm.Artist{{ID: 8, Name: "歌手"}},
		PublishTime: 1_700_000_000_000,
		Size:        3,
		Description: "说明",
	})
	if album.Ref.ID != "7" || album.Title != "专辑" || album.CoverURL != "cover" || album.TrackCount != 3 || len(album.Artists) != 1 {
		t.Fatalf("album: %+v", album)
	}
	if album.ReleasedAt.UnixMilli() != 1_700_000_000_000 {
		t.Fatalf("release: %v", album.ReleasedAt)
	}
	artist := mapArtistProfile(ncm.ArtistProfile{
		Artist:    ncm.Artist{ID: 8, Name: "歌手"},
		Avatar:    "square",
		PicURL:    "wide",
		Alias:     []string{"Alias"},
		BriefDesc: "简介",
		Followed:  true,
	})
	if artist.Ref.ID != "8" || artist.AvatarURL != "square" || artist.HeaderURL != "wide" || len(artist.Aliases) != 1 || !artist.Followed {
		t.Fatalf("artist: %+v", artist)
	}
}

// The unified availability keeps the verdict the legacy fee/privilege
// judgement gave, including the guards that stop untitled songs and episodes
// from being looked up elsewhere.
func TestAvailabilityVerdicts(t *testing.T) {
	tests := []struct {
		name       string
		track      ncm.Track
		available  bool
		unlockable bool
	}{
		{"free", ncm.Track{Name: "a", Fee: 8}, true, false},
		{"vip", ncm.Track{Name: "b", Fee: 1}, false, true},
		{"paid album", ncm.Track{Name: "c", Fee: 4}, false, true},
		{"taken down", ncm.Track{Name: "d", Fee: 8, Privilege: &ncm.Privilege{St: -200, Pl: 128000}}, false, true},
		{"no rights", ncm.Track{Name: "e", Fee: 8, Privilege: &ncm.Privilege{St: 0, Pl: 0}}, false, true},
		{"subscribed vip", ncm.Track{Name: "f", Fee: 1, Privilege: &ncm.Privilege{St: 0, Pl: 320000}}, true, false},
		{"subscriber lossless", ncm.Track{Name: "g", Fee: 1, Privilege: &ncm.Privilege{St: 0, Pl: 999000}}, true, false},
		{"episode", ncm.Track{Name: "h", Fee: 1, ProgramID: 9}, true, false},
		{"untitled locked song", ncm.Track{Fee: 1}, false, false},
		{"untitled free song", ncm.Track{Fee: 8}, true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			track := mapTrack(tt.track)
			if got := track.Available(); got != tt.available {
				t.Errorf("Available() = %v, want %v", got, tt.available)
			}
			if got := track.Unlockable(); got != tt.unlockable {
				t.Errorf("Unlockable() = %v, want %v", got, tt.unlockable)
			}
		})
	}
}
