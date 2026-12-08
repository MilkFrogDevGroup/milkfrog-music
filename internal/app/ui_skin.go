package app

import (
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/skin/classic"
	"milkfrog-music/internal/source"
	// The MilkFrog skin registers itself as its package loads, and its id is
	// the default both layouts start with.
	"milkfrog-music/internal/skin/milk"
)

// defaultSkin is the look both layouts show until the listener picks another:
// the MilkFrog skin the app ships with.
const defaultSkin = milk.ID

// skinOf is the skin this platform shows: the desktop and the phone each
// keep their own choice, and a settings file that never chose holds the
// default.
func (a *app) skinOf() skin.Skin {
	id := a.settings.DesktopTheme
	if phone {
		id = a.settings.MobileTheme
	}
	if id == "" {
		id = defaultSkin
	}
	return skin.Lookup(id)
}

// shell is the frame the chosen skin draws the pages in, merged over the
// app's own so a skin overrides only what it changes.
func (a *app) shell() skin.Shell {
	return skin.MergeShell(skin.DefaultShell(), a.skinOf().Shell)
}

// traits is what this platform gives the window, which the layout asks about
// instead of the system's name.
func (a *app) traits() skin.PlatformTraits {
	if phone {
		return skin.PlatformTraits{SafeArea: true}
	}
	if runtime.GOOS == "darwin" {
		return skin.PlatformTraits{SystemTitleBar: true, TitleBarEdge: true, CommandKey: true}
	}
	return skin.PlatformTraits{WindowButtons: true}
}

// fontFamilies is what the platform can set text in, read once: the first
// call asks the system and takes tens of milliseconds.
var fontFamilies = sync.OnceValue(func() []string {
	families := ui.FontFamilies()
	names := make([]string, len(families))
	for i, f := range families {
		names[i] = f.Name
	}
	return names
})

// abilities resolves the skin's capabilities against what this window has:
// a blurred surface where the platform draws material, the desktop's accent
// where the skin follows it, and a font family the skin asked for.
func (a *app) abilities(c *ui.Context) skin.Abilities {
	s := a.skinOf()
	prefs := c.Preferences()
	material := skin.Solid
	if !prefs.ReduceTransparency {
		material = skin.Translucent
		if c.Vibrancy() {
			material = skin.Blurred
		}
	}
	platform := skin.PlatformCapabilities{Material: material, Accent: prefs.Accent}
	if len(s.Capabilities.Fonts) > 0 {
		platform.Fonts = fontFamilies()
	}
	return s.Abilities(platform)
}

// env is what a style draws with: this context, the chosen skin's colours,
// the platform's layout and the few primitives only the app owns.
func (a *app) env(c *ui.Context) *skin.Env {
	platform := skin.Desktop
	if phone {
		platform = skin.Phone
	}
	s := a.skinOf()
	return &skin.Env{
		Context:        c,
		Tokens:         a.tokens(c.Theme()),
		Type:           s.Type,
		Shape:          s.Shape,
		Motion:         s.Motion,
		Platform:       platform,
		Traits:         a.traits(),
		Abilities:      a.abilities(c),
		PaintsSurfaces: s.PaintsSurfaces(),
		Style:          a.styleOf(),
		Shell:          a.shell(),
		Icon:           func(i skin.Icon) *ui.SVG { return iconFor(s, i) },
		SourceMark: func(c *ui.Context, id, name string, size float32) ui.Element {
			return sourceMark(c, source.SourceID(id), name, size, a.palette(c).Text, 1)
		},
		PlayIcon: playPause,
		Cover:    func(c *ui.Context, cov skin.Cover, radius ...float32) { a.coverFill(c, cov.URL, cov.PX, radius...) },
		Backdrop: func(c *ui.Context, box ui.Element, url string) float32 {
			return artIn(box, backdrop(a.art.get(artworkSize(url, 600), true)))
		},
		BackdropArt: func(c *ui.Context, url string, radius, in float32) {
			artImage(c, backdrop(a.art.get(artworkSize(url, 600), true)), radius, in)
		},
		DailyArt: func(c *ui.Context, now time.Time, size float32) { a.dailyArt(c, now, size) },
		Thumb: func(c *ui.Context, cov skin.Cover, size, radius float32) ui.Element {
			return a.cover(c, cov.URL, cov.PX, size, radius)
		},
		Account: a.accountRow,
		PhoneMiniCover: func(c *ui.Context, cov skin.Cover) ui.Element {
			return a.phoneMiniCover(c, cov.URL)
		},
	}
}

// styleOf is the chosen skin's drawing over the classic one, which fills
// the parts the skin leaves alone.
func (a *app) styleOf() skin.Style {
	return skin.Merge(classic.Default(), a.skinOf().Style)
}

// pages is the chosen skin's composition of the pages, over the classic
// one, which fills the pages the skin leaves alone.
func (a *app) pages() skin.Pages {
	return skin.MergePages(classic.DefaultPages(), a.skinOf().Pages)
}

// iconFor is the artwork a style names: the skin's own when it replaces
// that icon, otherwise the app's.
func iconFor(s skin.Skin, i skin.Icon) *ui.SVG {
	if svg := s.Icons[i]; svg != nil {
		return svg
	}
	return appIcon(i)
}

