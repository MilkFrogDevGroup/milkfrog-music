package subsonic

import (
	"context"
	"errors"
	"slices"
	"strconv"

	s "milkfrog-music/internal/source"
)

func (c *Client) Library() s.LibraryService    { return c }
func (c *Client) Reporter() s.PlaybackReporter { return c }
func (c *Client) ReportPlayback(ctx context.Context, r s.PlaybackReport) error {
	if !c.valid(r.Track) || r.Source != c.ID() {
		return c.invalid()
	}
	q := params{"id": {r.Track.ID}, "submission": {strconv.FormatBool(r.Played > 0)}}
	if !r.StartedAt.IsZero() {
		q.Set("time", strconv.FormatInt(r.StartedAt.UnixMilli(), 10))
	}
	_, e := c.call(ctx, "scrobble", q)
	return e
}

func (c *Client) Star(ctx context.Context, r s.Ref, kind string, on bool) error {
	if !c.valid(r) || (kind != "id" && kind != "albumId" && kind != "artistId") {
		return c.invalid()
	}
	op := "star"
	if !on {
		op = "unstar"
	}
	_, e := c.call(ctx, op, params{kind: {r.ID}})
	return e
}

func (c *Client) SetTrackLiked(ctx context.Context, r s.Ref, on bool) error {
	return c.Star(ctx, r, "id", on)
}

func (c *Client) FollowArtist(ctx context.Context, r s.Ref, on bool) error {
	return c.Star(ctx, r, "artistId", on)
}

func (c *Client) FollowedArtists(ctx context.Context, p s.PageRequest) (s.ArtistPage, error) {
	d, e := c.List(ctx, "starred", p)
	items, pi := portion(d.Artists, p)
	return s.ArtistPage{Items: items, Page: pi}, e
}

func (c *Client) LikedTracks(ctx context.Context, p s.PageRequest) (s.TrackPage, error) {
	d, e := c.List(ctx, "starred", p)
	items, pi := portion(d.Tracks, p)
	return s.TrackPage{Items: items, Page: pi}, e
}

func (c *Client) LikedTrackRefs(ctx context.Context) ([]s.Ref, error) {
	d, e := c.call(ctx, "getStarred2", nil)
	var rs []s.Ref
	for _, t := range d.Starred2.Song {
		rs = append(rs, c.ref(t.ID))
	}
	return rs, e
}

func (c *Client) Playlists(ctx context.Context) (made, saved []s.Playlist, err error) {
	d, e := c.call(ctx, "getPlaylists", nil)
	for _, x := range d.Playlists.Playlist {
		p := c.playlist(x)
		if p.IsSubscribed {
			saved = append(saved, p)
		} else {
			made = append(made, p)
		}
	}
	return made, saved, e
}

func (c *Client) CreatePlaylist(ctx context.Context, r s.CreatePlaylistRequest) (*s.Playlist, error) {
	d, e := c.call(ctx, "createPlaylist", params{"name": {r.Title}})
	if e != nil {
		return nil, e
	}
	p := c.playlist(d.Playlist)
	return &p, nil
}

func (c *Client) update(ctx context.Context, r s.Ref, q params) error {
	if !c.valid(r) {
		return c.invalid()
	}
	q.Set("playlistId", r.ID)
	_, e := c.call(ctx, "updatePlaylist", q)
	return e
}

func (c *Client) RenamePlaylist(ctx context.Context, r s.Ref, title string) error {
	return c.update(ctx, r, params{"name": {title}})
}

func (c *Client) Edit(ctx context.Context, r s.Ref, title, description string) error {
	return c.update(ctx, r, params{"name": {title}, "comment": {description}})
}

func (c *Client) DeletePlaylist(ctx context.Context, r s.Ref) error {
	_, e := c.byID(ctx, "deletePlaylist", r)
	return e
}

func (c *Client) AddTracks(ctx context.Context, r s.Ref, rs []s.Ref) error {
	q := params{}
	for _, t := range rs {
		if !c.valid(t) {
			return c.invalid()
		}
		q.Add("songIdToAdd", t.ID)
	}
	return c.update(ctx, r, q)
}

func (c *Client) RemoveAt(ctx context.Context, r s.Ref, expected []s.Ref, indices []int) error {
	pl, e := c.GetPlaylist(ctx, r, s.PageRequest{Limit: 1})
	if e != nil {
		return e
	}
	if pl.Playlist.IsSubscribed {
		return c.fail("updatePlaylist", s.CodeForbidden, "歌单只读")
	}
	if !slices.Equal(pl.TrackRefs, expected) {
		return errors.New("歌单已变化，请刷新后重新选择")
	}
	q := params{}
	seen := map[int]bool{}
	for _, i := range indices {
		if i < 0 || i >= len(expected) || seen[i] {
			return c.invalid()
		}
		seen[i] = true
		q.Add("songIndexToRemove", strconv.Itoa(i))
	}
	return c.update(ctx, r, q)
}

func (c *Client) RemoveTracks(ctx context.Context, r s.Ref, rs []s.Ref) error {
	pl, e := c.GetPlaylist(ctx, r, s.PageRequest{Limit: 1})
	if e != nil {
		return e
	}
	var idx []int
	for _, t := range rs {
		i := slices.Index(pl.TrackRefs, t)
		if i < 0 || slices.Contains(pl.TrackRefs[i+1:], t) {
			return errors.New("请选择具体歌单位置")
		}
		idx = append(idx, i)
	}
	return c.RemoveAt(ctx, r, pl.TrackRefs, idx)
}

func (c *Client) SetPlaylistSubscribed(context.Context, s.Ref, bool) error { return c.unsupported() }
func (c *Client) SubscribePodcast(context.Context, s.Ref, bool) error      { return c.unsupported() }
func (c *Client) SubscribedPodcasts(context.Context, s.PageRequest) (s.PodcastPage, error) {
	return s.PodcastPage{}, c.unsupported()
}
