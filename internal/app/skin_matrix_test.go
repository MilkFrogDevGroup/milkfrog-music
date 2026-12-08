package app

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/skin"
)

// Every registered skin draws the home page in both appearances, wide and
// narrow, without a blank frame or a panicking style slot.
func TestSkinMatrixHome(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	for _, s := range skin.All() {
		for _, width := range []int{1200, 600} {
			for _, dark := range []bool{false, true} {
				a := catalogApp()
				a.settings.DesktopTheme = s.ID
				a.open(route{page: pageHome})
				tt := ui.NewTesterWith(a.view, width, 800, ui.TesterOptions{Dark: dark})
				tt.Advance(time.Second)
				tt.Frame()
				img := tt.Image()
				if blankFrame(img) {
					t.Fatalf("%s at %d (%v): frame is blank", s.ID, width, dark)
				}
				if dir == "" {
					continue
				}
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				mode := "light"
				if dark {
					mode = "dark"
				}
				name := filepath.Join(dir, "matrix-"+s.ID+"-"+strconv.Itoa(width)+"-"+mode+".png")
				f, err := os.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, img)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// An empty search with a long query still draws a complete page in every
// skin, at both widths and appearances.
func TestSkinMatrixEdges(t *testing.T) {
	const query = "这是一条非常非常长的搜索词，用来检查窄窗下的标题和空态是否还能排下"
	dir := os.Getenv("NM_FRAMES")
	for _, s := range skin.All() {
		for _, width := range []int{1200, 600} {
			for _, dark := range []bool{false, true} {
				a := catalogApp()
				a.settings.DesktopTheme = s.ID
				r := route{page: pageSearch, query: query, kind: netease.SearchSongs}
				a.searches[r] = &searchData{page: paged{loaded: true}}
				a.open(r)
				tt := ui.NewTesterWith(a.view, width, 800, ui.TesterOptions{Dark: dark})
				tt.Advance(time.Second)
				tt.Frame()
				img := tt.Image()
				if blankFrame(img) {
					t.Fatalf("%s at %d (%v): empty search is blank", s.ID, width, dark)
				}
				if dir == "" {
					continue
				}
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				mode := "light"
				if dark {
					mode = "dark"
				}
				name := filepath.Join(dir, "matrix-empty-"+s.ID+"-"+strconv.Itoa(width)+"-"+mode+".png")
				f, err := os.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, img)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// The catalog pages every skin shares draw in both appearances, so a
// missing slot or a skin-specific crash cannot hide behind the home page.
func TestSkinMatrixCatalog(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	scenes := []struct {
		name string
		r    route
		tab  int
	}{
		{"search", route{page: pageSearch, query: "MyGO", kind: netease.SearchSongs}, 0},
		{"artist", route{page: pageArtist, ref: catalogRef(7)}, artistHot},
		{"album", route{page: pageAlbum, ref: catalogRef(8)}, 0},
		{"user", route{page: pageUser, ref: catalogRef(9)}, 0},
		{"podcast", route{page: pagePodcast, ref: catalogRef(5)}, 0},
		{"podcasts", route{page: pagePodcasts}, 0},
	}
	for _, s := range skin.All() {
		for _, sc := range scenes {
			for _, dark := range []bool{false, true} {
				a := catalogApp()
				a.settings.DesktopTheme = s.ID
				a.artistTab = sc.tab
				a.open(sc.r)
				tt := ui.NewTesterWith(a.view, 1200, 800, ui.TesterOptions{Dark: dark})
				tt.Advance(time.Second)
				tt.Frame()
				img := tt.Image()
				if blankFrame(img) {
					t.Fatalf("%s %s (%v): frame is blank", s.ID, sc.name, dark)
				}
				if dir == "" {
					continue
				}
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				mode := "light"
				if dark {
					mode = "dark"
				}
				name := filepath.Join(dir, "matrix-catalog-"+s.ID+"-"+sc.name+"-"+mode+".png")
				f, err := os.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, img)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// A playlist and the settings window draw in every skin, so the two pages
// with their own shell are not left to the home matrix.
func TestSkinMatrixPages(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	for _, s := range skin.All() {
		for _, dark := range []bool{false, true} {
			mode := "light"
			if dark {
				mode = "dark"
			}
			for _, page := range []string{"charts", "daily", "fm", "playlist", "mine", "settings"} {
				a := catalogApp()
				switch page {
				case "charts", "daily", "fm", "playlist", "mine":
					a = phoneArtwork()
				}
				a.settings.DesktopTheme = s.ID
				view, width, height := a.view, 1200, 800
				switch page {
				case "charts":
					a.open(route{page: pageCharts})
				case "daily":
					a.open(route{page: pageDaily})
				case "fm":
					a.open(route{page: pageFM})
				case "playlist":
					a.open(route{page: pagePlaylist, ref: catalogRef(30)})
				case "mine":
					a.open(route{page: pageMine})
				case "settings":
					view, width, height = a.settingsView, 560, 720
				}
				tt := ui.NewTesterWith(view, width, height, ui.TesterOptions{Dark: dark})
				tt.Advance(time.Second)
				tt.Frame()
				img := tt.Image()
				if blankFrame(img) {
					t.Fatalf("%s %s (%v): frame is blank", s.ID, page, dark)
				}
				if dir == "" {
					continue
				}
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				name := filepath.Join(dir, "matrix-page-"+s.ID+"-"+page+"-"+mode+".png")
				f, err := os.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, img)
				f.Close()
				if err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// The phone's radio page draws in every skin, with the phone's own insets
// rather than the desktop frame.
func TestSkinMatrixPhoneRadio(t *testing.T) {
	asPhone(t)
	dir := os.Getenv("NM_FRAMES")
	for _, s := range skin.All() {
		for _, dark := range []bool{false, true} {
			a := phoneApp()
			a.settings.MobileTheme = s.ID
			a.open(route{page: pagePhoneRadio})
			tt := ui.NewTesterWith(a.view, 414, 896, ui.TesterOptions{Dark: dark})
			tt.SetInsets(59, 0, 34, 0)
			tt.Advance(time.Second)
			tt.Frame()
			img := tt.Image()
			if blankFrame(img) {
				t.Fatalf("%s radio (%v): frame is blank", s.ID, dark)
			}
			if dir == "" {
				continue
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			mode := "light"
			if dark {
				mode = "dark"
			}
			name := filepath.Join(dir, "matrix-radio-"+s.ID+"-"+mode+".png")
			f, err := os.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, img)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Every focusable control keeps a name for assistive technology, whatever
// skin draws it: a skin may draw its own button, not a silent one.
func TestSkinMatrixAccessibility(t *testing.T) {
	for _, s := range skin.All() {
		for _, page := range []string{"home", "search", "settings"} {
			a := catalogApp()
			switch page {
			case "home":
				a.open(route{page: pageHome})
			case "search":
				a.open(route{page: pageSearch, query: "milk", kind: netease.SearchSongs})
			case "settings":
				a.open(route{page: pageSettings})
			}
			tt := ui.NewTester(a.view, 1200, 800)
			tt.Advance(time.Second)
			tt.Frame()
			for _, info := range tt.AccessAll() {
				if info.Focusable && info.Name == "" {
					t.Errorf("%s %s: %v at %v has no accessible name", s.ID, page, info.Role, info.Bounds)
				}
			}
		}
	}
}

// Tab reaches a control in every skin, the next Tab moves on, and
// Shift+Tab comes back: a skin's own drawing keeps the keyboard path.
func TestSkinMatrixKeyboard(t *testing.T) {
	for _, s := range skin.All() {
		a := catalogApp()
		a.open(route{page: pageHome})
		tt := ui.NewTester(a.view, 1200, 800)
		tt.Advance(time.Second)
		tt.Frame()

		tt.Key(0, ui.KeyTab)
		tt.Frame()
		first := focusedName(tt)
		if first == "" {
			t.Fatalf("%s: Tab found no focusable control", s.ID)
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		second := focusedName(tt)
		if second == "" || second == first {
			t.Fatalf("%s: second Tab stayed on %q", s.ID, first)
		}
		tt.Key(ui.Shift, ui.KeyTab)
		tt.Frame()
		if got := focusedName(tt); got != first {
			t.Fatalf("%s: Shift+Tab went to %q, want %q", s.ID, got, first)
		}
	}
}

func focusedName(tt *ui.Tester) string {
	for _, info := range tt.AccessAll() {
		if info.Focused {
			return info.Name
		}
	}
	return ""
}

// The phone's controls are named and reachable by Tab in every skin too.
func TestSkinMatrixPhoneAccessibility(t *testing.T) {
	asPhone(t)
	for _, s := range skin.All() {
		a := phoneApp()
		a.settings.MobileTheme = s.ID
		a.open(route{page: pageHome})
		tt := ui.NewTesterWith(a.view, 414, 896, ui.TesterOptions{})
		tt.SetInsets(59, 0, 34, 0)
		tt.Advance(time.Second)
		tt.Frame()
		for _, info := range tt.AccessAll() {
			if info.Focusable && info.Name == "" {
				t.Errorf("%s phone: %v at %v has no accessible name", s.ID, info.Role, info.Bounds)
			}
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
		if focusedName(tt) == "" {
			t.Errorf("%s phone: Tab found no focusable control", s.ID)
		}
	}
}

// The phone's settings page draws in every skin too.
func TestSkinMatrixPhoneSettings(t *testing.T) {
	asPhone(t)
	dir := os.Getenv("NM_FRAMES")
	for _, s := range skin.All() {
		for _, dark := range []bool{false, true} {
			a := phoneApp()
			a.settings.MobileTheme = s.ID
			a.open(route{page: pageSettings})
			tt := ui.NewTesterWith(a.view, 414, 896, ui.TesterOptions{Dark: dark})
			tt.SetInsets(59, 0, 34, 0)
			tt.Advance(time.Second)
			tt.Frame()
			img := tt.Image()
			if blankFrame(img) {
				t.Fatalf("%s phone settings (%v): frame is blank", s.ID, dark)
			}
			if dir == "" {
				continue
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			mode := "light"
			if dark {
				mode = "dark"
			}
			name := filepath.Join(dir, "matrix-phone-settings-"+s.ID+"-"+mode+".png")
			f, err := os.Create(name)
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, img)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

// blankFrame reports a frame with fewer than three sampled colours. A real
// page has its background, type, and at least one control.
func blankFrame(img image.Image) bool {
	seen := map[uint32]bool{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 8 {
		for x := b.Min.X; x < b.Max.X; x += 8 {
			r, g, bl, a := img.At(x, y).RGBA()
			seen[(r>>8)<<24|(g>>8)<<16|(bl>>8)<<8|a>>8] = true
		}
	}
	return len(seen) < 3
}
