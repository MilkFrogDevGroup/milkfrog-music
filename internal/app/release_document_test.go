package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// An extensionless HTTPS image must play as a GIF, not a still of its first frame.
func TestReleaseAnimatedAttachment(t *testing.T) {
	a := image.NewPaletted(image.Rect(0, 0, 8, 8), color.Palette{color.Black, color.White})
	b := image.NewPaletted(a.Rect, a.Palette)
	b.Pix[0] = 1
	var buf bytes.Buffer
	if err := gif.EncodeAll(&buf, &gif.GIF{Image: []*image.Paletted{a, b}, Delay: []int{10, 20}}); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(buf.Bytes()) }))
	defer srv.Close()
	client := noteClient
	noteClient = srv.Client()
	defer func() { noteClient = client }()
	bmp, p, err := loadNoteImage(context.Background(), srv.URL+"/asset")
	if err != nil {
		t.Fatal(err)
	}
	if p == nil || bmp != nil {
		t.Fatal("animation replaced by a still")
	}
	defer p.Close()
	if !p.Loop() || !p.Playing() {
		t.Fatal("animation is idle")
	}
	if noteGIFBudget(buf.Bytes()[:buf.Len()-2]) {
		t.Fatal("truncated GIF passed preflight")
	}
}

// Long release notes scroll without carrying their update action off screen.
func TestReleaseNotesScroll(t *testing.T) {
	a, _, opened := promptApp(t, "0.4.0", time.Unix(1800000000, 0))
	tt := phoneFrame(a)
	promptCheck(a)
	a.release.notes = "## 更新说明\n\n![顶部标记](file:///no-image)\n\n" + strings.Repeat("- 保持当前位置，继续浏览更新内容。\n", 55) + "\n![示例](file:///not-loaded)"
	tt.Advance(time.Second)
	tt.Frame()
	btn, ok := tt.Find("更新")
	if !ok {
		t.Fatal("long notes pushed action out of dialog")
	}
	before, ok := tt.Find("顶部标记")
	if !ok {
		t.Fatal("no scroll anchor")
	}
	x, y := btn.X+btn.W/2, btn.Y-90
	tt.Wheel(x, y, 0, 2600)
	tt.Advance(time.Second)
	tt.Frame()
	after, visible := tt.Find("顶部标记")
	if visible && after.Y >= before.Y {
		t.Fatal("wheel did not move release notes")
	}
	if footer, ok := tt.Find("更新"); !ok || footer != btn {
		t.Fatal("scroll displaced the update action")
	}
	if err := tt.Click("更新"); err != nil || *opened != a.release.url {
		t.Fatalf("fixed update action: %v %s", err, *opened)
	}
}

// Save pressed endpoints and midpoint on both retained tabs for visual review.
func TestPhoneSeekStopFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES for visual review")
	}
	asPhone(t)
	for _, lyrics := range []bool{false, true} {
		a := phoneApp()
		a.phoneNow.lyrics = lyrics
		tt := ui.NewTester(func(c *ui.Context) {
			c.Root().Background(ui.Hex("#453e35"))
			a.phoneNowShell(c, false, nil, func(c *ui.Context) { a.phonePlayerPages(c, a.pl.Current(), nil, true, false) })
		}, 414, 896)
		tt.Advance(time.Second)
		n, ok := tt.AccessByRole(ui.RoleSlider, "播放进度")
		if !ok {
			t.Fatal("no slider")
		}
		b := n.Bounds
		for _, pct := range []int{0, 50, 100} {
			x := b.X + 13 + (b.W-26)*float32(pct)/100
			y := b.Y + b.H/2
			tt.FingerDown(x, y)
			tt.Advance(time.Second)
			tt.Frame()
			f, err := os.Create(filepath.Join(dir, fmt.Sprintf("seek-%t-%03d.png", lyrics, pct)))
			if err != nil {
				t.Fatal(err)
			}
			err = png.Encode(f, tt.Image())
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			tt.FingerUp(x, y)
			tt.Frame()
		}
	}
}

// Removing the release dialog must cancel in-flight media, including an inline reference amid text.
func TestClosingReleaseCancelsMedia(t *testing.T) {
	started, stopped := make(chan struct{}), make(chan struct{})
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(started); <-r.Context().Done(); close(stopped) }))
	defer srv.Close()
	old := noteClient
	noteClient = srv.Client()
	defer func() { noteClient = old }()
	open := true
	tt := ui.NewTester(func(c *ui.Context) {
		if open {
			releaseDocument(c, "说明：![动画]("+srv.URL+"/attachment) **继续**")
		}
	}, 340, 320)
	tt.Frame()
	<-started
	open = false
	tt.Frame()
	<-stopped
}
