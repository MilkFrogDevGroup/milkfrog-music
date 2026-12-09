package netease

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// The personal FM's next songs map to unified tracks, and the requested count
// limits them without changing their order.
func TestRadioNextMapsPersonalFM(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake FM should not use HTTP")
		return nil, nil
	})
	s.client.session = func() string { return "MUSIC_U=session" }
	var mode string
	s.personalFM = func(_ context.Context, got string) ([]ncm.Track, error) {
		mode = got
		return []ncm.Track{
			{ID: 7, Name: "晴天", Artists: []ncm.Artist{{ID: 1, Name: "周杰伦"}},
				Album: ncm.Album{ID: 2, Name: "叶惠美", PicURL: "cover"}, Duration: 269000,
				Privilege: &ncm.Privilege{ID: 7, Pl: 320000}},
			{ID: 8, Name: "七里香", Artists: []ncm.Artist{{ID: 1, Name: "周杰伦"}}, Duration: 299000},
		}, nil
	}

	page, err := s.Radio().Next(context.Background(), source.RadioRequest{Kind: source.RadioPersonal, Count: 1})
	if err != nil {
		t.Fatal(err)
	}
	if mode != ncm.FMDefault {
		t.Fatalf("mode = %q", mode)
	}
	if len(page.Items) != 1 || page.Items[0].Title != "晴天" || page.Items[0].Ref.ID != "7" ||
		page.Items[0].Artists[0].Name != "周杰伦" || page.Items[0].Duration != 269*time.Second {
		t.Fatalf("tracks: %+v", page.Items)
	}
	if !page.Items[0].Available() || !page.Page.HasMore || page.Page.Total != -1 {
		t.Fatalf("availability/page: %+v %+v", page.Items[0].Availability, page.Page)
	}
}

// The personal FM needs the listener's session: signed out, it fails before
// asking for songs.
func TestRadioNextRequiresSession(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake FM should not use HTTP")
		return nil, nil
	})
	s.personalFM = func(context.Context, string) ([]ncm.Track, error) {
		t.Fatal("FM was fetched without a session")
		return nil, nil
	}
	_, err := s.Radio().Next(context.Background(), source.RadioRequest{Kind: source.RadioPersonal})
	var se *source.SourceError
	if !errors.As(err, &se) || se.Code != source.CodeUnauthorized {
		t.Fatalf("error = %v, want unauthorized", err)
	}
}

// Trash sends the track the listener rejected to the FM, once signed in.
func TestRadioTrashMapsTrack(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake trash should not use HTTP")
		return nil, nil
	})
	s.client.session = func() string { return "MUSIC_U=session" }
	var got int64
	s.fmTrash = func(_ context.Context, id int64) error {
		got = id
		return nil
	}
	if err := s.Radio().Trash(context.Background(), refID(7)); err != nil {
		t.Fatal(err)
	}
	if got != 7 {
		t.Fatalf("trash id = %d", got)
	}
}

// A canceled radio request returns the unified cancellation code and does not
// ask the FM.
func TestRadioNextCanceled(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("the fake FM should not use HTTP")
		return nil, nil
	})
	s.client.session = func() string { return "MUSIC_U=session" }
	s.personalFM = func(context.Context, string) ([]ncm.Track, error) {
		t.Fatal("FM was fetched after cancellation")
		return nil, nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.Radio().Next(ctx, source.RadioRequest{Kind: source.RadioPersonal})
	var se *source.SourceError
	if !errors.As(err, &se) || se.Code != source.CodeCanceled {
		t.Fatalf("error = %v, want canceled", err)
	}
}
