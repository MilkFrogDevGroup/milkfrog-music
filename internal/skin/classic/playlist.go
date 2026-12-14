package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// playlistPage is a playlist: its cover and credits, what can be done with
// it, then its songs. Its header is the list's first row, so it scrolls with
// them.
func playlistPage(e *skin.Env, d scene.Playlist) ui.Element {
	s := e.Style
	if s.Collection == nil {
		s = Default()
	}
	if s.TrackRow == nil {
		s.TrackRow = Default().TrackRow
	}
	p := e.Page
	state := p.List
	if state == nil {
		state = &ui.ListState{}
	}
	w, _ := e.Context.Size()
	wide := float32(w)-p.Side > 820
	rows := len(d.Songs) + 2
	if p.UnderBars != nil {
		p.UnderBars()
	}
	list := ui.List(e.Key("playlist"), state, rows, func(i int) {
		switch {
		case i == 0:
			ui.Column(e.Context).Children(func() {
				if p.MarkStart != nil {
					p.MarkStart(e.Context)
				}
				playlistHeader(e, s, d)
			})
		case i == rows-1:
			defer func() {
				if p.MarkEnd != nil {
					p.MarkEnd(e.Context)
				}
			}()
		default:
			at := i - 1
			tr := d.Songs[at]
			rowEnv := *e
			rowEnv.Context = e.Context.Key(at)
			row := s.TrackRow(&rowEnv, skin.Track{
				Number:   tr.Number,
				Title:    tr.Title,
				Alias:    tr.Alias,
				Artists:  trackLinks(tr.Artists),
				Album:    trackLinkOf(tr.Album),
				Cover:    skin.Cover{URL: tr.Picture.URL, PX: tr.Picture.PX},
				Covers:   tr.Covers,
				Length:   tr.Length,
				Playing:  tr.Playing,
				Playable: tr.Playable,
				Like:     heart(tr.Like),
				Reason:   tr.Reason,
				Wide:     wide,
			})
			if len(tr.Menu.Items) > 0 {
				row.ContextMenu(func(m *ui.Menu) { e.Style.Menu(e, m, tr.Menu) })
			}
			if row.Clicked() && tr.Playable {
				do(e, tr.Play)
			}
		}
	}).Grow(1).Padding(p.Top+p.Gap, p.Inset, p.Bottom+32, p.Inset).ScrollbarInsets(p.Top, 0, p.Bottom, 0)
	if e.Platform == skin.Phone && p.TrackScroll != nil {
		list.TrackScroll(p.TrackScroll)
	}
	return list
}

// playlistHeader draws the playlist's cover, its kind and name, its credits,
// its blurb and the buttons that play and keep it.
func playlistHeader(e *skin.Env, s skin.Style, d scene.Playlist) {
	p := e.Tokens
	s.Collection(e, skin.Collection{
		Kind: d.Kind, Title: d.Title, Bottom: 26,
		Cover: skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX},
		Meta: func(c *ui.Context) {
			ui.Text(c, d.Meta).FontSize(13).TextColor(p.Muted)
		},
		Description: d.Description,
		Actions: func(c *ui.Context) {
			if pillButton(e, "play", skin.IconPlay, "播放", p.Accent, p.OnAccent).Clicked() {
				do(e, d.Play)
			}
			if pillButton(e, "shuffle", skin.IconShuffle, "随机播放", p.Hover.Over(p.BG), p.Text).Clicked() {
				do(e, d.Shuffle)
			}
			if d.Savable {
				icon, label := skin.IconPlus, "收藏"
				if d.Saved {
					icon, label = skin.IconCheck, "已收藏"
				}
				if pillButton(e, "save", icon, label, p.Hover.Over(p.BG), p.Text).Clicked() {
					do(e, d.Save)
				}
			}
			if d.Editable || d.Upload.Valid() {
				more := playlistMoreButton(e, p.Muted)
				more.Menu(func(m *ui.Menu) {
					if d.Upload.Valid() && m.Item("下载到私人音乐库").Chosen() {
						do(e, d.Upload)
					}
					if !d.Editable {
						return
					}
					if m.Item("重命名…").Chosen() {
						do(e, d.Rename)
					}
					m.Separator()
					if m.Item("删除歌单…").Chosen() {
						do(e, d.Delete)
					}
				})
			}
			if d.Heart {
				if d.HeartOn {
					if pillButton(e, "heart", skin.IconX, "退出心动模式", p.Hover.Over(p.BG), p.Text).Clicked() {
						do(e, d.HeartAction)
					}
				} else {
					label := "心动模式"
					if d.HeartStarting {
						label = "正在开启…"
					}
					if pillButton(e, "heart", skin.IconHeartFill, label, p.Hover.Over(p.BG), p.Text).Clicked() {
						do(e, d.HeartAction)
					}
				}
			}
		},
	})
}

// playlistMoreButton is the round button that opens a playlist's own menu.
func playlistMoreButton(e *skin.Env, color ui.Color) ui.Element {
	const size = float32(18)
	b := ui.ButtonBase(e.Context.Key("more")).Size(size+16, size+16).Center().Radius(999).Label("更多").TextColor(color)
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
	b.Children(func() { ui.Icon(e.Context, e.Icon(skin.IconMore)).Size(size, size) })
	return b
}
