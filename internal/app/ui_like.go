package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/bilibili"
)

// likes are the songs and episodes the listener likes, which hearts show
// filled.

// These like or unlike a song or an episode with NetEase, and ask which
// episodes the listener likes; tests replace them.
var (
	likeSong      = netease.Like
	likeProgram   = netease.LikeProgram
	programsLiked = netease.ProgramsLiked
)

// loadLiked loads the listener's liked songs.
func (a *app) loadLiked(uid int64) {
	go func() {
		ids, err := netease.LikedIDs(uid)
		a.post(func() {
			if err != nil || a.profile == nil || a.profile.UserID != uid {
				return
			}
			a.liked = make(map[int64]bool, len(ids))
			for _, id := range ids {
				a.liked[id] = true
			}
			a.syncThumbBar()
		})
	}()
}

// Never fall back to a write on the original account when a target is
// signed in but the recording lacks usable tags. Without a public account,
// retain the native private-library and video hearts.
func (a *app) heartDestination(tr *netease.Track) source.SourceID {
	dest := playlistDestination(tr)
	if dest == "" && a.profile == nil && neteaseAccountShown() && (tr.Ref.Source.Private() || tr.Ref.Source == source.SourceBilibili) {
		return tr.Ref.Source
	}
	if dest == source.SourceLocal {
		if !needsNetRecording(tr) {
			return source.SourceNetEase
		}
		return ""
	}
	return dest
}

// A restored recording follows the active account without changing playback.
func (a *app) toggleLike(tr *netease.Track) {
	dest := a.heartDestination(tr)
	if dest == source.SourceQQMusic {
		if a.qqUser == nil && !a.qqAccountLoading && a.qqAccountErr == "" {
			a.openQQLogin()
			return
		}
		for _, pl := range a.qqMine {
			if pl.SpecialType == 5 {
				a.addToQQ(pl.ID, tr, true)
				return
			}
		}
		if !a.qqAccountLoading {
			a.loadQQAccount()
		}
		a.toast = "正在加载 QQ 音乐「我喜欢」，请稍后再试"
		return
	}
	if dest == source.SourceNetEase && needsNetRecording(tr) {
		if !neteaseAccountShown() {
			return
		}
		on := !a.isLiked(tr)
		a.withNetRecording(tr, true, func(id int64) {
			// An unlit, unmatched heart is an add request, never an implicit removal.
			if a.likePending(likeKey{id: id}) {
				return
			}
			if a.liked[id] != on {
				a.toggleLikeID(id, false)
				a.toast = "已添加到网易云音乐「我喜欢」"
				if !on {
					a.toast = "已取消网易云音乐收藏"
				}
			} else if on {
				a.toast = "歌曲已在我喜欢的音乐中"
			}
		})
		return
	}
	if dest == "" {
		a.toast = "当前歌曲缺少匹配信息，未收藏"
		return
	}
	if tr.Ref.Source == source.SourceBilibili {
		a.toggleBiliLike(tr.Ref, !a.isLiked(tr))
		return
	}
	if tr.Ref.Source.Private() {
		a.privateToggle(tr.Ref, "id", !a.isLiked(tr))
		return
	}
	if isEpisode(tr) {
		a.toggleLikeID(programIDOf(tr), true)
		return
	}
	a.toggleLikeID(tr.CatalogID(), false)
}

// likeKey names one song or episode a like is about: a program's like is
// about the episode, not the audio it plays.
type likeKey struct {
	id      int64
	program bool
}

// likeBegin says a like or unlike of key is on its way.
func (a *app) likeBegin(key likeKey) {
	if a.liking == nil {
		a.liking = map[likeKey]int{}
	}
	a.liking[key]++
	delete(a.likeErrs, key)
	a.redraw()
}

// likeEnd takes back likeBegin's word, and keeps what went wrong.
func (a *app) likeEnd(key likeKey, err error) {
	if n := a.liking[key]; n > 1 {
		a.liking[key] = n - 1
	} else {
		delete(a.liking, key)
	}
	if err != nil {
		if a.likeErrs == nil {
			a.likeErrs = map[likeKey]string{}
		}
		a.likeErrs[key] = "操作失败，请稍后再试"
	} else {
		delete(a.likeErrs, key)
	}
}

// likePending reports whether a like or unlike of key is still on its way.
func (a *app) likePending(key likeKey) bool { return a.liking[key] > 0 }

