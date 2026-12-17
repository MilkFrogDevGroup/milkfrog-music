package app

import (
	"bytes"
	"image/png"
	"log"
	"math/rand/v2"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/sourceflags"
)

type sourceSwitchState struct {
	picker     *sourceflags.Picker
	choices    []source.SourceInfo
	page       int
	previous   source.SourceID
	pending    *sourceReveal
	returnHome bool
}

type sourceReveal struct {
	target          source.SourceID
	ink, background ui.Color
	cleanAt, start  time.Time
	capturing       bool
	home            *ui.Bitmap
}

func (s *sourceSwitchState) busy() bool { return s.picker != nil || s.pending != nil }
func (s *sourceSwitchState) covered(now time.Time) bool {
	return s.picker != nil && s.picker.Open && s.picker.Veil(now) >= 1
}

func (a *app) sourceSwitcher(c *ui.Context) {
	reg := source.DefaultRegistry()
	infos := reg.EnabledSources()
	id := reg.ActiveID()
	info, ok := sourceInfo(infos, id)
	if !ok {
		return
	}
	name := sourceDisplayName(info)
	tip := "当前音源：" + name
	if status := a.privateStatus[id]; status != "" {
		tip += " · " + status
	}
	right := float32(20)
	if a.drawsWindowControls() && !a.nowPlaying && !a.npOpen {
		right += 3*32 + 2*2 + 8
	}
	p := a.palette(c)
	now := c.Now()
	b := ui.ButtonBase(c.Key("source-switch")).Label(name).Role(ui.RoleRadio).Checked(true).Tooltip(tip).Absolute().Right(right).Top((a.topBar(c)-36)/2).Size(36, 36).Radius(10).Center().Cursor(ui.CursorPointer)
	if b.Hovered() {
		b.Background(p.Hover)
	}
	b.Children(func() { a.sourceMark(c, id, name, 25, p.Text, 1) })
	if b.Clicked() && !a.sourceSwitch.busy() {
		// Keep the built-ins on page one without reordering private libraries or changing user preferences.
		rank := func(id source.SourceID) int {
			switch id {
			case source.SourceLocal:
				return 0
			case source.SourceBilibili:
				return 1
			case source.SourceQQMusic:
				return 2
			}
			return 3
		}
		slices.SortStableFunc(infos, func(l, r source.SourceInfo) int { return rank(l.ID) - rank(r.ID) })
		if i := slices.IndexFunc(infos, func(info source.SourceInfo) bool { return info.ID == source.SourceNetEase }); i >= 0 {
			center := (min(len(infos), sourceflags.Limit) - 1) / 2
			netease := infos[i]
			infos = slices.Insert(slices.Delete(infos, i, i+1), center, netease)
		}
		a.sourceSwitch = sourceSwitchState{choices: infos, previous: id}
		for i, entry := range infos {
			if entry.ID == id {
				a.flagPage(now, i/sourceflags.Limit)
				break
			}
		}
	}
}

func (a *app) flagPage(now time.Time, page int) {
	st := &a.sourceSwitch
	first := page * sourceflags.Limit
	items := []sourceflags.Item{}
	current := -1
	for i, info := range st.choices[first:min(first+sourceflags.Limit, len(st.choices))] {
		id := info.ID
		if id == st.previous {
			current = i
		}
		sub, ink := sourceflags.Theme(string(id))
		var logo ui.ImageSource
		if bitmap := a.sourceBitmap(id); bitmap != nil {
			logo = bitmap
		} else if art := sourceLogos[id].svg; art != nil {
			logo = art
		}
		item := sourceflags.Item{Name: sourceDisplayName(info), Sub: sub, Ink: ink, Logo: logo}
		if id == source.SourceBilibili {
			item.RestTint = .58
		}
		items = append(items, item)
	}
	st.page = page
	st.picker = sourceflags.New(items, rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())))
	st.picker.Current = current
	st.picker.Toggle(now)
}

