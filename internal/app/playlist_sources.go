package app

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// Personal shelves must never default to a different signed-in provider.
func (a *app) sourcePlaylists(id source.SourceID) (made, saved []catalogPlaylist) {
	switch id {
	case "", source.SourceNetEase:
		return a.mine, a.saved
	case source.SourceQQMusic:
		if a.qqUser != nil {
			return a.qqMine, nil
		}
	default:
		if id.Private() && a.private.id == id {
			return a.private.made, a.private.saved
		}
	}
	return nil, nil
}

func netPlaylistRef(id int64) source.Ref {
	return source.Ref{Source: source.SourceNetEase, ID: strconv.FormatInt(id, 10)}
}

// Legacy queues lack a Ref; their local file IDs are negative.
func playlistSource(tr *catalogTrack) source.SourceID {
	if tr.Ref.Source != "" {
		return tr.Ref.Source
	}
	if tr.ID < 0 {
		return source.SourceLocal
	}
	return source.SourceNetEase
}

func needsNetRecording(tr *catalogTrack) bool {
	switch playlistSource(tr) {
	case source.SourceNetEase:
		return false
	case source.SourceLocal:
		return tr.ID >= 0 || tr.MatchedID <= 0 || tr.MatchedID >= netease.QQTrackOffset
	default:
		return true
	}
}

// Do not use a local path, stream URL or server address as a public search term.
func publicTag(text string) bool {
	text = strings.TrimSpace(text)
	return text != "" && !strings.ContainsAny(text, "\\\r\n\x00") && !strings.Contains(text, ":/") && !strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "../") && !strings.HasPrefix(text, "./")
}

func searchableTrack(tr *catalogTrack) bool {
	if tr.ID == 0 || isEpisode(tr) || !publicTag(tr.Name) || tr.Duration <= 0 || tr.Duration > 86400000 || len(tr.Artists) == 0 {
		return false
	}
	for _, a := range tr.Artists {
		if !publicTag(a.Name) {
			return false
		}
	}
	return true
}

// Only user-initiated writes map the recording. Never reinterpret another
// library's ID as a native song ID, even when the numbers happen to match.
func playlistDestination(tr *catalogTrack) source.SourceID {
	active, origin := source.DefaultRegistry().ActiveID(), playlistSource(tr)
	if active == "" {
		active = source.SourceNetEase
	}
	if active == origin {
		return origin
	}
	if active != source.SourceNetEase && active != source.SourceQQMusic || isEpisode(tr) {
		return ""
	}
	switch origin {
	case source.SourceNetEase:
		if tr.ID <= 0 || tr.ID >= netease.QQTrackOffset {
			return ""
		}
	case source.SourceQQMusic:
		if tr.Ref.ID == "" || tr.ID <= netease.QQTrackOffset || tr.ID >= 2*netease.QQTrackOffset {
			return ""
		}
	default:
		if origin != source.SourceLocal && !origin.Private() && origin != source.SourceBilibili {
			return ""
		}
		if active == source.SourceNetEase && !needsNetRecording(tr) {
			return active
		}
		if !searchableTrack(tr) {
			return ""
		}
	}
	return active
}

func trackMetadata(t *catalogTrack) lyricsource.Metadata {
	m := lyricsource.Metadata{Title: t.Name, Duration: t.Length()}
	if playlistSource(t) == source.SourceNetEase {
		m.ID = t.CatalogID()
	}
	if publicTag(t.Album.Name) {
		m.Album = t.Album.Name
	}
	for _, ar := range t.Artists {
		if len(t.Artists) == 1 && (playlistSource(t) == source.SourceLocal || t.Ref.Source.Private()) {
			// File tags and older Subsonic servers can return a single credit
			// string. Do not split unspaced slashes (AC/DC) or ampersands.
			credits := strings.ReplaceAll(strings.ReplaceAll(ar.Name, " / ", ";"), "；", ";")
			for _, name := range strings.Split(credits, ";") {
				m.Artists = append(m.Artists, strings.TrimSpace(name))
			}
		} else {
			m.Artists = append(m.Artists, ar.Name)
		}
	}
	return m
}

