package app

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/bilibili"
	"strings"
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

// toggleLike likes a song or an episode, or unlikes it, at once in the app
// and then with NetEase, which may refuse: the heart goes back then. Signed
// out, it asks the listener to sign in.
func (a *app) toggleLike(tr *netease.Track) {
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
					ref := catalogRef(pl.ID)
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
	if tr.Ref.Source == source.SourceQQMusic {
		return scene.Like{}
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
