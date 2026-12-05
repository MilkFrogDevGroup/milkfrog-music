package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// charts leads with the top of the charts, a band of cards, then the rest of
// them under their own band: a skeleton while they load, a retry when they
// failed.
func charts(e *skin.Env, d scene.Charts) ui.Element {
	s := e.Style
	if s.Section == nil {
		s = Default()
	}
	p := e.Page
	if !d.Loading && len(d.Official) == 0 && len(d.Rest) == 0 {
		return pageRetry(e, d.Error, d.Retry)
	}
	scroll := ui.Scroll(e.Key("charts")).TrackScroll(p.Scroll).Grow(1).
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
		s.Heading(e, skin.Heading{Title: "排行榜", Sub: "每日更新", Size: p.Heading})
		if d.Loading {
			if e.Skeleton != nil {
				e.Skeleton(e.Context)
			}
			return
		}
		cols := 1
		if e.Platform != skin.Phone {
			cols = min(4, max(2, e.Columns(260)))
		}
		if len(d.Official) > 0 {
			ui.Grid(e.Context).Columns(cols).Gap(20).Children(func() {
				for _, c := range d.Official {
					pageChart(e, s, c)
				}
			})
		}
		if len(d.Rest) > 0 {
			s.Section(e, skin.Section{Title: "全部榜单", Size: p.Section}).Margin(p.SectionTop, 0, 14, 0)
			ui.Grid(e.Context).Columns(e.Columns(150)).GapX(20).GapY(28).Children(func() {
				for _, c := range d.Rest {
					pageCard(e, s, c)
				}
			})
		}
	})
	return scroll
}