// toggleLikeID likes one song or episode, knowing which id it is.
func (a *app) toggleLikeID(id int64, program bool) {
	if id >= 1<<61 {
		if ref := catalogRef(id); ref.Source == source.SourceBilibili {
			a.toggleBiliLike(ref, !a.bili.liked[strings.Split(ref.ID, ":")[0]])
		} else if ref.Source.Private() {
			a.privateToggle(ref, "id", !a.privateStarred(privateStarKey{ref, "id"}))
		}
		return
	}
	if id >= netease.QQTrackOffset || source.DefaultRegistry().ActiveID() == source.SourceQQMusic {
		return
	}
	if id <= 0 {
		a.toast = "未匹配到网易云歌曲"
		return
	}
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	key := likeKey{id, program}
	a.likeBegin(key)
	if program {
		a.toggleProgramLike(id, key)
		return
	}
	if a.liked == nil {
		a.liked = map[int64]bool{}
	}
	like := !a.liked[id]
	a.setLiked(id, like)
	go func() {
		err := likeSong(id, like)
		a.post(func() {
			a.likeEnd(key, err)
			if err != nil {
				a.setLiked(id, !like)
				a.toast = "操作失败，请稍后再试"
				return
			}
			// The liked songs' playlist changed: load it anew when shown.
			for _, pl := range a.mine {
				if pl.SpecialType == 5 {
					ref := netPlaylistRef(pl.ID)
					delete(a.playlists, ref)
					if a.route.page == pagePlaylist && a.route.ref == ref {
						a.loadPlaylist(ref, false)
					}
				}
			}
		})
	}()
}

func (a *app) toggleProgramLike(id int64, key likeKey) {
	like := !a.likedPrograms[id]
	a.setProgramLiked(id, like)
	go func() {
		err := likeProgram(id, like)
		a.post(func() {
			a.likeEnd(key, err)
			if err != nil {
				a.setProgramLiked(id, !like)
				a.toast = "操作失败，请稍后再试"
			}
		})
	}()
}

// isLiked reports whether the listener likes tr, a song or an episode.
func (a *app) isLiked(tr *netease.Track) bool {
	dest := a.heartDestination(tr)
	if dest == source.SourceQQMusic {
		h, ok := a.qqHearts[tr.ID]
		return ok && a.qqUser != nil && a.qqUser.Ref == h.owner
	}
	if dest == source.SourceNetEase && needsNetRecording(tr) {
		id := a.netRecordings[tr.ID]
		return id > 0 && neteaseAccountShown() && a.liked[id]
	}
	if dest == "" {
		return false
	}
	if tr.Ref.Source == source.SourceBilibili {
		a.ensureBiliLike(tr.Ref)
		bv, _, _ := strings.Cut(tr.Ref.ID, ":")
		return a.bili.liked[bv]
	}
	if tr.Ref.Source.Private() {
		return a.privateStarred(privateStarKey{tr.Ref, "id"})
	}
	if isEpisode(tr) {
		return a.likedPrograms[programIDOf(tr)]
	}
	return a.liked[tr.CatalogID()]
}

// likeCurrent likes the song or episode playing, or unlikes it, from the
// keyboard (⌘D), which shows no heart: a toast says which it did.
func (a *app) likeCurrent() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	a.toggleLike(tr)
	if a.heartDestination(tr) != source.SourceNetEase || needsNetRecording(tr) {
		return
	}
	if tr.ID < 0 && tr.CatalogID() == 0 {
		return
	}
	switch {
	case a.profile == nil:
		return // asked to sign in
	case !a.isLiked(tr):
		a.toast = "已取消喜欢"
	case isEpisode(tr):
		a.toast = "已喜欢这期节目"
	default:
		a.toast = "已添加到我喜欢的音乐"
	}
}

func (a *app) setLiked(id int64, like bool) {
	if like {
		a.liked[id] = true
	} else {
		delete(a.liked, id)
	}
	a.syncThumbBar()
}

// setProgramLiked says the listener likes an episode, or doesn't, over
// what NetEase may still answer of it.
func (a *app) setProgramLiked(id int64, like bool) {
	if a.likedPrograms == nil {
		a.likedPrograms = map[int64]bool{}
	}
	a.likedPrograms[id] = like
	delete(a.askedPrograms, id)
	a.syncThumbBar()
}

