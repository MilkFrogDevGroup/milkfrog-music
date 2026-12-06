package app

// metrics is how much room the window's parts take, and how big its type
// is, on the platform showing it: a phone's screen holds less than a
// desktop's window, so the same view is measured and labelled differently
// there. The labels sit here too, as which of them fits is the same
// question as how much room they have.
type metrics struct {
	pad, side, inset float32 // a page's padding, the sidebar, and a page's inset past a list
	heading, section float32 // the type of a page's heading, and of its sections
	sectionTop       float32 // the room over a section's name
	dailyArt         float32 // the cover of the daily card, and the name beside it
	dailyTitle       float32
	dailyGap         float32 // between the daily card's cover and what it says
	dailyPlay        string  // the daily card's buttons, as they fit
	dailyShuffle     string
}

// desktopMetrics measures a window with a sidebar beside the pages.
var desktopMetrics = metrics{
	pad: pagePad, inset: pagePad - 12,
	heading: 30, section: 19, sectionTop: 34,
	dailyArt: 212, dailyTitle: 30, dailyGap: 28,
	dailyPlay: "播放全部", dailyShuffle: "随机播放",
}

// phoneMetrics measures the window of a phone, which holds one column.
var phoneMetrics = metrics{
	pad: 16, side: 0, inset: 16,
	heading: 24, section: 17, sectionTop: 26,
	dailyArt: 132, dailyTitle: 22, dailyGap: 16,
	dailyPlay: "播放", dailyShuffle: "随机",
}

// m is the metrics of the platform this build shows. It is read each
// time rather than kept: tests lay the view out as a phone's without
// rebuilding it.
func (a *app) m() metrics {
	if phone {
		return phoneMetrics
	}
	m := desktopMetrics
	// The sidebar is the skin's, so a skin may widen or narrow the pages
	// beside it without the app knowing its measure.
	m.side = a.shell().SidebarWidth
	return m
}
