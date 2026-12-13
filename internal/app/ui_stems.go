package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/player"
	"milkfrog-music/internal/stems"
)

// The stems pane separates the song playing into the tracks a mix is made
// of: four, or six with the guitar and the piano. The separation runs on
// this machine, once for a song, and what it makes is kept; the levels set
// on the tracks are the mix the listener plays.

// stemsPane draws the pane: the card of the song's stems, and the tracks
// of the song once it is separated, in the room the tabs leave.
func (a *app) stemsPane(c *ui.Context, tr *catalogTrack, h float32) {
	if a.stems.task != nil {
		c.After(120 * time.Millisecond) // the progress and the meters move
	}
	scroll := ui.Scroll(c.Key("stems")).Grow(1).TrackScroll(&a.stems.scroll).Padding(8, 12, 60, 0)
	scroll.Children(func() {
		a.stemsCard(c, tr)
		if a.stems.mix != nil && a.stems.mix.TrackID == tr.ID {
			a.stemsChannels(c)
		}
	})
}

// stemsCard is the card of the separation: what it is doing, or what it
// would do, with the button that starts it.
func (a *app) stemsCard(c *ui.Context, tr *catalogTrack) {
	card := ui.Column(c.Key("stems-card")).FillWidth().Padding(20, 24, 20, 24).Radius(18).Background(white.Alpha(0.055))
	card.Children(func() {
		ui.Row(c).Height(26).AlignItems(ui.Center).Gap(9).Children(func() {
			ui.Icon(c, iconLayers).Size(16, 16).TextColor(white.Alpha(0.45))
			ui.Text(c, "分轨").FontSize(14).FontWeight(600).LetterSpacing(0.3).TextColor(white.Alpha(0.55))
			ui.Spacer(c)
			ui.Text(c, a.stemsStatus(tr)).FontSize(12).TextColor(white.Alpha(0.4))
		})
		ui.Box(c).Height(16)
		switch {
		case a.stems.task != nil:
			a.stemsProgress(c)
		case a.stems.mix != nil && a.stems.mix.TrackID == tr.ID:
			a.stemsReadyRow(c)
		default:
			a.stemsIdle(c, tr)
		}
		if a.stems.err != "" && a.stems.task == nil {
			ui.Box(c).Height(10)
			ui.Text(c, a.stems.err).FontSize(10.5).TextColor(ui.Hex("#e08b7a")).SingleLine()
		}
	})
}

// stemsStatus is the one line the card's head says.
func (a *app) stemsStatus(tr *catalogTrack) string {
	switch {
	case a.stems.task != nil:
		if a.stems.task.Total > 0 {
			return fmt.Sprintf("%s %d%%", a.stems.task.Phase, a.stems.task.Done*100/a.stems.task.Total)
		}
		return a.stems.task.Phase
	case a.stems.mix != nil && a.stems.mix.TrackID == tr.ID:
		if a.stemsOn() {
			return "分轨播放中"
		}
		return "已分离"
	case a.stemsModelReady():
		return "未分离"
	}
	return "模型未下载"
}

// stemsProgress draws how far the separation is.
func (a *app) stemsProgress(c *ui.Context) {
	task := a.stems.task
	ui.Row(c).Height(20).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Box(c).Grow(1).Height(4).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, white.Alpha(0.1), 2)
			f := float32(0)
			if task.Total > 0 {
				f = clamp(float32(task.Done)/float32(task.Total), 0, 1)
			}
			if f > 0.004 {
				p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * f, H: r.H}, white.Alpha(0.82), 2)
			}
		})
		stemButton(c, "stems-cancel", "取消", false, func() { a.cancelStems() })
	})
	ui.Box(c).Height(8)
	ui.Text(c, "分离在本机进行，一次约半分钟，内存占用 4–5 GB。").
		FontSize(12).TextColor(white.Alpha(0.32))
}

// stemsReadyRow is what the card says and offers once the song is
// separated: play its stems, separate it again, or drop them.
func (a *app) stemsReadyRow(c *ui.Context) {
	on := a.stemsOn()
	ui.Row(c).Height(32).AlignItems(ui.Center).Gap(10).Children(func() {
		line := "这首歌的分轨已就绪，播放时按下面每条轨的音量混音。"
		if on {
			line = "正在听这首歌的分轨。"
		}
		ui.Text(c, line).FontSize(13).TextColor(white.Alpha(0.55))
		ui.Spacer(c)
		label := "用分轨播放"
		if on {
			label = "听回原曲"
		}
		stemButton(c, "stems-toggle", label, true, func() { a.setStemsOn(!on) })
		stemButton(c, "stems-again", "重新分离", false, func() {
			if tr := a.pl.Current(); tr != nil {
				a.dropStems()
				a.startStems(*tr, a.stemsMode())
			}
		})
	})
}

