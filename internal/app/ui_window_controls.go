package app

import (
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
)

// drawsWindowControls reports whether the window's buttons are the app's:
// off macOS, where MyGo would draw them over the page in the platform's gray,
// half a page away from the colors the app paints (WindowOptions hides them).
func (a *app) drawsWindowControls() bool {
	return runtime.GOOS != "darwin" && !phone && a.win != nil
}

// windowControls draws the window's buttons at the top-right corner of a
// page. Now Playing covers the page while it opens, and is the whole screen
// while a song plays on it: its corner is its own. A screen with nothing to
// play is a page, and the buttons stay its way out.
func (a *app) windowControls(c *ui.Context, color ui.Color) {
	if !a.drawsWindowControls() || a.nowPlaying || a.npOpen {
		return
	}
	ui.Row(c).Absolute().Right(20).Top(0).Height(a.topBar(c)).AlignItems(ui.Center).Gap(2).DragWindow().Children(func() {
		a.windowControlButtons(c, color)
	})
}

// windowControlButtons draws minimize, maximize and close where the row that
// holds them is, in the color of what they sit on.
func (a *app) windowControlButtons(c *ui.Context, color ui.Color) {
	if iconButtonIn(c, iconMinimize, 17, 32, color, "最小化").Clicked() {
		a.win.Minimize()
	}
	icon, label := iconMaximize, "最大化"
	if a.win.IsMaximized() {
		icon, label = iconRestore, "还原"
	}
	// Marked as the window's maximize button: Windows 11 holds its snap
	// layouts over it as it does over the system's, which this window no
	// longer draws (WindowOptions.HideWindowButtons).
	b := iconButtonIn(c, icon, 17, 32, color, label).MaximizeButton()
	if b.Clicked() {
		a.win.ToggleMaximize()
	}
	if closeButton(c, color).Clicked() {
		a.win.Close()
	}
}

// closeButton is the window's close button: the red of a window going away
// under the pointer, where the other buttons turn gray.
func closeButton(c *ui.Context, color ui.Color) ui.Element {
	b := ui.ButtonBase(c.Key("window-close")).Size(32, 32).Center().Radius(999).Label("关闭窗口")
	fg, bg := color, ui.Transparent
	if b.Hovered() {
		fg, bg = ui.Hex("#ffffff"), ui.RGBA(226, 62, 62, 0.95)
	}
	b.TextColor(fg)
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	pose := ui.Pose{}
	if b.Pressed() {
		pose.Scale = 0.88
	}
	b.AnimatePose(pose, ui.Snappy)
	b.Children(func() { ui.Icon(c, iconX).Size(18, 18) })
	return b
}