// appIcon is the artwork a style names. The skins draw with the app's
// icons unless they replace them.
func appIcon(i skin.Icon) *ui.SVG {
	switch i {
	case skin.IconPlay:
		return iconPlay
	case skin.IconPause:
		return iconPause
	case skin.IconNote:
		return iconNote
	case skin.IconHeadset:
		return iconHeadset
	case skin.IconSearch:
		return iconSearch
	case skin.IconMore:
		return iconMore
	case skin.IconPlus:
		return iconPlus
	case skin.IconCheck:
		return iconCheck
	case skin.IconDownload:
		return iconDownload
	case skin.IconDaily:
		return iconDaily
	case skin.IconRadio:
		return iconRadio
	case skin.IconCharts:
		return iconCharts
	case skin.IconSettings:
		return iconSettings
	case skin.IconForward:
		return iconForward
	case skin.IconPrev:
		return iconPrev
	case skin.IconNext:
		return iconNext
	case skin.IconShuffle:
		return iconShuffle
	case skin.IconRepeat:
		return iconRepeat
	case skin.IconRepeatOne:
		return iconRepeat1
	case skin.IconDown:
		return iconDown
	case skin.IconComment:
		return iconComment
	case skin.IconQueue:
		return iconQueue
	case skin.IconExpand:
		return iconExpand
	case skin.IconCollapse:
		return iconCollapse
	case skin.IconTrash:
		return iconTrash
	case skin.IconGrip:
		return iconGrip
	case skin.IconBack:
		return iconBack
	case skin.IconHeart:
		return iconHeart
	case skin.IconHeartFill:
		return iconHeartFill
	case skin.IconVolume:
		return iconVolume
	case skin.IconVolumeLow:
		return iconVolumeLow
	case skin.IconMute:
		return iconMute
	case skin.IconX:
		return iconX
	case skin.IconThumb:
		return iconThumb
	}
	return nil
}

// tokens is what the chosen skin looks like in t's appearance.
func (a *app) tokens(t *ui.Theme) skin.Tokens {
	s := a.skinOf()
	tok := s.Tokens(t)
	if phone && s.KeepsMaterial {
		// The phone paints its own surfaces, so a skin that keeps the
		// platform's shows the platform's accent rather than the desktop's.
		// Keep the role in step: Apply writes the roles after the legacy
		// fields, so an accent left only on Accent would lose to Primary.
		tok.Accent, tok.OnAccent, tok.Selected = t.Accent, t.AccentText, t.Accent
		tok.Roles.Primary, tok.Roles.OnPrimary = t.Accent, t.AccentText
	}
	return tok
}

// palette is the chosen skin's tokens in c's appearance: what a view reads
// instead of holding colors between frames.
func (a *app) palette(c *ui.Context) skin.Tokens { return a.tokens(c.Theme()) }

// paintTheme puts the chosen skin on t, every surface or only the accent,
// and returns the tokens the views read.
func (a *app) paintTheme(t *ui.Theme) skin.Tokens {
	s := a.skinOf()
	tok := a.tokens(t)
	if phone || !s.KeepsMaterial {
		tok.Apply(t)
	} else {
		tok.Tint(t)
	}
	s.Type.ApplyTheme(t)
	return tok
}

// applyAbilitiesFont uses the family the skin's capabilities negotiated when
// the skin did not name one in its type scale. An explicit Type.Family wins.
func (a *app) applyAbilitiesFont(c *ui.Context, t *ui.Theme) {
	if a.skinOf().Type.Family != "" {
		return
	}
	if f := a.abilities(c).Font; f != "" {
		t.Font = f
	}
}

// The yellow accent is a fill, not a legible text color on cream, so a row it
// tints takes the skin's selected color instead.
func (a *app) selectedText(c *ui.Context) ui.Color { return a.palette(c).Selected }

// themePicker offers the registered skins, each drawn in its own colors.
// The choice persists separately for each layout.
func (a *app) themePicker(c *ui.Context) {
	// The settings window draws itself before the main one in tests, and it
	// must not inherit a stale palette: derive the tokens from its own theme.
	p := a.tokens(c.Theme())
	ui.Row(c).FillWidth().Padding(6, 12, 12, 12).Gap(10).Children(func() {
		for _, s := range skin.All() {
			on := s.ID == a.skinOf().ID
			bg, border := p.BG, p.Hairline
			if on {
				border = p.Accent
			}
			preview := s.Tokens(c.Theme())
			ui.ButtonBase(c.Key(s.ID)).Label(s.Name+"主题").Checked(on).Column().Grow(1).Basis(0).MinWidth(0).Padding(12).Gap(10).Radius(17).Background(bg).Border(1, border).OnClick(func() {
				if phone {
					a.settings.MobileTheme = s.ID
				} else {
					a.settings.DesktopTheme = s.ID
				}
				a.themeChanged()
			}).Children(func() {
				ui.Row(c).FillWidth().Height(52).Radius(12).Background(preview.BG).PaddingX(10).AlignItems(ui.Center).Gap(5).Children(func() {
					if s.Icon != nil {
						ui.Image(c, s.Icon).Size(38, 26).Shrink(0)
					} else {
						ui.Box(c).Size(34, 34).Shrink(0).Radius(17).Background(preview.Accent).Center().Children(func() { ui.Icon(c, iconNote).Size(20, 20).TextColor(preview.OnAccent) })
					}
					ui.Column(c).Grow(1).Gap(5).Children(func() {
						ui.Box(c).FillWidth().Height(6).Radius(3).Background(preview.Text.Alpha(.55))
						ui.Box(c).Width(24).Height(5).Radius(3).Background(preview.Selected.Alpha(.65))
					})
				})
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, s.Name).FontSize(14).FontWeight(700)
					ui.Spacer(c)
					if on {
						ui.Icon(c, iconCheck).Size(17, 17).TextColor(p.Selected)
					}
				})
				ui.Text(c, s.Hint).FontSize(10).SingleLine().TextColor(p.Muted)
			})
		}
	})
}