// askProgramLikes asks NetEase whether the listener likes the episodes
// ids, those not asked about yet: NetEase lists no episodes they like.
// An episode it doesn't answer of shows not liked, and isn't asked again.
func (a *app) askProgramLikes(ids []int64) {
	if a.profile == nil {
		return
	}
	var ask []int64
	for _, id := range ids {
		if _, known := a.likedPrograms[id]; !known && !a.askedPrograms[id] {
			ask = append(ask, id)
		}
	}
	if len(ask) == 0 {
		return
	}
	if a.askedPrograms == nil {
		a.askedPrograms = map[int64]bool{}
	}
	for _, id := range ask {
		a.askedPrograms[id] = true
	}
	uid := a.profile.UserID
	go func() {
		liked, _ := programsLiked(ask)
		a.post(func() { a.programLikesAnswered(uid, ask, liked) })
	}()
}

// programLikesAnswered takes NetEase's answer of whether uid likes the
// episodes asked about.
func (a *app) programLikesAnswered(uid int64, asked []int64, liked map[int64]bool) {
	if a.profile == nil || a.profile.UserID != uid {
		return
	}
	for _, id := range asked {
		// A heart clicked meanwhile knows better.
		if a.askedPrograms[id] {
			a.setProgramLiked(id, liked[id])
		}
	}
}

// likeOf is the heart of tr as a scene: whether it is filled, whether the
// listener may change it, and the command a press sends.
func (a *app) likeOf(tr *netease.Track) scene.Like {
	dest := a.heartDestination(tr)
	if dest == "" {
		return scene.Like{}
	}
	if dest == source.SourceQQMusic || dest == source.SourceNetEase && needsNetRecording(tr) {
		key := likeKey{id: tr.ID}
		if dest == source.SourceNetEase && a.netRecordings[tr.ID] > 0 {
			key.id = a.netRecordings[tr.ID]
		}
		return scene.Like{
			On:      a.isLiked(tr),
			Enabled: dest == source.SourceQQMusic && a.qqUser != nil || dest == source.SourceNetEase && a.profile != nil,
			Toggle: scene.Command{
				Action:  scene.Action{Kind: scene.ToggleLike, Target: scene.Target{Song: tr.ID, Query: string(dest)}},
				Pending: a.likePending(key),
				Error:   a.likeErrs[key],
			},
		}
	}
	if tr.Ref.Source == source.SourceBilibili {
		a.ensureBiliLike(tr.Ref)
		id := tr.ID
		return scene.Like{On: a.isLiked(tr), Enabled: bilibili.Default.HasSession(), Toggle: scene.Command{Action: scene.Action{Kind: scene.ToggleLike, Target: scene.Target{ID: id}}, Pending: a.bili.likedLoading[strings.Split(tr.Ref.ID, ":")[0]]}}
	}
	program := isEpisode(tr)
	id := tr.CatalogID()
	if tr.Ref.Source.Private() {
		id = tr.ID
	}
	if program {
		id = programIDOf(tr)
	}
	key := likeKey{id, program}
	return scene.Like{
		On:      a.isLiked(tr),
		Enabled: tr.Ref.Source.Private() || a.profile != nil && id > 0,
		Toggle: scene.Command{
			Action: scene.Action{
				Kind:   scene.ToggleLike,
				Target: scene.Target{ID: id, Program: program},
			},
			Pending: a.likePending(key),
			Error:   a.likeErrs[key],
		},
	}
}

// askLikeOf is likeOf, asking NetEase first whether it likes an episode.
func (a *app) askLikeOf(tr *netease.Track) scene.Like {
	if isEpisode(tr) {
		a.askProgramLikes([]int64{programIDOf(tr)})
	}
	return a.likeOf(tr)
}

// skinLike turns a scene's like into the style's.
func skinLike(l scene.Like) skin.Like {
	return skin.Like{On: l.On, Enabled: l.Enabled, Toggle: l.Toggle}
}

// likeHeart draws the heart of tr where a page the app still builds needs
// one, through the chosen skin like every other style part.
func (a *app) likeHeart(c *ui.Context, tr *netease.Track, size float32, color ui.Color) ui.Element {
	l := skinLike(a.askLikeOf(tr))
	l.Size, l.Color = size, color
	return a.styleOf().Like(a.env(c), l)
}
