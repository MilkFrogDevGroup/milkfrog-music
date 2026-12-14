package netease

import (
	"strconv"
	"time"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// refID makes the opaque reference the rest of the app sees. NetEase IDs are
// int64; no caller outside this package should parse them back.
func refID(id int64) source.Ref {
	return source.Ref{Source: source.SourceNetEase, ID: strconv.FormatInt(id, 10)}
}

func refFromID(id string) source.Ref {
	return source.Ref{Source: source.SourceNetEase, ID: id}
}

// AvailabilityFromLegacy translates NetEase's fee, privilege and program
// markers into the unified availability, for callers that still hold the
// compatibility model.
func AvailabilityFromLegacy(t ncm.Track) source.Availability { return mapAvailability(t) }

// TrackFromLegacy converts an existing NetEase track at the boundary where
// the player still carries the legacy model. Supplemental-source lookups use
// the returned unified Track's title, artists and duration, so the fallback
// logic never reads NetEase's ar/dt/name fields itself.
func TrackFromLegacy(t ncm.Track) source.Track { return mapTrack(t) }

func mapTrack(t ncm.Track) source.Track {
	out := source.Track{
		Ref:                  refID(t.ID),
		Kind:                 source.TrackMusic,
		Title:                t.Name,
		Aliases:              append([]string(nil), t.Alias...),
		Artists:              mapArtists(t.Artists),
		Duration:             time.Duration(t.Duration) * time.Millisecond,
		CoverURL:             t.Album.PicURL,
		Description:          t.Description,
		RecommendationReason: t.Reason,
		Availability:         mapAvailability(t),
	}
	if t.Album.ID != 0 || t.Album.Name != "" || t.Album.PicURL != "" {
		out.Album = mapAlbum(t.Album)
	}
	if t.ProgramID > 0 {
		out.Kind = source.TrackPodcastEpisode
		episode := refID(t.ProgramID)
		out.EpisodeRef = &episode
		out.WebURL = apiBase + "/program?id=" + strconv.FormatInt(t.ProgramID, 10)
	} else if t.ID > 0 {
		out.WebURL = apiBase + "/song?id=" + strconv.FormatInt(t.ID, 10)
	}
	if t.PodcastID > 0 {
		podcast := refID(t.PodcastID)
		out.PodcastRef = &podcast
	}
	return out
}

func mapTracks(tracks []ncm.Track) []source.Track {
	if len(tracks) == 0 {
		return nil
	}
	out := make([]source.Track, len(tracks))
	for i, t := range tracks {
		out[i] = mapTrack(t)
	}
	return out
}

func mapArtist(a ncm.Artist) source.Artist {
	out := source.Artist{Name: a.Name, Aliases: append(append([]string(nil), a.Translations...), a.Aliases...)}
	if a.ID != 0 {
		out.Ref = refID(a.ID)
		out.WebURL = apiBase + "/artist?id=" + strconv.FormatInt(a.ID, 10)
	}
	return out
}

func mapArtists(as []ncm.Artist) []source.Artist {
	if len(as) == 0 {
		return nil
	}
	out := make([]source.Artist, len(as))
	for i, a := range as {
		out[i] = mapArtist(a)
	}
	return out
}

func mapArtistProfile(p ncm.ArtistProfile) source.Artist {
	out := mapArtist(p.Artist)
	out.Aliases = append([]string(nil), p.Alias...)
	out.AvatarURL = p.Avatar
	out.HeaderURL = p.PicURL
	out.Description = p.BriefDesc
	out.Followed = p.Followed
	return out
}

func mapArtistProfiles(ps []ncm.ArtistProfile) []source.Artist {
	if len(ps) == 0 {
		return nil
	}
	out := make([]source.Artist, len(ps))
	for i, p := range ps {
		out[i] = mapArtistProfile(p)
	}
	return out
}

func mapAlbum(a ncm.Album) *source.Album {
	out := &source.Album{Title: a.Name, CoverURL: a.PicURL, WebURL: albumWebURL(a.ID)}
	if a.ID != 0 {
		out.Ref = refID(a.ID)
	}
	return out
}

func mapAlbumProfile(p ncm.AlbumProfile) source.Album {
	out := source.Album{
		Title:       p.Name,
		Artists:     mapArtists(p.Artists),
		CoverURL:    p.PicURL,
		TrackCount:  p.Size,
		Description: p.Description,
		WebURL:      albumWebURL(p.ID),
	}
	if p.ID != 0 {
		out.Ref = refID(p.ID)
	}
	if p.PublishTime > 0 {
		out.ReleasedAt = time.UnixMilli(p.PublishTime)
	}
	return out
}

func mapAlbumProfiles(ps []ncm.AlbumProfile) []source.Album {
	if len(ps) == 0 {
		return nil
	}
	out := make([]source.Album, len(ps))
	for i, p := range ps {
		out[i] = mapAlbumProfile(p)
	}
	return out
}

func albumWebURL(id int64) string {
	if id == 0 {
		return ""
	}
	return apiBase + "/album?id=" + strconv.FormatInt(id, 10)
}

func mapPlaylist(p ncm.Playlist) source.Playlist {
	out := source.Playlist{
		Ref:             refID(p.ID),
		Title:           p.Name,
		Description:     p.Description,
		CoverURL:        p.Cover(),
		Owner:           mapUser(ncm.User{UserID: p.Creator.UserID, Nickname: p.Creator.Nickname}),
		TrackCount:      p.TrackCount,
		PlayCount:       int64(p.PlayCount),
		UpdateFrequency: p.UpdateFreq,
		IsLiked:         p.SpecialType == 5,
		IsPrivate:       p.Privacy == 10,
		IsSubscribed:    p.Subscribed,
		WebURL:          playlistWebURL(p.ID),
	}
	return out
}

func playlistWebURL(id int64) string {
	if id == 0 {
		return ""
	}
	return apiBase + "/playlist?id=" + strconv.FormatInt(id, 10)
}

func mapChart(p ncm.Playlist) source.Chart {
	return source.Chart{Playlist: mapPlaylist(p)}
}

func mapPlaylists(ps []ncm.Playlist) []source.Playlist {
	if len(ps) == 0 {
		return nil
	}
	out := make([]source.Playlist, len(ps))
	for i, p := range ps {
		out[i] = mapPlaylist(p)
	}
	return out
}

func mapUser(u ncm.User) source.User {
	out := source.User{
		Name:      u.Nickname,
		AvatarURL: u.AvatarURL,
		Signature: u.Signature,
		Followers: int64(u.Followeds),
		Following: int64(u.Follows),
	}
	if u.UserID != 0 {
		out.Ref = refID(u.UserID)
		out.WebURL = apiBase + "/user?id=" + strconv.FormatInt(u.UserID, 10)
	}
	return out
}

func mapUsers(us []ncm.User) []source.User {
	if len(us) == 0 {
		return nil
	}
	out := make([]source.User, len(us))
	for i, u := range us {
		out[i] = mapUser(u)
	}
	return out
}

func mapProfile(p ncm.Profile) source.User {
	return mapUser(ncm.User{UserID: p.UserID, Nickname: p.Nickname, AvatarURL: p.AvatarURL})
}

func mapPodcast(p ncm.Podcast) source.Podcast {
	out := source.Podcast{
		Ref:              refID(p.ID),
		Title:            p.Name,
		CoverURL:         p.PicURL,
		Description:      p.Description,
		Category:         p.Category,
		Host:             mapUser(p.DJ),
		EpisodeCount:     p.ProgramCount,
		SubscriberCount:  p.SubCount,
		IsSubscribed:     p.Subed,
		LastEpisodeTitle: p.LastProgram,
	}
	if p.ID != 0 {
		out.WebURL = apiBase + "/radio?id=" + strconv.FormatInt(p.ID, 10)
	}
	return out
}

func mapPodcasts(ps []ncm.Podcast) []source.Podcast {
	if len(ps) == 0 {
		return nil
	}
	out := make([]source.Podcast, len(ps))
	for i, p := range ps {
		out[i] = mapPodcast(p)
	}
	return out
}

// mapEvent translates a NetEase feed post into the unified event model.
func mapEvent(e ncm.Event) source.Event {
	out := source.Event{
		Ref:           refID(e.ID),
		Author:        mapUser(e.User),
		CreatedAt:     time.UnixMilli(e.Time),
		Message:       e.Content.Msg,
		LikeCount:     e.Info.LikedCount,
		CommentCount:  e.Info.CommentCount,
		ShareCount:    e.Info.ShareCount,
		HasVideo:      e.Content.Video,
		ForwardedText: e.Content.Forwarded,
	}
	for _, picture := range e.Pictures {
		out.Pictures = append(out.Pictures, picture.SquareURL)
	}
	if e.Content.Song != nil {
		track := mapTrack(*e.Content.Song)
		out.Track = &track
	}
	if e.Content.Album != nil {
		album := mapAlbumProfile(*e.Content.Album)
		out.Album = &album
	}
	if e.Content.Artist != nil {
		artist := mapArtistProfile(*e.Content.Artist)
		out.Artist = &artist
	}
	if e.Content.Playlist != nil {
		playlist := mapPlaylist(*e.Content.Playlist)
		out.Playlist = &playlist
	}
	return out
}

// mapAvailability translates NetEase's fee, privilege and program markers
// into the app's own playability semantics. fee/privilege/st/pl never leave
// this function.
func mapAvailability(t ncm.Track) source.Availability {
	if t.ProgramID > 0 {
		return source.Availability{Playable: true}
	}
	if p := t.Privilege; p != nil {
		switch {
		case p.St < 0:
			return source.Availability{Playable: false, Reason: "已下架"}
		case p.Pl > 0:
			return source.Availability{Playable: true, MaxQuality: qualityFromBitrate(p.Pl)}
		case t.Fee == 1 || t.Fee == 4:
			return source.Availability{Playable: false, RequiresSubscription: true, Reason: "需要会员或购买"}
		default:
			return source.Availability{Playable: false, Reason: "暂无播放版权"}
		}
	}
	if t.Fee == 1 || t.Fee == 4 {
		return source.Availability{Playable: false, RequiresSubscription: true, Reason: "需要会员或购买"}
	}
	return source.Availability{Playable: true}
}

// attachPrivileges links a details response's separate privilege list to the
// songs it describes. The NetEase package does the same internally, but its
// helper is unexported and some endpoints (search, daily songs) omit them.
func attachPrivileges(tracks []ncm.Track, privileges []ncm.Privilege) {
	if len(tracks) == 0 || len(privileges) == 0 {
		return
	}
	byID := make(map[int64]*ncm.Privilege, len(privileges))
	for i := range privileges {
		byID[privileges[i].ID] = &privileges[i]
	}
	for i := range tracks {
		if p := byID[tracks[i].ID]; p != nil {
			tracks[i].Privilege = p
		}
	}
}

func lacksPrivileges(tracks []ncm.Track) bool {
	for i := range tracks {
		if tracks[i].ProgramID == 0 && tracks[i].Privilege == nil {
			return true
		}
	}
	return false
}

// legacyTrack is the older shape search suggestions, events and podcast
// episodes use: artists/album/duration rather than ar/al/dt.
type legacyTrack struct {
	ID       int64        `json:"id"`
	Name     string       `json:"name"`
	Artists  []ncm.Artist `json:"artists"`
	Album    ncm.Album    `json:"album"`
	Duration int64        `json:"duration"`
}

func (t legacyTrack) track() ncm.Track {
	return ncm.Track{ID: t.ID, Name: t.Name, Artists: t.Artists, Album: t.Album, Duration: t.Duration}
}
