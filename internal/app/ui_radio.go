package app

import (
	"math/rand/v2"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/scene"
)

// Radios play on without end: the personal FM, in one of its modes, as
// "fm:<mode>", and the heart mode of the liked songs, as "heart".

const heartRadio = "heart"

var fmModes = []struct{ mode, label string }{
	{netease.FMDefault, "推荐"},
	{netease.FMFamiliar, "熟悉"},
	{netease.FMExplore, "探索"},
}

func fmRadio(mode string) string { return "fm:" + mode }

// radioLabel names a radio as the listener knows it.
func radioLabel(name string) string {
	if name == heartRadio {
		return "心动模式"
	}
	for _, m := range fmModes {
		if name == fmRadio(m.mode) {
			return "私人 FM · " + m.label
		}
	}
	return "私人 FM"
}

func (a *app) playableTracks(tracks []netease.Track) []netease.Track {
	var out []netease.Track
	for i := range tracks {
		if a.canPlay(&tracks[i]) {
			out = append(out, tracks[i])
		}
	}
	return out
}

// likedPlaylist returns the ID of the listener's liked songs, or 0.
func (a *app) likedPlaylist() int64 {
	for _, pl := range a.mine {
		if pl.SpecialType == 5 {
			return pl.ID
		}
	}
	return 0
}

// radioFeed returns what gives the radio name more tracks: it loads them
// on a goroutine, and gives them to got on the main thread, none if it
// cannot.
func (a *app) radioFeed(name string) func(got func([]netease.Track)) {
	return func(got func([]netease.Track)) {
		var fetch func() ([]netease.Track, error)
		switch {
		case strings.HasPrefix(name, "fm:"):
			mode := strings.TrimPrefix(name, "fm:")
			fetch = func() ([]netease.Track, error) { return netease.PersonalFM(mode) }
		case name == heartRadio:
			// More like the last song queued, from the song it began with.
			q, pid := a.pl.Queue(), a.likedPlaylist()
			if len(q) == 0 || pid == 0 {
				got(nil)
				return
			}
			start, last := q[0].ID, q[len(q)-1].ID
			fetch = func() ([]netease.Track, error) { return netease.HeartMode(last, start, pid) }
		default:
			got(nil)
			return
		}
		go func() {
			// The FM gives a song or three at a time, some of them VIP
			// songs the listener may not play: ask again for those.
			var tracks []netease.Track
			for tries := 0; tries < 3 && len(tracks) == 0; tries++ {
				more, err := fetch()
				if err != nil {
					break
				}
				tracks = a.playableTracks(more)
			}
			a.post(func() { got(tracks) })
		}()
	}
}

// playFM plays the personal FM in the mode chosen, or goes on playing it.
func (a *app) playFM() {
	name := fmRadio(fmModes[a.fmMode].mode)
	if a.pl.Radio() == name {
		if !a.pl.Playing() {
			a.pl.TogglePlay()
		}
		return
	}
	a.radioStarting = name
	feed := a.radioFeed(name)
	feed(func(tracks []netease.Track) {
		if a.radioStarting != name {
			return
		}
		a.radioStarting = ""
		if len(tracks) == 0 {
			a.toast = "私人 FM 暂时无法播放，请稍后再试"
			return
		}
		a.pl.PlayRadio(name, tracks, feed)
	})
}

// exitRadio stops the radio playing, but not the song it plays.
func (a *app) exitRadio() {
	name := a.pl.Radio()
	if name == "" {
		return
	}
	a.pl.EndRadio()
	label := radioLabel(name)
	if name != heartRadio {
		label = "私人 FM"
	}
	a.toast = "已退出" + label
}

// trashFM skips the song playing on the FM, which plays it no more.
func (a *app) trashFM() {
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	id := tr.ID
	a.pl.Next()
	go netease.FMTrash(id)
}

// startHeartMode plays songs like one the listener likes: the one playing,
// if they like it, or else one of their liked songs at random.
func (a *app) startHeartMode() {
	if a.profile == nil {
		a.showMain()
		a.openLogin()
		return
	}
	pid := a.likedPlaylist()
	if pid == 0 {
		a.toast = "喜欢一些歌曲后，即可开启心动模式"
		return
	}
	if a.pl.Radio() == heartRadio {
		a.nowPlaying = true
		return
	}
	var seed *netease.Track
	fromPlaying := false
	if cur := a.pl.Current(); cur != nil && a.liked[cur.ID] {
		s := *cur
		seed, fromPlaying = &s, true
	}
	liked := a.playlists[catalogRef(pid)]
	a.radioStarting = heartRadio
	go func() {
		if seed == nil {
			if liked == nil {
				liked, _ = netease.PlaylistDetail(pid)
			}
			if liked != nil {
				if ok := a.playableTracks(liked.Tracks); len(ok) > 0 {
					seed = &ok[rand.IntN(len(ok))]
				}
			}
		}
		var more []netease.Track
		var err error
		if seed != nil {
			more, err = netease.HeartMode(seed.ID, seed.ID, pid)
		}
		a.post(func() {
			if a.radioStarting != heartRadio {
				return
			}
			a.radioStarting = ""
			if seed == nil || err != nil {
				a.toast = "心动模式暂时无法开启，请稍后再试"
				return
			}
			more = a.playableTracks(more)
			if fromPlaying && a.pl.Current() != nil && a.pl.Current().ID == seed.ID {
				a.pl.RadioFrom(heartRadio, more, a.radioFeed(heartRadio))
				return
			}
			a.pl.PlayRadio(heartRadio, append([]netease.Track{*seed}, more...), a.radioFeed(heartRadio))
		})
	}()
}

