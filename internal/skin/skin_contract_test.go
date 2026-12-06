package skin_test

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/skin/classic"
	_ "milkfrog-music/internal/skin/milk"
)

// Every skin's words stay legible on its own surfaces, in both appearances:
// a skin that tints a background too close to its text fails here rather
// than in a screenshot nobody compares.
func TestSkinTextContrast(t *testing.T) {
	for _, s := range skin.All() {
		for _, c := range []struct {
			name string
			tok  skin.Tokens
		}{{"light", s.Light}, {"dark", s.Dark}} {
			if r := contrast(c.tok.Text, c.tok.BG); r < 4.5 {
				t.Errorf("%s %s: text on the background is %.1f:1, want at least 4.5", s.ID, c.name, r)
			}
			if r := contrast(c.tok.Muted, c.tok.BG); r < 3 {
				t.Errorf("%s %s: muted text is %.1f:1, want at least 3", s.ID, c.name, r)
			}
			if r := contrast(c.tok.Text, c.tok.Sheet); r < 4.5 {
				t.Errorf("%s %s: text on a sheet is %.1f:1, want at least 4.5", s.ID, c.name, r)
			}
			if r := contrast(c.tok.Muted, c.tok.Sheet); r < 3 {
				t.Errorf("%s %s: muted text on a sheet is %.1f:1, want at least 3", s.ID, c.name, r)
			}
			if r := contrast(c.tok.OnAccent, c.tok.Accent); r < 3 {
				t.Errorf("%s %s: text on the accent is %.1f:1, want at least 3", s.ID, c.name, r)
			}
		}
	}
}

// A focus ring is part of the palette: it is wide enough to see and stands
// off both the page and a sheet by at least 3:1.
func TestSkinFocusRingIsVisible(t *testing.T) {
	for _, s := range skin.All() {
		for _, c := range []struct {
			name string
			tok  skin.Tokens
		}{{"light", s.Light.Resolve()}, {"dark", s.Dark.Resolve()}} {
			if c.tok.FocusRingWidth <= 0 {
				t.Errorf("%s %s: focus ring width is %v", s.ID, c.name, c.tok.FocusRingWidth)
			}
			if r := contrast(c.tok.Focus, c.tok.BG); r < 3 {
				t.Errorf("%s %s: focus ring on the background is %.1f:1, want at least 3", s.ID, c.name, r)
			}
			if r := contrast(c.tok.Focus, c.tok.Sheet); r < 3 {
				t.Errorf("%s %s: focus ring on a sheet is %.1f:1, want at least 3", s.ID, c.name, r)
			}
		}
	}
}

// Every skin draws every style part once merged, or a view would call nil.
// The brand row is the exception: a skin without one shows none.
func TestStyleMergesEveryPart(t *testing.T) {
	base := classic.Default()
	for _, s := range skin.All() {
		m := skin.Merge(base, s.Style)
		parts := []struct {
			name    string
			missing bool
		}{
			{"SearchField", m.SearchField == nil}, {"NavItem", m.NavItem == nil},
			{"Heading", m.Heading == nil}, {"Section", m.Section == nil},
			{"PlayButton", m.PlayButton == nil}, {"PlaylistCard", m.PlaylistCard == nil},
			{"ChartCard", m.ChartCard == nil}, {"TrackRow", m.TrackRow == nil},
			{"Like", m.Like == nil}, {"Menu", m.Menu == nil},
			{"Scrubber", m.Scrubber == nil}, {"PlayerVolume", m.PlayerVolume == nil},
			{"NowPlayingVolume", m.NowPlayingVolume == nil},
			{"Collection", m.Collection == nil}, {"TrackHeading", m.TrackHeading == nil},
			{"Segmented", m.Segmented == nil}, {"ArtistCard", m.ArtistCard == nil},
			{"AlbumCard", m.AlbumCard == nil}, {"UserRow", m.UserRow == nil},
			{"PodcastRow", m.PodcastRow == nil}, {"Empty", m.Empty == nil},
			{"PodcastHeader", m.PodcastHeader == nil}, {"Program", m.Program == nil},
			{"UserHeader", m.UserHeader == nil}, {"MineRow", m.MineRow == nil},
			{"PlaylistRow", m.PlaylistRow == nil},
			{"SettingsBody", m.SettingsBody == nil},
			{"SettingsGroup", m.SettingsGroup == nil}, {"SettingsRow", m.SettingsRow == nil},
			{"SettingsLink", m.SettingsLink == nil}, {"PlayerBar", m.PlayerBar == nil},
			{"NowPlaying", m.NowPlaying == nil}, {"Queue", m.Queue == nil},
			{"Lyrics", m.Lyrics == nil}, {"Stage", m.Stage == nil}, {"Wall", m.Wall == nil},
			{"Dialog", m.Dialog == nil}, {"Popover", m.Popover == nil},
			{"Toast", m.Toast == nil}, {"PhoneSheet", m.PhoneSheet == nil},
		}
		for _, p := range parts {
			if p.missing {
				t.Errorf("%s: %s is nil after Merge", s.ID, p.name)
			}
		}
	}
}

