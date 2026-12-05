package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// podcasts lists the bands of podcasts: the listener's subscriptions, what
// NetEase picks, then the most popular, and loads more as its end comes into
// view.
func podcasts(e *skin.Env, d scene.Podcasts) ui.Element {
	s := e.Style
	if s.Section == nil {
		s = Default()
	}
	p := e.Page
	if !d.Loading && len(d.Blocks) == 0 {
		return pageRetry(e, d.Error, d.Retry)
	}
	scroll := ui.Scroll(e.Key("podcasts")).TrackScroll(p.Scroll).Grow(1).
		Padding(p.Top+pageGap, p.Pad, p.Bottom+pageBottom, p.Pad).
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
		pageHeading(e, s, "播客", "")
		if d.Loading {
			if e.Skeleton != nil {
				e.Skeleton(e.Context)
			}
			return
		}
		// The first band starts right under the heading.
		first := true
		cols := e.Columns(150)
		for _, b := range d.Blocks {
			if len(b.Cards) == 0 {
				continue
			}
			sec := s.Section(e, skin.Section{Title: b.Title, Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
			if first {
				sec.Margin(0, 0, 14, 0)
			}
			first = false
			ui.Grid(e.Context).Columns(cols).GapX(20).GapY(28).Children(func() {
				for _, card := range b.Cards {
					pageCard(e, s, card)
				}
			})
		}
		if e.Foot != nil {
			e.Foot(e.Context)
		}
	})
	return scroll
}