// fmScene describes the personal FM's page as the skin draws it.
func (a *app) fmScene(c *ui.Context) scene.FM {
	pl := a.pl
	onFM := strings.HasPrefix(pl.Radio(), "fm:")
	d := scene.FM{
		Title: "私人 FM", Sub: "无尽推荐",
		Active: a.fmMode, Label: "私人 FM · " + fmModes[a.fmMode].label,
		Starting:  a.radioStarting != "" && strings.HasPrefix(a.radioStarting, "fm:"),
		IdleTitle: "听见更多好音乐",
		IdleSub:   "根据你的口味，一首接一首，不停推荐",
		Start:     scene.Action{Kind: scene.StartFM},
	}
	for i, m := range fmModes {
		d.Modes = append(d.Modes, scene.Tab{Label: m.label, Open: scene.Action{Kind: scene.PickFM, Target: scene.Target{Index: i}}})
	}
	if onFM {
		d.Label = radioLabel(pl.Radio())
		if tr := pl.Current(); tr != nil {
			next := scene.Picture{}
			hasNext := false
			nextID := int64(0)
			if order, at := pl.PlayOrder(); at >= 0 && at+1 < len(order) {
				n := pl.Queue()[order[at+1]]
				next = scene.Picture{URL: n.Album.PicURL, PX: 400}
				nextID = n.ID
				hasNext = true
			}
			ft := &scene.FMTrack{
				ID: tr.ID, Title: tr.Name, Artists: sceneLinks(tr, tr.Artists), Album: sceneAlbum(tr),
				Picture: scene.Picture{URL: tr.Album.PicURL, PX: 600},
				Next:    next, NextID: nextID, HasNext: hasNext,
				Liked: a.askLikeOf(tr), Playing: pl.Playing(),
				Loading: pl.Loading(), Err: pl.Err(),
				Toggle:  scene.Action{Kind: scene.TogglePlay},
				NextOne: scene.Action{Kind: scene.Next},
			}
			if a.profile != nil {
				ft.Trash = scene.Action{Kind: scene.TrashFM}
			}
			d.Track = ft
		}
	}
	d.Heart = scene.HeartCard{
		On: pl.Radio() == heartRadio, Enabled: a.profile != nil,
		Starting: a.radioStarting == heartRadio,
		Start:    scene.Action{Kind: scene.HeartRadio},
		Exit:     scene.Action{Kind: scene.ExitRadio},
	}
	return d
}

// fmPage is the personal FM: what it plays, large, over its cover's
// colors, with the FM's own controls, and heart mode below.
func (a *app) fmPage(c *ui.Context) {
	// The mode the FM plays in, if it plays.
	for i, m := range fmModes {
		if a.pl.Radio() == fmRadio(m.mode) {
			a.fmMode = i
		}
	}
	if !phone {
		a.pages().FM(a.pageEnv(c), a.fmScene(c))
		return
	}
	p := a.palette(c)
	top, bottom := a.insets(c)
	ui.Scroll(c.Key("fm")).TrackScroll(&a.pageScroll).Grow(1).Padding(top+a.shell().PageGap, a.pad(), bottom+48, a.pad()).ScrollbarInsets(top, 0, bottom, 0).Children(func() {
		a.startMark(c)
		defer a.endMark(c)
		mode := a.fmMode
		labels := make([]string, len(fmModes))
		for i, m := range fmModes {
			labels[i] = m.label
		}
		pick := func() {
			if a.segmented(c.Key("fm-mode"), &mode, labels...) {
				a.fmMode = mode
				// Playing the FM, it changes to the mode at once.
				if strings.HasPrefix(a.pl.Radio(), "fm:") {
					a.playFM()
				}
			}
		}
		a.fmHeader(c, pick)
		a.fmCard(c)
		a.section(c, "心动模式")
		a.heartCard(c, p)
	})
}