// Navigate before building any list: resetting the catalog during layout invalidates its rows.
func (a *app) advanceSourceSwitch(c *ui.Context) {
	st := &a.sourceSwitch
	if st.returnHome {
		st.returnHome = false
		if source.DefaultRegistry().ActiveID() != st.previous {
			*st = sourceSwitchState{}
			return
		}
		// Return under the retracting cloth, never use the picker or a detail page as history.
		home := sourceDefaultPage(st.previous)
		if a.route != home {
			a.open(home)
		}
		a.pageScroll, a.trackList = ui.ScrollState{}, ui.ListState{}
	}
	tr := st.pending
	if st.picker != nil || tr == nil {
		return
	}
	now := c.Now()
	if tr.home == nil {
		if tr.capturing {
			return
		}
		// Present a clean, unmasked frame before asking the window for its own content.
		if tr.cleanAt.IsZero() {
			tr.cleanAt = now
			tr.background = a.palette(c).BG
		}
		if now.Equal(tr.cleanAt) {
			c.AnimationFrame()
			return
		}
		tr.capturing = true
		if a.win == nil {
			a.finishSourceCapture(tr, nil)
			c.AnimationFrame()
			return
		}
		win := a.win
		go func() {
			data, err := win.CapturePage()
			var shot *ui.Bitmap
			if err == nil {
				img, e := png.Decode(bytes.NewReader(data))
				err = e
				if err == nil {
					shot = ui.NewBitmap(img)
				}
			}
			if err != nil {
				log.Printf("source home capture: %v", err)
			}
			a.post(func() { a.finishSourceCapture(tr, shot) })
		}()
		return
	}
}

func (a *app) sourceOverlay(c *ui.Context) {
	st := &a.sourceSwitch
	now := c.Now()
	if d := st.picker; d != nil {
		if !d.Open && d.Veil(now) == 0 {
			st.picker = nil
			st.choices = nil
			c.AnimationFrame()
			return
		}
		dismiss := func() {
			if d.Open && st.picker == d {
				d.Toggle(now)
			}
		}
		choose := func(i int) {
			if !d.Open || st.picker != d {
				return
			}
			id := st.choices[st.page*sourceflags.Limit+i].ID
			dismiss()
			if id != st.previous {
				st.pending = &sourceReveal{target: id, ink: d.Sources[i].Ink}
			}
			st.returnHome = true
		}
		d.Overlay(c, choose, dismiss, st.page, (len(st.choices)+sourceflags.Limit-1)/sourceflags.Limit, func(page int) {
			if st.picker == d && d.Open {
				a.flagPage(now, page)
			}
		})
		return
	}
	tr := st.pending
	if tr == nil {
		return
	}
	if tr.home == nil {
		return
	}
	if tr.start.IsZero() {
		tr.start = now
	}
	t := sourceflags.Phase(now, tr.start, sourceflags.WipeDuration)
	if t >= 1 || source.DefaultRegistry().ActiveID() != tr.target {
		*st = sourceSwitchState{}
		c.AnimationFrame()
		return
	}
	c.AnimationFrame()
	sourceflags.Reveal(c, tr.home, tr.background, tr.ink, t)
}

// A late capture must not apply a previous choice over a new catalog or navigation.
func (a *app) finishSourceCapture(tr *sourceReveal, shot *ui.Bitmap) {
	st := &a.sourceSwitch
	if st.pending != tr || st.picker != nil || tr.home != nil {
		return
	}
	reg := source.DefaultRegistry()
	if reg.ActiveID() != st.previous || a.route != sourceDefaultPage(st.previous) || !sourceInfosHave(reg.EnabledSources(), tr.target) {
		*st = sourceSwitchState{}
		return
	}
	a.switchMusicSource(tr.target)
	if reg.ActiveID() != tr.target {
		*st = sourceSwitchState{}
		return
	}
	if home := sourceDefaultPage(tr.target); a.route != home {
		a.show(home)
	}
	if shot == nil {
		*st = sourceSwitchState{}
		return
	}
	tr.home = shot
}
