package app

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/skin/classic"
	// The MilkFrog skin registers itself as its package loads, and its id is
	// the default both layouts start with.
	"milkfrog-music/internal/skin/milk"
	"milkfrog-music/internal/skin/skinfile"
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

// windowBlur is the system material behind the app's windows for the chosen
// skin. The built-in native skin keeps its sidebar material; an external
// skin names its own, or leaves it off; auto picks the platform's blur.
func (a *app) windowBlur() mygo.Vibrancy {
	if phone {
		return mygo.VibrancyNone
	}
	return windowBlurFor(a.skinOf().WindowBlur, runtime.GOOS)
}

// windowBlurFor resolves a skin's WindowBlur value for a platform. macOS
// blurs with the under-window material and Windows 11 with Acrylic; Linux
// and the phones have no window material to draw.
func windowBlurFor(blur, goos string) mygo.Vibrancy {
	switch blur {
	case "", "none":
		return mygo.VibrancyNone
	case skin.WindowBlurAuto:
		switch goos {
		case "darwin":
			return mygo.VibrancyUnderWindow
		case "windows":
			return mygo.VibrancyAcrylic
		}
		return mygo.VibrancyNone
	}
	switch goos {
	case "darwin", "windows":
		return mygo.Vibrancy(blur)
	}
	return mygo.VibrancyNone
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
	e := &skin.Env{
		Context:        c,
		Tokens:         a.palette(c),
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
		PlayIcon:       playPause,
		Cover:          func(c *ui.Context, cov skin.Cover, radius ...float32) { a.coverFill(c, cov.URL, cov.PX, radius...) },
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
	if a.settings.ProMode {
		e.ToggleEffects = a.toggleEffectsOn
	}
	return e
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
func (a *app) palette(c *ui.Context) skin.Tokens { return a.tokensFor(c, c.Theme()) }

// tokensFor is the chosen skin's tokens as c can show them. A skin's
// translucent surfaces reach the screen only when the windows have an alpha
// channel and the listener has not asked the system to reduce transparency;
// otherwise they are drawn opaque.
func (a *app) tokensFor(c *ui.Context, t *ui.Theme) skin.Tokens {
	tok := a.tokens(t)
	if !a.windowAlpha || (c != nil && c.Preferences().ReduceTransparency) {
		return tok.OpaqueSurfaces()
	}
	return tok
}

// paintTheme puts the chosen skin on t, every surface or only the accent,
// and returns the tokens the views read.
func (a *app) paintTheme(c *ui.Context, t *ui.Theme) skin.Tokens {
	s := a.skinOf()
	tok := a.tokensFor(c, t)
	// A skin made of colour sets comes without the platform's light or dark
	// flag; its colours are legible on the one it was built for.
	t.Dark = tok.Dark
	if phone || !s.KeepsMaterial {
		tok.Apply(t)
	} else {
		tok.Tint(t)
	}
	s.Type.ApplyTheme(t)
	return tok
}

// skinsDir is where listeners drop external skins:
// ~/.config/milkfrog-music/skin/*.toml, on a Mac as on Linux.
func skinsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "milkfrog-music", "skin"), nil
}

// cleanSkinDir expands a leading ~ and returns a cleaned absolute path, or
// empty when the value names no folder.
func cleanSkinDir(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	if dir == "~" || strings.HasPrefix(dir, "~/") || strings.HasPrefix(dir, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, dir[1:])
		}
	}
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return filepath.Clean(dir)
}

// normalizeSkinDirs trims, cleans and dedupes configured extra folders and
// drops the default folder when it was listed too.
func normalizeSkinDirs(in []string) []string {
	var out []string
	seen := map[string]bool{}
	def, _ := skinsDir()
	for _, raw := range in {
		dir := cleanSkinDir(raw)
		if dir == "" || dir == def || seen[dir] {
			continue
		}
		seen[dir] = true
		out = append(out, dir)
	}
	return out
}

