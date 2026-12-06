package skin

// Shell is the frame the pages sit in: the room the window's own parts take,
// and the colour of the window behind them. A skin that leaves a measure at
// zero, or a colour empty, keeps the default's.
type Shell struct {
	// SidebarWidth is the column along the left of the content.
	SidebarWidth float32
	// PlayerHeight is the bar along the foot of the pages.
	PlayerHeight float32
	// PageGap is the room between the bar over a page and its content.
	PageGap float32
	// TopBarHeight is the least height of the strip along the top, and
	// TopEdge the room the edge over a page leaves below the strip on macOS.
	TopBarHeight, TopEdge float32
	// Window and SettingsWindow are the colours behind the app's windows,
	// in the CSS light-dark() syntax the native window takes.
	Window, SettingsWindow string
}

// DefaultShell is the shell the app has without a skin: a 232px sidebar, an
// 84px player, and the window colours the desktop has always used.
func DefaultShell() Shell {
	return Shell{
		SidebarWidth:   232,
		PlayerHeight:   84,
		PageGap:        12,
		TopBarHeight:   40,
		TopEdge:        6,
		Window:         "light-dark(#ffffff, #141416)",
		SettingsWindow: "light-dark(#f4f4f6, #1c1c1f)",
	}
}

// WindowButtonsHeight is the strip the window buttons fill off macOS: the
// least height of the strip and the edge over a page.
func (s Shell) WindowButtonsHeight() float32 { return s.TopBarHeight + s.TopEdge }

// MergeShell fills every measure over leaves at zero, and every colour it
// leaves empty, from base.
func MergeShell(base, over Shell) Shell {
	if over.SidebarWidth > 0 {
		base.SidebarWidth = over.SidebarWidth
	}
	if over.PlayerHeight > 0 {
		base.PlayerHeight = over.PlayerHeight
	}
	if over.PageGap > 0 {
		base.PageGap = over.PageGap
	}
	if over.TopBarHeight > 0 {
		base.TopBarHeight = over.TopBarHeight
	}
	if over.TopEdge > 0 {
		base.TopEdge = over.TopEdge
	}
	if over.Window != "" {
		base.Window = over.Window
	}
	if over.SettingsWindow != "" {
		base.SettingsWindow = over.SettingsWindow
	}
	return base
}
