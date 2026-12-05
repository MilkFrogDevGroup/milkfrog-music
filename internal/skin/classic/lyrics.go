package classic

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// quietFaded is how much of the lyrics shows under a hot comment.
const quietFaded = 0.06

// lyricsPane draws the timed words of what plays, lit as they are sung, and
// scrolls the line being sung a third of the way down. A hot comment, when
// the app has one, rises over them and dims them out.
func lyricsPane(e *skin.Env, l scene.Lyrics) ui.Element {
	ctx := e.Context
	white := ui.RGB(255, 255, 255)
	// A song with few lines leaves the page half empty: they sit in the
	// middle of it rather than at its top, as a screen of them would.
	top := float32(0)
	if est := float32(len(l.Lines)) * (l.Size*1.25 + 26); est < l.Height {
		top = (l.Height - est) * 0.58
	}
	scroll := ui.Scroll(ctx.Key("lyrics")).Grow(1).TrackScroll(e.LyricsScroll).Padding(top, 8, l.Height*0.5, 0)
	dim, quiet := float32(0), false
	if e.LyricsQuiet != nil {
		dim, quiet = e.LyricsQuiet(ctx, scroll)
	}
	if dim > 0.98 {
		// Under the hot comment, gone, not drawn faint.
		scroll.Invisible()
	} else if dim > 0.01 {
		scroll.Opacity(1 - (1-quietFaded)*dim)
	}
	var active ui.Element
	scroll.Children(func() {
		col := ui.Column(ctx).Gap(6).Translate(0, -e.LyricsLag)
		if l.Center {
			col.AlignItems(ui.Center)
		}
		col.Children(func() {
			for i, line := range l.Lines {
				b := ui.ButtonBase(ctx.Key(i)).Column().AlignItems(ui.Start).Padding(10, 12).Radius(12).Gap(6).FocusRing(false).Label(line.Text)
				if l.Center {
					b.AlignItems(ui.Center)
				}
				on := i == l.Active
				alpha := float32(0.28)
				if on {
					alpha = 1
				} else if b.Hovered() {
					alpha = 0.55
				}
				if quiet {
					alpha *= quietFaded
				}
				if b.Hovered() {
					b.Background(white.Alpha(0.06))
				}
				scale := float32(0.94)
				if on {
					scale = 1
				}
				b.TransformOrigin(0, 0.5).AnimatePose(ui.Pose{Scale: scale}, ui.Animation{Spring: ui.SpringOptions{Duration: 600 * time.Millisecond, Bounce: 0.1}})
				b.Children(func() {
					// The line fades as a pose, in frames that only paint,
					// rather than building the view at the display's rate.
					word := ui.Column(ctx).AlignItems(ui.Start).Gap(6)
					word.AnimatePose(ui.Pose{Fade: 1 - alpha}, ui.Animation{Duration: 380 * time.Millisecond})
					word.Children(func() {
						if on && len(line.Words) > 0 {
							ui.RichText(ctx.Key("words")).FontSize(l.Size).FontWeight(800).LineHeight(1.25).LetterSpacing(-0.4).Children(func() {
								for wi, wd := range line.Words {
									lit := clamp01(float32((l.Position - wd.Start).Seconds() / max(0.05, (wd.End-wd.Start).Seconds())))
									ui.Text(ctx.Key(wi), wd.Text).TextColor(white.Alpha(0.38 + 0.62*lit))
								}
							})
							if l.Playing {
								// Words brighten smoothly enough at 25 frames a second.
								ctx.After(40 * time.Millisecond)
							}
						} else {
							ui.Text(ctx, line.Text).FontSize(l.Size).FontWeight(800).LineHeight(1.25).LetterSpacing(-0.4).TextColor(white)
						}
						if line.Translation != "" {
							ui.Text(ctx, line.Translation).FontSize(17).FontWeight(600).TextColor(white.Alpha(0.7))
						}
					})
				})
				if b.Clicked() {
					e.Do(scene.Action{Kind: scene.Seek, At: line.At})
				}
				if on {
					active = b
				}
			}
		})
	})
	if e.LyricsReveal != nil {
		e.LyricsReveal(active, scroll.Bounds())
	}
	if e.LyricsCard != nil {
		e.LyricsCard(ctx, dim)
	}
	return scroll
}

func clamp01(v float32) float32 {
	return min(1, max(0, v))
}