// A new design language can start with colours alone: a skin with no
// parts, pages or shell still draws the classic frame, so it changes only
// its own package.
func TestTokensOnlySkinFallsBackToClassic(t *testing.T) {
	s := skin.Skin{ID: "paper", Name: "Paper"}
	style := skin.Merge(classic.Default(), s.Style)
	if style.SearchField == nil || style.PhoneSheet == nil {
		t.Fatal("a token-only skin left a style part nil")
	}
	pages := skin.MergePages(classic.DefaultPages(), s.Pages)
	if pages.Home == nil || pages.Phone == nil {
		t.Fatal("a token-only skin left a page nil")
	}
	shell := skin.MergeShell(skin.DefaultShell(), s.Shell)
	if shell.SidebarWidth <= 0 || shell.Window == "" {
		t.Fatalf("a token-only skin left the shell at %+v", shell)
	}
}

// Every skin's pages resolve once merged too, so opening one never calls a
// nil renderer. A skin without its own pages shows the classic ones.
func TestPagesMergeEveryPage(t *testing.T) {
	base := classic.DefaultPages()
	for _, s := range skin.All() {
		m := skin.MergePages(base, s.Pages)
		pages := []struct {
			name    string
			missing bool
		}{
			{"Desktop", m.Desktop == nil},
			{"Home", m.Home == nil},
			{"Charts", m.Charts == nil},
			{"Podcasts", m.Podcasts == nil},
			{"Podcast", m.Podcast == nil},
			{"User", m.User == nil},
			{"Daily", m.Daily == nil},
			{"FM", m.FM == nil},
			{"Artist", m.Artist == nil},
			{"Album", m.Album == nil},
			{"Playlist", m.Playlist == nil},
			{"Results", m.Results == nil},
			{"Mine", m.Mine == nil},
			{"Settings", m.Settings == nil},
			{"Phone", m.Phone == nil},
			{"PhoneHome", m.PhoneHome == nil},
			{"PhoneNowPlaying", m.PhoneNowPlaying == nil},
			{"PhoneCover", m.PhoneCover == nil},
			{"PhoneLyrics", m.PhoneLyrics == nil},
		}
		for _, p := range pages {
			if p.missing {
				t.Errorf("%s: %s is nil after MergePages", s.ID, p.name)
			}
		}
	}
}

// Every skin resolves a complete shell, so a skin that overrides one size
// never leaves the rest of the window at zero.
func TestShellMergesEverySize(t *testing.T) {
	base := skin.DefaultShell()
	for _, s := range skin.All() {
		m := skin.MergeShell(base, s.Shell)
		for name, v := range map[string]float32{
			"SidebarWidth": m.SidebarWidth,
			"PlayerHeight": m.PlayerHeight,
			"PageGap":      m.PageGap,
			"TopBarHeight": m.TopBarHeight,
			"TopEdge":      m.TopEdge,
		} {
			if v <= 0 {
				t.Errorf("%s: %s is %v after MergeShell", s.ID, name, v)
			}
		}
		if m.Window == "" || m.SettingsWindow == "" {
			t.Errorf("%s: window colours are %q / %q after MergeShell", s.ID, m.Window, m.SettingsWindow)
		}
	}
}

// contrast is the WCAG ratio between two opaque colours.
func contrast(a, b ui.Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(c ui.Color) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}