// stemsIdle is the card before the song is separated: what it would do,
// the mode, and the button that starts it.
func (a *app) stemsIdle(c *ui.Context, tr *catalogTrack) {
	ui.Text(c, "把这首歌拆成几条分轨，播放时单独调每一轨的音量。").
		FontSize(13).TextColor(white.Alpha(0.55))
	ui.Box(c).Height(12)
	mode := a.stemsMode()
	ui.Row(c).Height(32).AlignItems(ui.Center).Gap(10).Children(func() {
		for _, ch := range []struct {
			m     stems.Mode
			label string
		}{
			{stems.Four, "4 轨 · 鼓 贝斯 其他 人声"},
			{stems.Six, "6 轨 · 加吉他 钢琴"},
		} {
			selected := ch.m == mode
			stemButton(c, "stems-mode-"+fmt.Sprint(int(ch.m)), ch.label, selected, func() {
				a.settings.StemsMode = int(ch.m)
				a.settings.save()
			})
		}
		ui.Spacer(c)
		stemButton(c, "stems-start", "开始分离", true, func() {
			if tr := a.pl.Current(); tr != nil {
				a.startStems(*tr, mode)
			}
		})
	})
	if !a.stemsModelReady() {
		ui.Box(c).Height(8)
		mb := (a.stemsDownloadSize(mode) + 1<<20 - 1) >> 20
		ui.Text(c, fmt.Sprintf("首次使用要先下载模型和运行时（约 %d MB）。", mb)).
			FontSize(12).TextColor(white.Alpha(0.32))
	}
}

// stemsChannels is the card of the tracks: a level, a mute, a solo and a
// way out for each, the way a mixer has them.
func (a *app) stemsChannels(c *ui.Context) {
	mix := a.stems.mix
	card := ui.Column(c.Key("stems-tracks")).FillWidth().Margin(22, 0, 0, 0).
		Padding(18, 24, 18, 24).Radius(18).Background(white.Alpha(0.04))
	card.Children(func() {
		ui.Row(c).Height(30).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Icon(c, iconLayers).Size(15, 15).TextColor(white.Alpha(0.35))
			ui.Text(c, "轨道").FontSize(13).FontWeight(600).TextColor(white.Alpha(0.5))
			if mix.SoloAny() {
				ui.Text(c, "独奏中").FontSize(11.5).TextColor(white.Alpha(0.38))
			}
			ui.Spacer(c)
			stemPill(c, "stems-pack", iconPack, "打包下载", func() { a.saveStemsPack() })
		})
		ui.Box(c).Height(4)
		for i, name := range mix.Names {
			a.stemRow(c, mix, i, name)
		}
		ui.Box(c).Height(2)
		ui.Text(c, "静音与独奏只改这一首的混音，不改变分离结果；每条轨都能单独存成 WAV。").
			FontSize(11.5).TextColor(white.Alpha(0.28))
	})
}

// stemRow is one track's line of the mixer.
func (a *app) stemRow(c *ui.Context, mix *player.StemMix, i int, name string) {
	silent := mix.Gain(i) == 0
	tone := white.Alpha(0.78)
	if silent {
		tone = white.Alpha(0.4)
	}
	ui.Row(c).Height(44).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, fmt.Sprintf("%d", i+1)).FontSize(10.5).FontFeatures("tnum").
			TextColor(white.Alpha(0.3)).Width(14)
		ui.Icon(c, stemIcon(name)).Size(18, 18).TextColor(white.Alpha(0.5)).Width(18)
		ui.Text(c, name).FontSize(13).FontWeight(600).TextColor(tone).Width(56).SingleLine()
		level := float32(mix.Level(i))
		stemSlider(c, fmt.Sprintf("stems-gain-%d", i), &level, func() {
			mix.SetGain(i, float64(level))
			a.rememberStemGain(mix, i, level)
		})
		ui.Text(c, stemsLevelText(mix, i)).FontSize(11.5).FontFeatures("tnum").
			TextColor(white.Alpha(0.45)).Width(54).SingleLine()
		muteLabel, soloLabel := "静音 "+name, "独奏 "+name
		if mix.Muted(i) {
			muteLabel = "取消静音 " + name
		}
		if mix.Soloed(i) {
			soloLabel = "取消独奏 " + name
		}
		stemIconButton(c, fmt.Sprintf("stems-mute-%d", i), iconMute, muteLabel, mix.Muted(i), func() {
			mix.Mute(i, !mix.Muted(i))
			a.redraw()
		})
		stemIconButton(c, fmt.Sprintf("stems-solo-%d", i), iconSolo, soloLabel, mix.Soloed(i), func() {
			mix.Solo(i, !mix.Soloed(i))
			a.redraw()
		})
		stemIconButton(c, fmt.Sprintf("stems-save-%d", i), iconDownload, "下载 "+name, false, func() {
			a.saveStem(i)
		})
	})
}

