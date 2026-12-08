package app

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/skin"
)

// Keep playback beside the track section title; secondary actions do not wrap the header.
func (a *app) phoneTrackHeading(c *ui.Context, title string, tracks []netease.Track, items func(*ui.Menu)) {
	d := skin.TrackHeading{Title: title, Count: len(tracks), Menu: items, Play: func() { a.playCollection(tracks, false) }}
	a.styleOf().TrackHeading(a.env(c), d)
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
	p, tr := a.palette(c), &tracks[i]
	bg := ui.Transparent
	fg := p.Text
	if playing {
		bg = p.Accent.Alpha(.09)
		fg = a.selectedText(c)
	}
	menu := a.collectionItems(tr, pid)
	ui.Row(c).FillWidth().Height(65).PaddingX(12).AlignItems(ui.Center).Gap(6).Background(bg).Children(func() {
		song := ui.ButtonBase(c.Key("song")).Label(tr.Name).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(11).ContextMenu(menu).OnClick(func() {
			if a.canPlay(tr) || a.route.page == pageLocal {
				a.playLibraryRow(tracks, i)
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
