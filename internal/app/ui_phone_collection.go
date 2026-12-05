package app

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
)

// One compact header keeps playlist, artist and album information at the same scale.
// Only plain state is retained; no element or context survives a build.
type phoneCollection struct {
	kind, title, cover, description string
	artist                          bool
	metadata                        func(*ui.Context)
}

func (a *app) collectionHeaderPhone(c *ui.Context, h phoneCollection) {
	p := a.pal
	ui.Column(c).FillWidth().Padding(20, 16, 16, 16).Gap(13).Children(func() {
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
			size, radius := float32(76), float32(9)
			if h.artist {
				size, radius = 68, 34
			}
			a.cover(c, h.cover, 240, size, radius).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, h.kind).FontSize(9).FontWeight(650).LetterSpacing(2).TextColor(p.Muted)
				ui.Text(c, h.title).FontSize(23).FontWeight(750).LineHeight(1.08).MaxLines(3)
				if h.metadata != nil {
					h.metadata(c)
				}
			})
		})
		if h.description != "" {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
				text := ui.Text(c, h.description).FontSize(12).LineHeight(1.6).TextColor(p.Muted).Grow(1).MinWidth(0)
				if !a.collectionExpanded {
					text.MaxLines(2)
				}
				label := "展开"
				if a.collectionExpanded {
					label = "收起"
				}
				ui.ButtonBase(c.Key("description-expand")).Label("展开或收起简介").Checked(a.collectionExpanded).Padding(4).Shrink(0).
					OnClick(func() { a.collectionExpanded = !a.collectionExpanded }).Children(func() { ui.Text(c, label).FontSize(11).TextColor(a.selectedText()) })
			})
		}
	})
}

// Keep playback beside the track section title; secondary actions do not wrap the header.
func (a *app) phoneTrackHeading(c *ui.Context, title string, tracks []netease.Track, items func(*ui.Menu)) {
	p := a.pal
	ui.Row(c).FillWidth().Padding(8, 16, 13, 16).Gap(7).AlignItems(ui.Center).Children(func() {
		a.phoneSectionTitle(c, title)
		ui.Textf(c, "%d", len(tracks)).FontSize(12).TextColor(p.Muted)
		ui.Spacer(c)
		if items != nil {
			iconButton(c.Key("more"), iconMore, 18, p.Muted, "更多").Menu(items)
		}
		ui.ButtonBase(c.Key("play")).Label("播放").Disabled(len(tracks) == 0).Height(40).PaddingX(16).Radius(22).Background(p.Accent).TextColor(p.OnAccent).AlignItems(ui.Center).Gap(6).OnClick(func() { a.playCollection(tracks, false) }).Children(func() {
			ui.Icon(c, iconPlay).Size(15, 15)
			ui.Text(c, "播放").FontSize(12).FontWeight(650)
		})
	})
}

func (a *app) playCollection(tracks []netease.Track, shuffle bool) {
	if len(tracks) == 0 {
		return
	}
	if a.pl.Shuffle() != shuffle {
		a.pl.ToggleShuffle()
	}
	a.playQueue(tracks)
}

// Use the same 43 DIP cover row on playlists, artists and albums.
func (a *app) phoneCollectionSong(c *ui.Context, tracks []netease.Track, i int, pid int64, playing bool) {
	p, tr := a.pal, &tracks[i]
	bg := ui.Transparent
	fg := p.Text
	if playing {
		bg = p.Accent.Alpha(.09)
		fg = a.selectedText()
	}
	menu := a.songItems(tr, pid)
	ui.Row(c).FillWidth().Height(65).PaddingX(12).AlignItems(ui.Center).Gap(6).Background(bg).Children(func() {
		song := ui.ButtonBase(c.Key("song")).Label(tr.Name).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(11).ContextMenu(menu).OnClick(func() {
			if a.canPlay(tr) {
				a.pl.PlayQueueTrack(tracks, i)
			}
		})
		if !a.canPlay(tr) {
			song.Opacity(.42)
		}
		song.Children(func() {
			a.cover(c, tr.Album.PicURL, 96, 43, 5).Shrink(0)
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, tr.Name).FontSize(14).FontWeight(600).TextColor(fg).SingleLine()
				a.artistLinks(c, tr, p.Muted, p.Text).FontSize(10.5).SingleLine()
			})
			ui.Text(c, clock(tr.Length())).FontSize(10).PaddingX(2).TextColor(p.Muted).Shrink(0)
		})
		iconButton(c.Key("more"), iconMore, 18, p.Muted, "更多："+tr.Name).Menu(menu)
	})
}