func (a *app) playlistTargets(tr *catalogTrack, current int64) []catalogPlaylist {
	id := playlistDestination(tr)
	if id == "" {
		return nil
	}
	if id != playlistSource(tr) {
		current = 0 // Identical playlist numbers across providers are unrelated.
	}
	lists, _ := a.sourcePlaylists(id)
	var out []catalogPlaylist
	for _, pl := range lists {
		if pl.SpecialType != 5 && pl.ID != current {
			out = append(out, pl)
		}
	}
	return out
}

var matchQQPlaylistTrack = (lyricsource.QQProvider{}).MatchRecording

var addQQPlaylistTrack = func(ctx context.Context, owner, playlist, track source.Ref, numericID int64) (bool, error) {
	src, err := source.DefaultRegistry().Lookup(ctx, source.SourceQQMusic)
	if err != nil {
		return false, err
	}
	writer, ok := src.(interface {
		AddToPlaylist(context.Context, source.Ref, source.Ref, source.Ref, int64) (bool, error)
	})
	if !ok {
		return false, errors.New("当前 QQ 音乐源不支持添加歌曲")
	}
	return writer.AddToPlaylist(ctx, owner, playlist, track, numericID)
}

type qqWriteFunc func(context.Context, source.Ref, source.Ref, source.Ref, int64) (bool, error)

var setQQFavorite = func(ctx context.Context, owner, playlist, track source.Ref, id int64, on bool) (bool, error) {
	src, err := source.DefaultRegistry().Lookup(ctx, source.SourceQQMusic)
	if err != nil {
		return false, err
	}
	writer, ok := src.(interface {
		SetFavorite(context.Context, source.Ref, source.Ref, source.Ref, int64, bool) (bool, error)
	})
	if !ok {
		return false, errors.New("当前 QQ 音乐源不支持收藏")
	}
	return writer.SetFavorite(ctx, owner, playlist, track, id, on)
}

func (a *app) addToQQ(pid int64, tr *catalogTrack, favorite bool) {
	if a.qqUser == nil || a.qqUser.Ref.Source != source.SourceQQMusic || !slices.ContainsFunc(a.qqMine, func(pl catalogPlaylist) bool { return pl.ID == pid && (pl.SpecialType == 5) == favorite }) {
		a.toast = "请重新选择 QQ 音乐歌单"
		return
	}
	owner, track := a.qqUser.Ref, tr.Ref
	dest := source.Ref{Source: source.SourceQQMusic, ID: strconv.FormatInt(pid, 10)}
	req := qqPlaylistRequest{owner: owner, dest: dest, track: track, numericID: tr.ID - netease.QQTrackOffset,
		match: matchQQPlaylistTrack, write: addQQPlaylistTrack, active: source.DefaultRegistry().ActiveID}
	key := likeKey{id: tr.ID}
	on := true
	if favorite {
		if a.likePending(key) {
			return
		}
		if song, ok := a.qqHearts[tr.ID]; ok && song.owner == owner {
			// Only undo a confirmed addition, and never re-match to delete.
			req.track, req.numericID, on = song.track, song.id, false
		}
		write := setQQFavorite
		req.write = func(ctx context.Context, owner, dest, track source.Ref, id int64) (bool, error) {
			return write(ctx, owner, dest, track, id, on)
		}
	}
	if req.track.Source == source.SourceQQMusic {
		if req.numericID <= 0 || req.numericID >= netease.QQTrackOffset || req.track.ID == "" {
			a.toast = "QQ 音乐歌曲信息不完整"
			return
		}
	} else {
		req.meta = trackMetadata(tr)
		a.toast = "正在匹配 QQ 音乐中的歌曲版本…"
	}
	if favorite {
		a.likeBegin(key)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		existed, err := req.run(ctx)
		a.post(func() {
			if favorite {
				a.likeEnd(key, err)
			}
			if a.qqUser == nil || a.qqUser.Ref != owner {
				return
			}
			if favorite && err == nil {
				if a.qqHearts == nil {
					a.qqHearts = make(map[int64]qqHeart)
				}
				nativeID := netease.QQTrackOffset + req.numericID
				if on {
					song := qqHeart{owner, req.track, req.numericID}
					a.qqHearts[key.id], a.qqHearts[nativeID] = song, song
				} else {
					for id, song := range a.qqHearts {
						if song.owner == owner && song.track == req.track {
							delete(a.qqHearts, id)
						}
					}
				}
				a.syncThumbBar()
			}
			if req.active() != source.SourceQQMusic {
				return
			}
			switch {
			case errors.Is(err, context.DeadlineExceeded) && req.track.Source != source.SourceQQMusic:
				a.toast = "匹配 QQ 音乐歌曲超时，未添加"
			case errors.Is(err, errQQRecording):
				a.toast = "未能确认 QQ 音乐中的对应版本，未添加"
			case err != nil:
				var failure interface{ PlaylistMessage() string }
				switch {
				case errors.As(err, &failure):
					a.toast = failure.PlaylistMessage()
				case errors.Is(err, context.DeadlineExceeded):
					a.toast = "QQ 音乐请求超时，请刷新歌单确认"
				default:
					a.toast = "无法连接 QQ 音乐歌单，请稍后重试"
				}
			case favorite:
				a.toast = "已收藏到 QQ 音乐「我喜欢」"
				if !on {
					a.toast = "已取消 QQ 音乐收藏"
				}
				a.invalidatePlaylist(dest)
				a.loadQQAccount()
			case existed:
				a.toast = "歌曲已在歌单中"
			default:
				a.toast = "已添加到 QQ 音乐歌单"
				a.invalidatePlaylist(dest)
				a.loadQQAccount()
			}
		})
	}()
}

