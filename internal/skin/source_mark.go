package skin

import (
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
)

type sourceMarkKey struct{}

type sourceMarkMotion struct {
	id, name         string
	fromID, fromName string
	at               time.Time
}

// SourceMarkButton is the current source's mark on a phone's home: a 44 hit
// area around an 18 logo, with no plate until pressed. Pressing it opens the
// source sheet. A change of source cross-fades the artwork over 90ms.
func SourceMarkButton(e *Env, mark scene.SourceMark) ui.Element {
	c, tok := e.Context, e.Tokens
	st := ui.Local(c.Root(), sourceMarkKey{}, func() sourceMarkMotion {
		return sourceMarkMotion{id: mark.ID, name: mark.Name}
	})
	if st.id != mark.ID {
		st.fromID, st.fromName, st.at = st.id, st.name, c.Now()
		st.id, st.name = mark.ID, mark.Name
	}
	ring := tok.Focus
	if ring == ui.Transparent {
		ring = tok.Muted
	}
	b := ui.ButtonBase(c.Key("source-mark")).Size(44, 44).Center().
		Label("当前音源：" + mark.Name + "，切换音源").
		FocusRing(true).FocusRingColor(ring).FocusRingOffset(2)
	b.OnClick(func() { e.Do(scene.Action{Kind: scene.OpenSourceSheet}) })
	b.Children(func() {
		bg := ui.Transparent
		if b.Pressed() {
			bg = tok.Hover
		}
		plate := ui.Box(c).Size(32, 32).Radius(8).Center()
		plate.Background(plate.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
		plate.Children(func() {
			show := float32(1)
			if st.fromID != "" {
				show = float32(c.Now().Sub(st.at)) / float32(90*time.Millisecond)
				if show >= 1 {
					show, st.fromID, st.fromName = 1, "", ""
				} else {
					c.AnimationFrame()
				}
			}
			draw := func(id, name string, opacity float32) {
				if id == "" || e.SourceMark == nil {
					return
				}
				ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Center().Opacity(opacity).Children(func() {
					e.SourceMark(c, id, name, 18)
				})
			}
			draw(st.fromID, st.fromName, 1-show)
			draw(mark.ID, mark.Name, show)
		})
	})
	return b
}
