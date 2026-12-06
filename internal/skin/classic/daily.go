package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// dailyPage is the day's songs: their first cover with the date over it,
// how the day was picked and the two ways to start it, then the songs. The
// header is the list's first row, so it scrolls with them.
func dailyPage(e *skin.Env, d scene.Daily) ui.Element {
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
	rows := len(d.Songs) + 2
	if p.UnderBars != nil {
		p.UnderBars()
	}
	w, _ := e.Context.Size()
	wide := w-p.Side > 820
	list := ui.List(e.Key("daily"), state, rows, func(i int) {
		switch {
		case i == 0:
			ui.Column(e.Context).Children(func() {
				if p.MarkStart != nil {
					p.MarkStart(e.Context)
				}
				dailyHeader(e, s, d)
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

// dailyHeader draws the day's cover with its date, what the day is and how
// it was picked, and the buttons that start it.
func dailyHeader(e *skin.Env, s skin.Style, d scene.Daily) {
	p := e.Tokens
	cover := skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX}
	s.Collection(e, skin.Collection{
		Kind: "每日推荐", Title: "每日歌曲推荐", Bottom: 26,
		Cover: cover,
		Art: func(c *ui.Context, size, radius float32) {
			if e.DailyArt != nil {
				e.DailyArt(c, d.Now, size)
				return
			}
			ui.Box(c).Size(size, size).Radius(radius).Background(ui.Hex("#3a3a40")).Children(func() {
				e.Cover(c, cover, radius)
			})
		},
		Meta: func(c *ui.Context) {
			ui.Text(c, d.Meta).FontSize(13).TextColor(p.Muted)
		},
		Actions: func(c *ui.Context) {
			if pillButton(e, "play", skin.IconPlay, "播放全部", p.Accent, p.OnAccent).Clicked() {
				do(e, d.Play)
			}
			if pillButton(e, "shuffle", skin.IconShuffle, "随机播放", p.Hover.Over(p.BG), p.Text).Clicked() {
				do(e, d.Shuffle)
			}
		},
	})
}