// fmHeader is the page's name and the modes it plays in: beside the name on
// a desktop, under it on a phone.
func (a *app) fmHeader(c *ui.Context, pick func()) {
	if phone {
		a.fmHeaderPhone(c, pick)
		return
	}
	ui.Row(c).AlignItems(ui.End).Children(func() {
		ui.Box(c).Grow(1).Children(func() { a.heading(c, "私人 FM", "无尽推荐") })
		ui.Box(c).Margin(0, 0, 22, 0).Children(pick)
	})
}

// fmHeaderPhone stacks the modes under the name.
func (a *app) fmHeaderPhone(c *ui.Context, pick func()) {
	a.heading(c, "私人 FM", "无尽推荐")
	ui.Row(c).Margin(8, 0, 14, 0).Children(pick)
}

// fmCard shows the song the FM plays, or how to start it.
func (a *app) fmCard(c *ui.Context) {
	pl := a.pl
	onFM := strings.HasPrefix(pl.Radio(), "fm:")
	var tr *netease.Track
	if onFM {
		tr = pl.Current()
	}
	var art *artwork
	if tr != nil {
		art = a.art.get(netease.Sized(tr.Album.PicURL, 600), true)
	}
	if phone {
		// A phone stacks the cover over what the card says, on a wash of
		// the cover's own colors: the wide card does not fit.
		color := ui.Hex("#232328")
		if art != nil && !art.failed {
			color = art.tint.Mix(ui.Hex("#232328"), 0.6)
		}
		card := ui.Box(c.Key("fm-card")).Radius(24).Background(color).TextColor(white).
			Shadow(0, 18, 44, -16, a.palette(c).CardShade)
		card.Children(func() {
			ui.Column(c).Padding(22, 20).Gap(16).AlignItems(ui.Center).Children(func() {
				a.fmCovers(c, tr, 164)
				a.fmInfo(c, pl, tr, onFM)
			})
		})
		return
	}
	card := ui.Box(c.Key("fm-card")).Height(320).Radius(24).Background(ui.Hex("#232328")).TextColor(white).
		Shadow(0, 18, 44, -16, a.palette(c).CardShade)
	in := artIn(card, backdrop(art))
	card.Children(func() {
		if in < 1 {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(24).
				LinearGradient(ui.LinearGradient{Angle: 135, Oklab: true, From: ui.Oklch(0.42, 0.14, 20), To: ui.Oklch(0.3, 0.1, 300)})
		}
		artImage(c, backdrop(art), 24, in)
		ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(24).
			LinearGradient(ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.35), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0.1), At: 1},
			}})
		ui.Row(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Padding(36, 40).Gap(40).AlignItems(ui.Center).Children(func() {
			a.fmCovers(c, tr, 232)
			a.fmInfo(c, pl, tr, onFM)
		})
	})
}

// fmInfo is what the FM card says: how it plays, the song, and the
// controls of it, in a column beside its cover, or under it on a phone.
func (a *app) fmInfo(c *ui.Context, pl *player.Player, tr *netease.Track, onFM bool) {
	col := ui.Column(c).Gap(8)
	if phone {
		col.AlignItems(ui.Center)
	} else {
		col.Grow(1).Shrink(1).MinWidth(0)
	}
	col.Children(func() {
		label := "私人 FM · " + fmModes[a.fmMode].label
		if onFM {
			label = radioLabel(pl.Radio())
		}
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconRadio).Size(14, 14).TextColor(white.Alpha(0.75))
			ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(white.Alpha(0.75))
		})
		if tr == nil {
			ui.Text(c, "听见更多好音乐").FontSize(30).FontWeight(800).LetterSpacing(-0.6)
			ui.Text(c, "根据你的口味，一首接一首，不停推荐").FontSize(13.5).TextColor(white.Alpha(0.75))
			ui.Row(c).Margin(18, 0, 0, 0).Children(func() {
				label := "开始收听"
				if a.radioStarting != "" && strings.HasPrefix(a.radioStarting, "fm:") {
					label = "正在调频…"
				}
				if pillButton(c.Key("start"), iconPlay, label, white, ui.Hex("#1d1d1f")).Clicked() {
					a.playFM()
				}
			})
			return
		}
		ui.Text(c, tr.Name).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
		switch {
		case pl.Loading():
			ui.Text(c, "正在缓冲…").FontSize(14).TextColor(white.Alpha(0.7)).SingleLine()
		case pl.Err() != "":
			ui.Text(c, pl.Err()).FontSize(14).TextColor(white).SingleLine()
		default:
			a.artistLinks(c, tr, white.Alpha(0.7), white, true).FontSize(14).SingleLine()
		}
		ui.Row(c).Gap(14).AlignItems(ui.Center).Margin(20, 0, 0, -8).Children(func() {
			if a.profile != nil {
				if iconButton(c.Key("trash"), iconTrash, 20, white.Alpha(0.8), "不喜欢").Clicked() {
					a.trashFM()
				}
			}
			a.likeHeart(c.Key("like"), tr, 20, white.Alpha(0.8))
			play := ui.ButtonBase(c.Key("play")).Size(56, 56).Center().Radius(999).Background(white).TextColor(ui.Hex("#1d1d1f")).Label("播放/暂停")
			pose := ui.Pose{}
			if play.Pressed() {
				pose.Scale = 0.92
			} else if play.Hovered() {
				pose.Scale = 1.05
			}
			play.AnimatePose(pose, ui.Snappy)
			play.Children(func() { playPause(c, play, pl.Playing(), 22) })
			if play.Clicked() {
				pl.TogglePlay()
			}
			if iconButton(c.Key("next"), iconNext, 20, white.Alpha(0.8), "下一首").Clicked() {
				pl.Next()
			}
		})
	})
}

