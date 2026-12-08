package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

// userDetail and userPlaylists load a user and their playlists from
// NetEase, and followedArtists and subscribedPodcasts what the listener
// follows; tests replace them.
var (
	userDetail         = netease.UserDetail
	userPlaylists      = netease.UserPlaylists
	followedArtists    = netease.FollowedArtists
	subscribedPodcasts = netease.SubscribedPodcasts
)

// userData is what the app has of a user: who they are, and the playlists
// they made that anyone may see. Of the listener's own page, it has the
// artists they follow and the podcasts they subscribe to too, which
// NetEase shows no one else.
type userData struct {
	user      *netease.User
	playlists []netease.Playlist
	loading   int // how many of the two are on their way
	err       string

	artists       []netease.ArtistProfile
	podcasts      []netease.Podcast
	artistsShown  bool // whether artists has loaded once
	podcastsShown bool
	subsLoading   int
}

func (a *app) loadUser(ref source.Ref) {
	d := a.users[ref]
	if d == nil {
		d = &userData{}
		a.users[ref] = d
	}
	id, _ := legacyID(ref)
	if a.profile != nil && a.profile.UserID == id {
		a.loadSubscriptions(d)
	}
	if d.user != nil || d.loading > 0 {
		return
	}
	d.loading, d.err = 2, ""
	go func() {
		u, err := userDetail(id)
		a.post(func() {
			d.loading--
			if err != nil {
				d.err = "用户加载失败"
				return
			}
			d.user = u
		})
	}()
	go func() {
		made, _, err := userPlaylists(id)
		a.post(func() {
			d.loading--
			if err == nil {
				d.playlists = publicPlaylists(made, id)
			}
		})
	}()
}

// loadSubscriptions loads the artists the listener follows and the
// podcasts they subscribe to, each time their page shows: they follow and
// subscribe on other pages, and these keep up. What they had shows while
// the lists are on their way.
func (a *app) loadSubscriptions(d *userData) {
	if d.subsLoading > 0 {
		return
	}
	d.subsLoading = 2
	go func() {
		ars, err := followedArtists()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.artists, d.artistsShown = ars, true
			}
		})
	}()
	go func() {
		pods, err := subscribedPodcasts()
		a.post(func() {
			d.subsLoading--
			if err == nil {
				d.podcasts, d.podcastsShown = pods, true
			}
		})
	}()
}

// publicPlaylists are the playlists of lists a user made that anyone may
// see: their own, as made lists those they saved too, but not their
// private ones.
func publicPlaylists(lists []netease.Playlist, uid int64) []netease.Playlist {
	var out []netease.Playlist
	for _, pl := range lists {
		if pl.Creator.UserID == uid && pl.Privacy != 10 {
			out = append(out, pl)
		}
	}
	return out
}

func (a *app) userPage(c *ui.Context) {
	ref := a.route.ref
	d := a.users[ref]
	if d == nil {
		d = &userData{}
	}
	if d.user == nil {
		if d.loading == 0 {
			a.centered(c, d.err, func() { a.loadUser(ref) })
			return
		}
		s := a.pageShimmer(c)
		a.scrollPage(c, func() {
			a.playlistHeaderSkeleton(c, s)
			a.playlistCardsSkeleton(c, s, a.columns(c, 168), 168, false)
		})
		return
	}
	e := a.pageEnv(c)
	e.SkeletonCards = func(c *ui.Context) {
		a.playlistCardsSkeleton(c, a.pageShimmer(c), a.columns(c, 168), 168, false)
	}
	a.pages().User(e, a.userScene(ref))
}

// userScene describes a user's page: who they are, the playlists they made,
// and, on the listener's own page, the podcasts they subscribe to and the
// artists they follow.
func (a *app) userScene(ref source.Ref) scene.User {
	d := a.users[ref]
	uid, _ := legacyID(ref)
	out := scene.User{}
	if d == nil || d.user == nil {
		return out
	}
	u := d.user
	out.Header = scene.UserHeader{
		Kind:    "用户",
		Title:   u.Nickname,
		Picture: scene.Picture{URL: u.AvatarURL, PX: 600},
		Meta:    fmt.Sprintf("%s 关注 · %s 粉丝", count(u.Follows), count(u.Followeds)),
		Desc:    u.Signature,
	}
	out.PlaylistsLoading = d.loading > 0
	out.Playlists = playlistCards(d.playlists)
	if a.profile == nil || a.profile.UserID != uid {
		return out
	}
	out.PodcastsShown = d.podcastsShown
	out.Podcasts = make([]scene.PodcastRow, len(d.podcasts))
	for i := range d.podcasts {
		pod := &d.podcasts[i]
		meta := []string{fmt.Sprintf("%d 期", pod.ProgramCount)}
		if pod.DJ.Nickname != "" {
			meta = append([]string{pod.DJ.Nickname}, meta...)
		}
		out.Podcasts[i] = scene.PodcastRow{
			Key:     pod.ID,
			Name:    pod.Name,
			Meta:    strings.Join(meta, " · "),
			Desc:    pod.Description,
			Picture: scene.Picture{URL: pod.PicURL, PX: 160},
			Open:    scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PagePodcast, ID: pod.ID}},
		}
	}
	out.ArtistsShown = d.artistsShown
	out.Artists = make([]scene.ArtistCard, len(d.artists))
	for i := range d.artists {
		ar := &d.artists[i]
		photo := ar.Avatar
		if photo == "" {
			photo = ar.PicURL
		}
		out.Artists[i] = scene.ArtistCard{
			Key:     ar.ID,
			Name:    ar.Name,
			Picture: scene.Picture{URL: photo, PX: 400},
			Open:    scene.Action{Kind: scene.Open, Target: scene.Target{Page: scene.PageArtist, ID: ar.ID}},
		}
	}
	return out
}

// userRow is a user in a list, opening their page.
func (a *app) userRow(c *ui.Context, u *netease.User) {
	d := skin.UserRow{Name: u.Nickname, Signature: u.Signature, Cover: skin.Cover{URL: u.AvatarURL, PX: 120}}
	if a.styleOf().UserRow(a.env(c), d).Clicked() {
		a.open(route{page: pageUser, ref: catalogRef(u.UserID)})
	}
}
