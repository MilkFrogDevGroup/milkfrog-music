package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// podcastPage is a podcast: its head, then its episodes, newest first, and
// more of them as its end comes into view.
func podcastPage(e *skin.Env, d scene.Podcast) ui.Element {
	s := e.Style
	if s.Program == nil || s.PodcastHeader == nil {
		s = Default()
	}
	p := e.Page
	scroll := ui.Scroll(e.Key("podcast")).TrackScroll(p.Scroll).Grow(1).
		Padding(p.Top+pageGap, p.Inset, p.Bottom+32, p.Inset).
		ScrollbarInsets(p.Top, 0, p.Bottom, 0)
	scroll.Children(func() {
		if p.MarkStart != nil {
			p.MarkStart(e.Context)
		}
		defer func() {
			if p.MarkEnd != nil {
				p.MarkEnd(e.Context)
			}
		}()
		s.PodcastHeader(e, podcastHeader(d))
		s.Section(e, skin.Section{Title: "节目", Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
		for _, pr := range d.Programs {
			e.Key(pr.ID)
			if s.Program(e, program(pr)).Clicked() && pr.Play.Valid() {
				do(e, pr.Play)
			}
		}
		if e.Foot != nil {
			e.Foot(e.Context)
		}
		if d.Loaded && len(d.Programs) == 0 && s.Empty != nil {
			s.Empty(e, "暂无节目")
		}
	})
	return scroll
}

// podcastHeader is the scene's head as the style draws it.
func podcastHeader(d scene.Podcast) skin.PodcastHeader {
	h := d.Header
	return skin.PodcastHeader{
		Kind:       h.Kind,
		Title:      h.Title,
		Cover:      skin.Cover{URL: h.Picture.URL, PX: h.Picture.PX},
		Host:       skin.Link{Name: h.Host, Page: scene.PageUser, ID: h.HostID},
		Meta:       h.Meta,
		Desc:       h.Desc,
		Subscribed: h.Subscribed,
		Play:       h.Play,
		Subscribe:  h.Subscribe,
	}
}

// program is an episode of the scene as the row draws it.
func program(d scene.Program) skin.Program {
	return skin.Program{
		ID:       d.ID,
		Title:    d.Title,
		Date:     d.Date,
		Length:   d.Length,
		Cover:    skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX},
		Playing:  d.Playing,
		Playable: d.Playable,
		Like:     heart(d.Like),
		Play:     d.Play,
	}
}

// podcastHead is the head of a podcast's page: its cover beside what it is,
// or over it on a phone, which has no room beside it.
func podcastHead(e *skin.Env, d skin.PodcastHeader) ui.Element {
	p := e.Tokens
	if e.Platform == skin.Phone {
		return podcastHeadPhone(e, d)
	}
	return ui.Row(e.Context).Gap(28).AlignItems(ui.End).Padding(0, 0, 8, 0).Children(func() {
		ui.Box(e.Context).Size(212, 212).Radius(14).Shadow(0, 18, 40, -10, p.CardShade).Children(func() {
			e.Cover(e.Context, d.Cover, 14)
		})
		ui.Column(e.Context).Grow(1).Shrink(1).MinWidth(0).Gap(8).Children(func() {
			ui.Text(e.Context, d.Kind).FontSize(12).FontWeight(600).TextColor(p.Selected)
			ui.Text(e.Context, d.Title).FontSize(30).FontWeight(800).LetterSpacing(-0.6).MaxLines(2).LineHeight(1.2)
			ui.RichText(e.Context).FontSize(13).TextColor(p.Muted).Children(func() {
				if d.Host.ID != 0 && d.Host.Name != "" {
					trackLink(e, "dj", d.Host, p.Muted, p.Text)
					ui.Text(e.Context, " · ")
				}
				ui.Text(e.Context, d.Meta)
			})
			if d.Desc != "" {
				ui.Text(e.Context, d.Desc).FontSize(12.5).TextColor(p.Muted).MaxLines(2).LineHeight(1.45).Margin(2, 0, 0, 0)
			}
			ui.Row(e.Context).Gap(10).Margin(10, 0, 0, 0).Children(func() {
				if pillButton(e, "play", skin.IconPlay, "播放", p.Accent, p.OnAccent).Clicked() {
					do(e, d.Play)
				}
				icon, label := skin.IconPlus, "订阅"
				if d.Subscribed {
					icon, label = skin.IconCheck, "已订阅"
				}
				fg := p.Text
				if d.Subscribe.Error != "" {
					fg = p.Danger
				}
				sub := pillButton(e, "subscribe", icon, label, p.Hover.Over(p.BG), fg)
				if d.Subscribe.Pending {
					sub.Opacity(0.55)
				}
				if sub.Clicked() {
					do(e, d.Subscribe.Action)
				}
			})
		})
	})
}

// podcastHeadPhone is the head of a podcast's page as a phone shows it.
func podcastHeadPhone(e *skin.Env, d skin.PodcastHeader) ui.Element {
	p := e.Tokens
	const size = 150
	return ui.Column(e.Context).AlignItems(ui.Center).Gap(6).Padding(4, 0, 14, 0).Children(func() {
		ui.Box(e.Context).Size(size, size).Radius(12).Shadow(0, 12, 28, -8, p.CardShade).Children(func() {
			e.Cover(e.Context, d.Cover, 12)
		})
		ui.Text(e.Context, d.Kind).FontSize(11).FontWeight(600).TextColor(p.Selected).Margin(6, 0, 0, 0)
		ui.Text(e.Context, d.Title).FontSize(22).FontWeight(800).LetterSpacing(-0.5).MaxLines(2).LineHeight(1.2).TextAlign(ui.Center)
		ui.RichText(e.Context).FontSize(12.5).TextColor(p.Muted).TextAlign(ui.Center).Children(func() {
			if d.Host.ID != 0 && d.Host.Name != "" {
				trackLink(e, "dj", d.Host, p.Muted, p.Text)
				ui.Text(e.Context, " · ")
			}
			ui.Text(e.Context, d.Meta)
		})
		if d.Desc != "" {
			ui.Text(e.Context, d.Desc).FontSize(12.5).TextColor(p.Muted).MaxLines(3).LineHeight(1.45).TextAlign(ui.Center)
		}
		ui.Row(e.Context).Gap(10).Margin(10, 0, 0, 0).Children(func() {
			if pillButton(e, "play", skin.IconPlay, "播放", p.Accent, p.OnAccent).Clicked() {
				do(e, d.Play)
			}
			icon, label := skin.IconPlus, "订阅"
			if d.Subscribed {
				icon, label = skin.IconCheck, "已订阅"
			}
			fg := p.Text
			if d.Subscribe.Error != "" {
				fg = p.Danger
			}
			sub := pillButton(e, "subscribe", icon, label, p.Hover.Over(p.BG), fg)
			if d.Subscribe.Pending {
				sub.Opacity(0.55)
			}
			if sub.Clicked() {
				do(e, d.Subscribe.Action)
			}
		})
	})
}

// programRow is an episode in its podcast's list, which a click plays.
func programRow(e *skin.Env, d skin.Program) ui.Element {
	p := e.Tokens
	row := ui.ButtonBase(e.Context).Height(60).PaddingX(12).Gap(14).Radius(8).AlignItems(ui.Center).FocusRing(false).
		Label(d.Title).Disabled(!d.Playable)
	hovered := row.Hovered()
	switch {
	case d.Playing:
		row.Background(p.Accent.Alpha(0.08))
	case hovered:
		row.Background(p.Hover)
	}
	row.Children(func() {
		e.Thumb(e.Context, d.Cover, 40, 6)
		ui.Column(e.Context).Grow(1).Shrink(1).MinWidth(0).Gap(3).Children(func() {
			title := ui.Text(e.Context, d.Title).FontSize(13.5).FontWeight(500).SingleLine()
			if d.Playing {
				title.TextColor(p.Selected)
			}
			ui.Text(e.Context, d.Date).FontSize(12).TextColor(p.Muted)
		})
		if d.Playing && e.Bars != nil {
			e.Bars(e.Context)
		}
		// Keep hearts directly available on phones without requiring a touch first.
		ui.Box(e.Context).Size(32, 32).Center().Children(func() {
			if d.Like.Valid() && (e.Platform == skin.Phone || d.Like.On || hovered) {
				e.Style.Like(e, skin.Like{On: d.Like.On, Enabled: d.Like.Enabled, Size: 15, Color: p.Muted, Toggle: d.Like.Toggle})
			}
		})
		ui.Text(e.Context, d.Length).FontSize(12).FontFeatures("tnum").TextColor(p.Muted)
	})
	return row
}

// pillButton is a rounded button with a glyph and a word, which lifts a
// little under the pointer.
func pillButton(e *skin.Env, key any, icon skin.Icon, label string, bg, fg ui.Color) ui.Element {
	b := ui.ButtonBase(e.Context.Key(key)).Height(36).PaddingX(18).Gap(8).Radius(999).AlignItems(ui.Center).TextColor(fg)
	fill := bg
	if b.Hovered() {
		fill = bg.Mix(ui.RGB(255, 255, 255), 0.12)
	}
	b.Background(b.AnimateColor("bg", fill, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.96
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() {
		if ic := e.Icon(icon); ic != nil {
			ui.Icon(e.Context, ic).Size(14, 14)
		}
		ui.Text(e.Context, label).FontSize(14).FontWeight(600).SingleLine()
	})
	return b
}
