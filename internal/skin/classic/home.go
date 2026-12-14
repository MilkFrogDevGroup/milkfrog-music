package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// A page's own room: over its first band, and under its last, which the
// player's bar sits over.
// pageBottom is the room under a page's last band, which the player's bar
// sits over.
const pageBottom = 48

// DefaultPages is the classic composition of the pages.
func DefaultPages() skin.Pages {
	return skin.Pages{Desktop: desktop, Home: home, Charts: charts, Podcasts: podcasts, Podcast: podcastPage, User: userPage, Daily: dailyPage, FM: fmPage, Artist: artistPage, Album: albumPage, Playlist: playlistPage, Results: resultsPage, Mine: minePage, Settings: settingsPage, Phone: phone, PhoneHome: phoneHome, PhoneNowPlaying: phoneNowPlaying, PhoneCover: phoneCover, PhoneLyrics: phoneLyricsPage}
}

// home greets, leads with the day's songs, then shows the bands of what to
// play: a skeleton while they load, a retry when they failed.
func home(e *skin.Env, h scene.Home) ui.Element {
	if h.Library != nil {
		return privateHome(e, h)
	}
	s := e.Style
	if s.Section == nil {
		s = Default()
	}
	p := e.Page
	if !h.Loading && len(h.Blocks) == 0 {
		return pageRetry(e, h.Error, h.Retry)
	}
	scroll := ui.Scroll(e.Key("home")).TrackScroll(p.Scroll).Grow(1).
		Padding(p.Top+p.Gap, p.Pad, p.Bottom+pageBottom, p.Pad).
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
		s.Heading(e, skin.Heading{Title: h.Hello, Sub: h.Date, Size: p.Heading})
		if h.Loading {
			if e.Skeleton != nil {
				e.Skeleton(e.Context)
			}
			return
		}
		if h.Daily && e.DailyCard != nil {
			e.DailyCard(e.Context)
		}
		for _, b := range h.Blocks {
			s.Section(e, skin.Section{Title: b.Title, Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
			if len(b.Charts) > 0 {
				e.Arrange(skin.Arrangement{Flow: skin.FlowGrid, Columns: min(4, max(2, e.Columns(260))), GapX: 20, GapY: 20}).Children(func() {
					for _, d := range b.Charts {
						pageChart(e, s, d)
					}
				})
				continue
			}
			e.Arrange(skin.Arrangement{Flow: skin.FlowGrid, Min: 168, GapX: 20, GapY: 28}).Children(func() {
				for _, d := range b.Cards {
					pageCard(e, s, d)
				}
			})
		}
	})
	return scroll
}

// pageHeading draws the name of a page, and the line under it. A phone
// folds the name away when the bar along its top already says it.
func pageHeading(e *skin.Env, s skin.Style, title, sub string) {
	p := e.Page
	d := skin.Heading{Title: title, Sub: sub, Size: p.Heading}
	if p.Compact != nil && p.Compact(title) {
		if sub == "" {
			return
		}
		d.Compact = true
	}
	s.Heading(e, d)
}

// pageRetry is what a page shows instead of its bands when they failed:
// what went wrong, and the button that loads them again.
func pageRetry(e *skin.Env, msg string, retry scene.Action) ui.Element {
	p := e.Page
	col := ui.Column(e.Context).Grow(1).Padding(p.Top, 0, p.Bottom, 0).Center().Gap(12)
	col.Children(func() {
		ui.Text(e.Context, msg).TextColor(e.Tokens.Muted).FontSize(13)
		if retry.Valid() && ui.Button(e.Context, "重试").Clicked() {
			do(e, retry)
		}
	})
	return col
}

// pageCard is one of a page's playlists, its play button and its click run
// as the scene asks.
func pageCard(e *skin.Env, s skin.Style, d scene.Card) {
	e.Key(d.Key)
	var play func()
	if d.Play.Valid() {
		play = func() { do(e, d.Play) }
	}
	card := skin.Card{
		Name:      d.Title,
		Sub:       d.Sub,
		Cover:     skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX},
		PlayCount: d.Count,
		Play:      play,
	}
	if s.PlaylistCard(e, card).Clicked() && d.Open.Valid() {
		do(e, d.Open)
	}
}

// pageChart is one of a page's charts.
func pageChart(e *skin.Env, s skin.Style, d scene.Chart) {
	e.Key(d.Key)
	lines := make([]skin.ChartLine, len(d.Lines))
	for i, line := range d.Lines {
		lines[i] = skin.ChartLine{First: line.First, Second: line.Second}
	}
	card := skin.Chart{
		Name:  d.Title,
		Freq:  d.Sub,
		Cover: skin.Cover{URL: d.Picture.URL, PX: d.Picture.PX},
		Lines: lines,
	}
	if s.ChartCard(e, card).Clicked() && d.Open.Valid() {
		do(e, d.Open)
	}
}

// do runs what a scene asks for; a nil Do draws without acting.
func do(e *skin.Env, a scene.Action) {
	if e.Do != nil {
		e.Do(a)
	}
}