// fmCovers stacks the cover playing over the next one's, which peeks out
// behind it, tilted, as the FM's own player shows them.
func (a *app) fmCovers(c *ui.Context, tr *netease.Track, size float32) {
	ui.Box(c).Size(size+36, size).Shrink(0).Children(func() {
		var next *netease.Track
		if tr != nil {
			if order, at := a.pl.PlayOrder(); at >= 0 && at+1 < len(order) {
				next = &a.pl.Queue()[order[at+1]]
			}
		}
		if next != nil {
			back := ui.Box(c.Key(next.ID)).Absolute().Top(16).Left(36).Size(size-32, size-32).Radius(14).Opacity(0.55).Background(white.Alpha(0.12)).
				Shadow(0, 10, 24, -8, ui.RGBA(0, 0, 0, 0.4))
			back.AnimatePose(ui.Pose{Rotate: 6, X: 14}, ui.Animation{Spring: ui.SpringOptions{Duration: 500 * time.Millisecond, Bounce: 0.2}})
			back.Children(func() { a.coverFill(c, next.Album.PicURL, 400, 14) })
		}
		front := ui.Box(c.Key("front")).Absolute().Top(0).Left(0).Size(size, size).Radius(16).
			Background(white.Alpha(0.12)).Shadow(0, 20, 44, -10, ui.RGBA(0, 0, 0, 0.55))
		if tr == nil {
			front.Center().Children(func() {
				ui.Icon(c, iconRadio).Size(64, 64).TextColor(white.Alpha(0.85))
			})
			return
		}
		scale := float32(1)
		if !a.pl.Playing() {
			scale = 0.94
		}
		front.AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.25}})
		front.Children(func() {
			ui.Box(c.Key(tr.ID)).Fill().Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.92}}).
				Children(func() { a.coverFill(c, tr.Album.PicURL, 600, 16) })
		})
	})
}

// heartCard starts heart mode: songs like those the listener likes.
func (a *app) heartCard(c *ui.Context, p skin.Tokens) {
	on := a.pl.Radio() == heartRadio
	icon := func(c *ui.Context, size float32) {
		ui.Box(c).Size(size, size).Radius(16).Center().Shrink(0).
			LinearGradient(ui.LinearGradient{Angle: 135, Oklab: true, From: ui.Oklch(0.72, 0.17, 10), To: ui.Oklch(0.58, 0.22, 350)}).
			TextColor(white).Children(func() { ui.Icon(c, iconHeartFill).Size(size*0.46, size*0.46) })
	}
	words := func(c *ui.Context) {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(4).Children(func() {
			ui.Text(c, "从你喜欢的音乐出发").FontSize(15).FontWeight(700)
			ui.Text(c, "根据你红心过的歌曲，智能推荐风格相似的音乐，与你的喜欢穿插播放").FontSize(12.5).TextColor(p.Muted)
		})
	}
	buttons := func(c *ui.Context) {
		if on {
			if pillButton(c.Key("exit-heart"), iconX, "退出心动模式", p.Press.Over(p.BG), p.Text).Clicked() {
				a.exitRadio()
			}
		}
		label := "开启心动模式"
		switch {
		case a.profile == nil:
			label = "登录后开启"
		case on:
			label = "正在播放"
		case a.radioStarting == heartRadio:
			label = "正在开启…"
		}
		if pillButton(c.Key("heart"), iconHeartFill, label, p.Accent, p.OnAccent).Clicked() {
			a.startHeartMode()
		}
	}
	if phone {
		// A phone stacks the buttons under what the card says.
		ui.Column(c).Padding(18, 18).Gap(14).Radius(18).Background(p.Hover).Children(func() {
			ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
				icon(c, 48)
				words(c)
			})
			ui.Row(c).Gap(10).Children(func() { buttons(c) })
		})
		return
	}
	ui.Row(c).Padding(22, 26).Gap(20).Radius(18).AlignItems(ui.Center).Background(p.Hover).Children(func() {
		icon(c, 56)
		words(c)
		buttons(c)
	})
}
