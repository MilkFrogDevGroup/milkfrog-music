package app

import (
	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/netease"
)

// A yellow oval and two dots are enough to suggest the character off the playback controls.
var milkMark = ui.MustParseSVG([]byte(`<svg viewBox="0 0 124 84">
<ellipse cx="62" cy="42" rx="62" ry="42" fill="#ffce49"/>
<circle cx="50" cy="42" r="4.5" fill="#353017"/><circle cx="74" cy="42" r="4.5" fill="#353017"/>
</svg>`))

var milkPlayShell = ui.MustParseSVG([]byte(`<svg viewBox="0 0 48 48">
<path d="M10 16C10 7 15 2 24 2s14 5 14 14c0 7 6 11 6 19 0 7-7 11-20 11S4 42 4 35c0-8 6-12 6-19Z" fill="#ffce49" stroke="#bd861a" stroke-width="1.2"/>
<circle cx="17" cy="14" r="2" fill="#353017"/><circle cx="31" cy="14" r="2" fill="#353017"/>
<path d="M23 19h2" stroke="#523e16" stroke-linecap="round"/>
<ellipse cx="24" cy="32" rx="12" ry="11" fill="#fff0be"/>
</svg>`))

func milkBellyControl(c *ui.Context, icon *ui.SVG, size float32) {
	ui.Box(c).Size(size, size).Shrink(0).Children(func() {
		ui.Image(c, milkPlayShell).Size(size, size)
		ui.Icon(c, icon).Absolute().Top(size*0.515).Left(size*0.34).Size(size*0.32, size*0.32).TextColor(ui.Hex("#483608"))
	})
}

// The eyes work as a small motif without turning each control into a full mascot.
var milkEyes = ui.MustParseSVG([]byte(`<svg viewBox="0 0 32 12"><circle cx="9" cy="6" r="2.2" fill="currentColor"/><circle cx="23" cy="6" r="2.2" fill="currentColor"/></svg>`))

// milkTheme selects artwork and colors only, never the phone layout.
func (a *app) milkTheme() bool {
	if phone {
		return a.settings.MobileTheme != "system"
	}
	return a.settings.DesktopTheme != "system"
}

func (a *app) appPalette(t *ui.Theme) palette {
	if a.milkTheme() {
		return milkPalette(t)
	}
	p := paletteFor(t)
	if phone {
		p.accent, p.onAccent = t.Accent, t.AccentText
	}
	return p
}

// Both layouts share the same MilkFrog tokens in light and dark mode.
func milkPalette(t *ui.Theme) palette {
	p := paletteFor(t)
	p.accent, p.onAccent = ui.Hex("#f2cc48"), ui.Hex("#483608")
	p.bg, p.sidebar = ui.Hex("#faf6e9"), ui.Hex("#fffcf3")
	p.text, p.muted = ui.Hex("#423520"), ui.Hex("#817254")
	p.hover, p.press = ui.Hex("#f4ebd0"), ui.Hex("#ebdfb9")
	if t.Dark {
		p.bg, p.sidebar = ui.Hex("#1f1c13"), ui.Hex("#2b271c")
		p.text, p.muted = ui.Hex("#f5ecd7"), ui.Hex("#c2b699")
		p.hover, p.press = ui.Hex("#393222"), ui.Hex("#49402a")
		p.accent, p.onAccent = ui.Hex("#f2cf58"), ui.Hex("#382b05")
	}
	p.faint, p.hairline = p.muted.Alpha(.72), p.muted.Alpha(.18)
	return p
}

// The yellow accent is a fill, not a legible text color on cream.
func (a *app) selectedText() ui.Color { return a.selectedTextFor(a.pal) }

func (a *app) selectedTextFor(p palette) ui.Color {
	if a.milkTheme() {
		if p.dark {
			return ui.Hex("#b6cf91")
		}
		return ui.Hex("#526c3c")
	}
	return p.accent
}

func applyPalette(t *ui.Theme, p palette) {
	t.Background, t.Surface, t.Text, t.TextMuted = p.bg, p.sidebar, p.text, p.muted
	t.SurfaceHover, t.SurfacePressed, t.Border = p.hover, p.press, p.hairline
	t.Accent, t.AccentText = p.accent, p.onAccent
	t.AccentHover, t.AccentPressed, t.InactiveAccent = p.accent, p.accent, p.accent
	t.Focus, t.Selection = p.muted, p.accent.Alpha(.3)
}

func (a *app) favoriteCover(c *ui.Context, size, radius float32) {
	ui.Box(c).Size(size, size).Shrink(0).Radius(radius).Background(a.pal.accent).Center().Children(func() {
		ui.Icon(c, iconHeartFill).Size(size*.42, size*.42).TextColor(a.pal.onAccent)
	})
}

// Keep the existing play/pause action and accessibility identity on the new shell.
func (a *app) phonePlayButton(c *ui.Context, playing bool) ui.Element {
	return a.themedPlayButton(c, playing, 48)
}

func (a *app) themedPlayButton(c *ui.Context, playing bool, size float32) ui.Element {
	b := ui.ButtonBase(c).Size(size, size).Shrink(0).Center().Label("播放/暂停").FocusRing(false)
	b.Children(func() {
		icon := iconPlay
		if playing {
			icon = iconPause
		}
		if a.milkTheme() {
			milkBellyControl(c, icon, size-2)
		} else {
			ui.Box(c).Size(size-2, size-2).Radius(size / 2).Background(a.pal.accent).Center().Children(func() { ui.Icon(c, icon).Size(size/2-1, size/2-1).TextColor(a.pal.onAccent) })
		}
	})
	return b
}