// externalSkinDirs lists the folders read for external skins: the default
// one first, then the listener's extra folders. Earlier folders win when two
// offer the same skin id.
func (a *app) externalSkinDirs() []string {
	var dirs []string
	if dir, err := skinsDir(); err == nil {
		dirs = append(dirs, dir)
	} else {
		log.Printf("skins: %v", err)
	}
	return append(dirs, a.settings.SkinDirs...)
}

// loadExternalSkins reads dirs and swaps in what they offer, in place of what
// an earlier read found. A file that cannot be used is logged and skipped;
// the built-in skins and the other files stay.
func (a *app) loadExternalSkins(dirs ...string) []error {
	list, problems := skinfile.LoadDirs(dirs)
	skin.ReplaceExternal(list)
	for _, err := range problems {
		log.Printf("skins: %v", err)
	}
	return problems
}

// stopExternalSkins ends the current watch and makes any reload it already
// queued a no-op, so a callback from old folders cannot overwrite newer state.
func (a *app) stopExternalSkins() {
	a.skinWatchGen++
	if a.stopSkinWatch != nil {
		a.stopSkinWatch()
		a.stopSkinWatch = nil
	}
}

// watchExternalSkins reloads the external skins and repaints the windows on
// the UI thread whenever a file in dirs is added, rewritten, removed or
// renamed. The file reads happen on the watcher's goroutine.
func (a *app) watchExternalSkins(dirs ...string) {
	a.stopExternalSkins()
	a.skinWatchGen++
	gen := a.skinWatchGen
	dirs = slices.Clone(dirs)
	stop, err := skinfile.WatchDirs(dirs, func() {
		list, problems := skinfile.LoadDirs(dirs)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			if gen != a.skinWatchGen {
				return
			}
			skin.ReplaceExternal(list)
			for _, err := range problems {
				log.Printf("skins: %v", err)
			}
			a.skinReloaded()
		})
	})
	if err != nil {
		log.Printf("skins: watching %s: %v", strings.Join(dirs, ", "), err)
		return
	}
	a.stopSkinWatch = stop
}

// addSkinDirectory adds an extra skin folder and makes it take effect now.
func (a *app) addSkinDirectory(dir string) {
	dir = cleanSkinDir(dir)
	if dir == "" {
		return
	}
	if def, err := skinsDir(); err == nil && dir == def {
		return
	}
	if slices.Contains(a.settings.SkinDirs, dir) {
		return
	}
	a.settings.SkinDirs = append(a.settings.SkinDirs, dir)
	a.skinDirsChanged()
}

// removeSkinDirectory forgets an extra skin folder; a skin it alone offered
// falls back when it was selected.
func (a *app) removeSkinDirectory(i int) {
	if i < 0 || i >= len(a.settings.SkinDirs) {
		return
	}
	a.settings.SkinDirs = slices.Delete(a.settings.SkinDirs, i, i+1)
	a.skinDirsChanged()
}

// skinDirsChanged saves the extra folders, reloads the offered skins and
// restarts the watch on the new set.
func (a *app) skinDirsChanged() {
	a.settings.save()
	dirs := a.externalSkinDirs()
	a.loadExternalSkins(dirs...)
	if a.win != nil {
		a.watchExternalSkins(dirs...)
	}
	a.skinReloaded()
}

// pickSkinDirectory lets the listener choose an extra skin folder.
func (a *app) pickSkinDirectory() {
	win := a.settingsWin
	if win == nil {
		win = a.win
	}
	go func() {
		dir, err := library.PickDirectory(win, "选择皮肤文件夹")
		a.post(func() {
			switch {
			case err != nil:
				a.toast = "目录选择失败：" + err.Error()
			case dir != "":
				a.addSkinDirectory(dir)
			}
		})
	}()
}

// skinReloaded brings the open windows in line with the skins now offered:
// the shell's background follows the selected one, and every window repaints.
func (a *app) skinReloaded() {
	a.syncShellBackgrounds()
	a.redraw()
	a.invalidateSettings()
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
	p := a.palette(c)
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
