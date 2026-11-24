package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"
)

func (a *demo) sheets(c *ui.Context, bottom float32) {
	// Sheet sets its resting offset after building Draggable. Give it the next
	// build even with reduced motion and an otherwise idle browser underneath.
	state := [2]bool{a.queueOpen, a.playlistsOpen}
	if state != a.sheetState {
		a.sheetState, a.sheetWarmup = state, 2
	}
	if a.sheetWarmup > 0 {
		a.sheetWarmup--
		c.AnimationFrame()
	}
	bg := ui.Hex("#1c1e22")
	mobile.Sheet(c, &a.queueOpen, mobile.SheetOptions{Detents: []float32{.76, .94}, Background: &bg, Label: "播放队列"}, func() {
		ui.Column(c).Fill().Padding(0, 0, 8, 0).TextColor(white).Children(func() {
			ui.Row(c).FillWidth().Padding(4, 16, 14, 20).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).Gap(6).Children(func() {
					ui.Text(c, "播放队列").FontSize(22).FontWeight(700)
					ui.Text(c, fmt.Sprintf("%s · %d 首歌曲", a.mode.String(), a.queueSize())).FontSize(12).TextColor(secondary)
				})
				iconButton(c.Key("queue-close"), "关闭播放队列", iconClose, 20, secondary).OnClick(func() { a.queueOpen = false })
			})
			ui.Scroll(c.Key("queue-list")).Grow(1).FillWidth().MinHeight(0).TrackScroll(&a.queueScroll).Scrollbars(false).Children(func() {
				ui.Column(c).FillWidth().PaddingX(8).Children(func() {
					for i := 0; i < a.queueSize(); i++ {
						title, artist, art := "", "", a.forestArt
						if a.collectionPlaying {
							songs := artistSongs
							if a.collectionAlbum {
								songs = albumSongs
							}
							title, artist = songs[i].title, songs[i].artist
						} else {
							title, artist, art = a.tracks[i].title, a.tracks[i].artist, a.tracks[i].cover
						}
						selected := i == a.queueIndex()
						color, bg := white.Alpha(.92), ui.Color{}
						if selected {
							color, bg = coral, white.Alpha(.055)
						}
						ui.ButtonBase(c.Key(i)).Label("队列播放 " + title).Checked(selected).FillWidth().Height(68).PaddingX(10).Radius(10).Background(bg).AlignItems(ui.Center).Gap(12).OnClick(func() {
							a.history = append(a.history, a.queueIndex())
							a.selectQueue(i, c.Now())
						}).Children(func() {
							ui.Image(c, art).Size(44, 44).Radius(6).Shrink(0)
							ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
								ui.Text(c, title).FontSize(14).FontWeight(600).SingleLine().TextColor(color)
								ui.Text(c, artist).FontSize(11).SingleLine().TextColor(secondary)
							})
							if selected {
								icon := iconPause
								if !a.playing {
									icon = iconPlay
								}
								ui.Icon(c, icon).Size(18, 18).TextColor(coral)
							}
						})
					}
				})
			})
		})
	})
	mobile.Sheet(c, &a.playlistsOpen, mobile.SheetOptions{Detents: []float32{.64, .9}, Background: &bg, Label: "添加到歌单"}, func() {
		ui.Column(c).Fill().Padding(0, 0, 8, 0).TextColor(white).Children(func() {
			ui.Row(c).FillWidth().Padding(4, 16, 14, 20).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(7).Children(func() {
					ui.Text(c, "添加到歌单").FontSize(22).FontWeight(700)
					ui.Text(c, a.current().title).FontSize(12).SingleLine().TextColor(secondary)
				})
				iconButton(c.Key("playlist-close"), "完成歌单选择", iconCheck, 24, coral).OnClick(func() { a.playlistsOpen = false })
			})
			ui.Scroll(c.Key("playlist-list")).Grow(1).FillWidth().MinHeight(0).TrackScroll(&a.playlistScroll).Scrollbars(false).Children(func() {
				ui.Column(c).FillWidth().PaddingX(12).Children(func() {
					for i, p := range []struct {
						name, subtitle string
						art            *ui.Bitmap
					}{
						{"已赞的歌曲", "珍藏每一次心动", a.tracks[0].cover},
						{"夜间漫游", "32 首歌曲", a.tracks[1].cover},
						{"林间来信", "18 首歌曲", a.forestArt},
						{"日常循环", "46 首歌曲", a.portraitArt},
					} {
						selected := a.saved[a.trackKey()][i]
						ui.ButtonBase(c.Key(i)).Label("歌单 " + p.name).Checked(selected).FillWidth().Height(76).PaddingX(8).Gap(13).AlignItems(ui.Center).OnClick(func() { a.toggleSaved(i) }).Children(func() {
							if i == 0 {
								ui.Box(c).Size(48, 48).Radius(7).Background(ui.Hex("#7863c7")).Center().Children(func() { ui.Icon(c, iconHeart).Size(23, 23).TextColor(white) })
							} else {
								ui.Image(c, p.art).Size(48, 48).Radius(7).Shrink(0)
							}
							ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
								ui.Text(c, p.name).FontSize(16).FontWeight(600)
								sub := p.subtitle
								if selected {
									sub = "已添加"
								}
								ui.Text(c, sub).FontSize(11).TextColor(secondary)
							})
							icon, color := iconPlus, secondary
							if selected {
								icon, color = iconCheck, coral
							}
							ui.Icon(c, icon).Size(23, 23).TextColor(color)
						})
					}
				})
			})
		})
	})
}