var errQQRecording = errors.New("no unique QQ recording")

// Snapshot identifiers before leaving the UI thread. Matching never changes
// the playing track or the queue, even if playback advances during lookup.
type qqPlaylistRequest struct {
	owner, dest, track source.Ref
	numericID          int64
	meta               lyricsource.Metadata
	active             func() source.SourceID
	match              func(context.Context, lyricsource.Metadata) (string, int64, error)
	write              qqWriteFunc
}

func (r *qqPlaylistRequest) run(ctx context.Context) (bool, error) {
	if r.track.Source != source.SourceQQMusic {
		lookup, stop := context.WithTimeout(ctx, 6*time.Second)
		mid, id, err := r.match(lookup, r.meta)
		if err == nil {
			err = lookup.Err()
		}
		stop()
		if errors.Is(err, context.DeadlineExceeded) {
			return false, err
		}
		if err != nil || mid == "" || id <= 0 || id >= netease.QQTrackOffset {
			return false, errQQRecording
		}
		r.track = source.Ref{Source: source.SourceQQMusic, ID: mid}
		r.numericID = id
	}
	if ctx.Err() != nil || r.active() != source.SourceQQMusic {
		return false, context.Canceled
	}
	return r.write(ctx, r.owner, r.dest, r.track, r.numericID)
}

func (a *app) invalidatePlaylist(ref source.Ref) {
	delete(a.playlists, ref)
	if a.route.page == pagePlaylist && a.route.ref == ref {
		a.loadPlaylist(ref, false)
	}
}

// A heart remembers the verified target, not just the old queue's song ID.
type qqHeart struct {
	owner, track source.Ref
	id           int64
}

var matchNetPlaylistTrack = (lyricsource.NetEaseProvider{}).MatchRecording

// Resolve a foreign queue entry before using the normal NetEase write paths. The
// callback runs on the UI thread, after checking the account and catalogue.
func (a *app) withNetRecording(tr *catalogTrack, favorite bool, use func(int64)) {
	if a.profile == nil {
		a.openLogin()
		return
	}
	if playlistDestination(tr) != source.SourceNetEase || !needsNetRecording(tr) {
		return
	}
	song, profile, gen := tr.ID, a.profile, a.catalogGen
	if id := a.netRecordings[song]; id > 0 {
		use(id)
		return
	}
	key := likeKey{id: song}
	if favorite {
		if a.likePending(key) {
			return
		}
		a.likeBegin(key)
	}
	m, match := trackMetadata(tr), matchNetPlaylistTrack
	a.toast = "正在匹配网易云音乐中的歌曲版本…"
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		id, err := match(ctx, m)
		if err == nil {
			err = ctx.Err()
		}
		a.post(func() {
			if favorite {
				a.likeEnd(key, err)
			}
			if gen != a.catalogGen || a.profile != profile || !neteaseAccountShown() {
				return
			}
			if err != nil || id <= 0 || id >= netease.QQTrackOffset {
				a.toast = "未能确认网易云音乐中的对应版本，未添加"
				return
			}
			if a.netRecordings == nil {
				a.netRecordings = make(map[int64]int64)
			}
			a.netRecordings[song] = id
			use(id)
		})
	}()
}