// One compact header keeps playlist, artist and album information at the same scale.
// Only plain state is retained; no element or context survives a build.
type phoneCollection struct {
	kind, title, cover, description string
	artist, favorite                bool
	metadata                        func(*ui.Context)
}

func (a *app) collectionHeaderPhone(c *ui.Context, h phoneCollection) {
	p := a.pal
	ui.Column(c).FillWidth().Padding(15, 16, 16, 16).Gap(13).Children(func() {
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Children(func() {
			size, radius := float32(76), float32(9)
			if h.artist {
				size, radius = 68, 34
			}
			if h.favorite && a.milkTheme() {
				a.favoriteCover(c, size, radius)
			} else {
				a.cover(c, h.cover, 240, size, radius).Shrink(0)
			}
			ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
				ui.Text(c, h.kind).FontSize(9).FontWeight(650).LetterSpacing(2).TextColor(p.muted)
				ui.Text(c, h.title).FontSize(23).FontWeight(750).LineHeight(1.08).MaxLines(3)
				if h.metadata != nil {
					h.metadata(c)
				}
			})
		})
		if h.description != "" {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
				text := ui.Text(c, h.description).FontSize(12).LineHeight(1.6).TextColor(p.muted).Grow(1).MinWidth(0)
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
func (a *app) milkTrackHeading(c *ui.Context, title string, tracks []netease.Track, items func(*ui.Menu)) {
	p := a.pal
	ui.Row(c).FillWidth().Padding(8, 16, 13, 16).Gap(7).AlignItems(ui.Center).Children(func() {
		a.milkSectionTitle(c, title)
		ui.Textf(c, "%d", len(tracks)).FontSize(12).TextColor(p.muted)
		ui.Spacer(c)
		if items != nil {
			iconButton(c.Key("more"), iconMore, 18, p.muted, "更多").Menu(items)
		}
		ui.ButtonBase(c.Key("play")).Label("播放").Disabled(len(tracks) == 0).Height(40).PaddingX(16).Radius(22).Background(p.accent).TextColor(p.onAccent).AlignItems(ui.Center).Gap(6).OnClick(func() { a.playCollection(tracks, false) }).Children(func() {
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
func (a *app) milkCollectionSong(c *ui.Context, tracks []netease.Track, i int, pid int64, playing bool) {
	p, tr := a.pal, &tracks[i]
	bg := ui.Transparent
	fg := p.text
	if playing {
		bg = p.accent.Alpha(.09)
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
				a.artistLinks(c, tr, p.muted, p.text).FontSize(10.5).SingleLine()
			})
			ui.Text(c, clock(tr.Length())).FontSize(10).PaddingX(2).TextColor(p.muted).Shrink(0)
		})
		iconButton(c.Key("more"), iconMore, 18, p.muted, "更多："+tr.Name).Menu(menu)
	})
}

// Theme changes persist separately for each layout without reconfiguring playback.
func (a *app) themePicker(c *ui.Context) {
	p := a.appPalette(c.Theme())
	ui.Row(c).FillWidth().Padding(6, 12, 12, 12).Gap(10).Children(func() {
		for _, choice := range []struct{ id, label, hint string }{{"milk", "奶蛙", "暖黄 · 奶油 · 苔绿"}, {"system", "原生", "简洁 · 中性色"}} {
			on := (choice.id == "milk") == a.milkTheme()
			bg := p.bg
			if on {
				bg = p.hover
			}
			preview := paletteFor(c.Theme())
			green := preview.accent
			if choice.id == "milk" {
				preview = milkPalette(c.Theme())
				green = ui.Hex("#526c3c")
				if preview.dark {
					green = ui.Hex("#b6cf91")
				}
			}
			ui.ButtonBase(c.Key(choice.id)).Label(choice.label + "主题").Checked(on).Column().Grow(1).Basis(0).MinWidth(0).Padding(12).Gap(10).Radius(17).Background(bg).OnClick(func() {
				if phone {
					a.settings.MobileTheme = choice.id
				} else {
					a.settings.DesktopTheme = choice.id
				}
				a.themeChanged()
			}).Children(func() {
				ui.Row(c).FillWidth().Height(52).Radius(12).Background(preview.bg).PaddingX(10).AlignItems(ui.Center).Gap(5).Children(func() {
					if choice.id == "milk" {
						ui.Image(c, milkMark).Size(38, 26).Shrink(0)
					} else {
						ui.Box(c).Size(34, 34).Shrink(0).Radius(17).Background(preview.accent).Center().Children(func() { ui.Icon(c, iconNote).Size(20, 20).TextColor(preview.onAccent) })
					}
					ui.Column(c).Grow(1).Gap(5).Children(func() {
						ui.Box(c).FillWidth().Height(6).Radius(3).Background(preview.text.Alpha(.55))
						ui.Box(c).Width(24).Height(5).Radius(3).Background(green.Alpha(.65))
					})
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, choice.label).FontSize(14).FontWeight(700)
					ui.Spacer(c)
					if on {
						ui.Icon(c, iconCheck).Size(17, 17).TextColor(a.selectedTextFor(p))
					}
				})
				ui.Text(c, choice.hint).FontSize(10).SingleLine().TextColor(p.muted)
			})
		}
	})
}

// Keep the section marker's footprint identical when the mascot is absent.
func (a *app) phoneSectionIcon(c *ui.Context) {
	if a.milkTheme() {
		ui.Icon(c, milkEyes).Size(19, 8).TextColor(a.pal.onAccent)
	} else {
		ui.Icon(c, iconNote).Size(12, 12).TextColor(a.pal.onAccent)
	}
}
