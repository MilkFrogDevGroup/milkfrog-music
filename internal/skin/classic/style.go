// Package classic is the app's own drawing: the one every skin starts
// from, and what the app shows without another.
package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// Default is the style the app draws by itself.
func Default() skin.Style {
	return skin.Style{SearchField: searchField, NavItem: navItem, Heading: heading, Section: section, PlayButton: playButton, PlaylistCard: card, ChartCard: chartCard, TrackRow: trackRow, Like: likeHeart, Collection: collection, TrackHeading: trackHeading,
		Segmented: segmented, ArtistCard: artistCard, AlbumCard: albumCard, Menu: menu,
		UserRow: userRow, PodcastRow: podcastRow, PodcastHeader: podcastHead, Program: programRow, UserHeader: userHead,
		MineRow: mineRow, PlaylistRow: playlistRow,
		SettingsBody: settingsBody, SettingsGroup: settingsGroup, SettingsRow: settingsRow, SettingsLink: settingsLink, PlayerBar: playerBar, NowPlaying: nowPlaying, Queue: queuePane, Lyrics: lyricsPane, Stage: stagePane, Wall: wallPane, Empty: empty, PhoneSheet: phoneSheet,
		Dialog: dialog, Popover: popover, Toast: toast,
		Scrubber: scrubber, PlayerVolume: playerVolume, NowPlayingVolume: nowPlayingVolume}
}

// section names a run of a page: plain type on the desktop, a note in a
// capsule on a phone, where the mark is what tells the runs apart.
func section(e *skin.Env, s skin.Section) ui.Element {
	if e.Platform == skin.Phone {
		row := ui.Row(e.Context).AlignItems(ui.Center).Gap(7)
		row.Children(func() {
			ui.Box(e.Context).Size(21, 14).Radius(7).Shrink(0).Background(e.Tokens.Accent).Center().Children(func() {
				ui.Icon(e.Context, e.Icon(skin.IconNote)).Size(12, 12).TextColor(e.Tokens.OnAccent)
			})
			ui.Text(e.Context, s.Title).FontSize(19).FontWeight(700)
		})
		return row
	}
	return ui.Text(e.Context, s.Title).FontSize(s.Size).FontWeight(700).LetterSpacing(-0.3)
}

// playButton is the transport's play control: the platform's own round
// button on the desktop, the accent's disc on a phone.
func playButton(e *skin.Env, p skin.PlayButton) ui.Element {
	if e.Platform == skin.Phone {
		b := ui.ButtonBase(e.Context).Size(p.Box, p.Box).Shrink(0).Center().Label("播放/暂停").FocusRing(false)
		b.Children(func() {
			icon := e.Icon(skin.IconPlay)
			if p.Playing {
				icon = e.Icon(skin.IconPause)
			}
			ui.Box(e.Context).Size(p.Box-2, p.Box-2).Radius(p.Box / 2).Background(e.Tokens.Accent).Center().Children(func() {
				ui.Icon(e.Context, icon).Size(p.Box/2-1, p.Box/2-1).TextColor(e.Tokens.OnAccent)
			})
		})
		return b
	}
	b := ui.ButtonBase(e.Context).Size(p.Box, p.Box).Center().Radius(999).Label("播放/暂停").TextColor(p.Color)
	bg := ui.Transparent
	if b.Hovered() {
		bg = ui.RGBA(128, 128, 128, 0.14)
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { e.PlayIcon(e.Context, b, p.Playing, p.Icon) })
	return b
}