// stemIcon is the glyph of a stem's instrument.
func stemIcon(name string) *ui.SVG {
	switch name {
	case "鼓", "drums":
		return iconDrums
	case "贝斯", "bass":
		return iconBass
	case "人声", "vocals":
		return iconMic
	case "吉他", "guitar":
		return iconGuitar
	case "钢琴", "piano":
		return iconPiano
	}
	return iconWaves
}

// stemPill is a button of the cards' heads: a glyph and its words.
func stemPill(c *ui.Context, key string, icon *ui.SVG, label string, onClick func()) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(28).Padding(4, 12).Radius(14).
		FocusRing(false).Label(label).Cursor(ui.CursorPointer).OnClick(onClick).
		Background(white.Alpha(0.07))
	b.Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(13, 13).TextColor(white.Alpha(0.62))
			ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(white.Alpha(0.7)).SingleLine()
		})
	})
	return b
}

// stemIconButton is a square button of a mixer row: its glyph, lit while
// what it toggles is on.
func stemIconButton(c *ui.Context, key string, icon *ui.SVG, label string, active bool, onClick func()) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Width(28).Height(28).Radius(9).
		FocusRing(false).Label(label).Cursor(ui.CursorPointer).OnClick(onClick)
	fg, bg := white.Alpha(0.62), white.Alpha(0.06)
	if active {
		fg, bg = ui.Hex("#101014"), white.Alpha(0.86)
	}
	b.Background(bg)
	b.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(fg)
	})
	return b
}

// stemButton is a pill of the pane: the primary one stands out.
func stemButton(c *ui.Context, key, label string, primary bool, onClick func()) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(30).Padding(4, 14).Radius(15).
		FocusRing(false).Label(label).Cursor(ui.CursorPointer).OnClick(onClick)
	fg := white.Alpha(0.78)
	bg := white.Alpha(0.08)
	if primary {
		fg, bg = ui.Hex("#101014"), white.Alpha(0.88)
	}
	b.Background(bg)
	b.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(fg).SingleLine()
	})
	return b
}

// stemSlider is a level of the mixer: from silence to a little louder
// than the stem was separated at.
func stemSlider(c *ui.Context, key string, v *float32, apply func()) ui.Element {
	col := ui.Column(c.Key(key + "-wrap")).Grow(1).Basis(0).MinWidth(0)
	value := ui.Local(col, "value", func() float64 { return float64(*v) })
	col.Children(func() {
		s := ui.SliderBase(c.Key(key), value, 0, 1.5).Height(16).PaddingX(5).
			FocusRing(false).Label("音量").Cursor(ui.CursorPointer).Step(0.01)
		s.Draw(func(p *ui.Painter, r ui.Rect) {
			sv := float32(*value)
			f := clamp(sv/1.5, 0, 1)
			cy := r.Y + r.H/2
			p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W, H: 4}, white.Alpha(0.1), 2)
			p.Fill(ui.Rect{X: r.X, Y: cy - 2, W: r.W * f, H: 4}, white.Alpha(0.55), 2)
			x := r.X + r.W*f
			p.Fill(ui.Rect{X: x - 4.5, Y: cy - 4.5, W: 9, H: 9}, white.Alpha(0.92), 4.5)
			if s.FocusVisible() {
				p.Stroke(ui.Rect{X: r.X, Y: r.Y + 1, W: r.W, H: r.H - 2}, white.Alpha(0.6), 4, 1)
			}
		})
		if s.Changed() {
			*v = float32(*value)
			if apply != nil {
				apply()
			}
		}
		if !s.Pressed() && *value != float64(*v) {
			*value = float64(*v)
		}
		s.Disabled(false)
	})
	return col
}
