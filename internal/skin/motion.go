package skin

import "github.com/egoist/mygo/ui"

// Motion is how a skin moves its parts. A nil field keeps the classic
// animation; a set one, including the zero Animation, replaces it. The
// platform's reduce-motion preference is left to MyGo, which skips the
// moves it knows about and keeps fades and colours.
type Motion struct {
	// Hover is how a hover colour changes.
	Hover *ui.Animation
	// Press is how a pressed control's pose moves.
	Press *ui.Animation
	// Overlay is how a dialog or a popover enters and leaves.
	Overlay *ui.Animation
	// Page is how a page enters and leaves. It also serves a shared
	// element's flight, which is the same ElementTransition with Match.
	Page *ui.Animation
}

// HoverOr returns the skin's hover animation, or fallback when it has none.
func (m Motion) HoverOr(fallback ui.Animation) ui.Animation {
	if m.Hover != nil {
		return *m.Hover
	}
	return fallback
}

// PressOr returns the skin's press animation, or fallback when it has none.
func (m Motion) PressOr(fallback ui.Animation) ui.Animation {
	if m.Press != nil {
		return *m.Press
	}
	return fallback
}

// OverlayOr returns the skin's overlay animation, or fallback when it has
// none.
func (m Motion) OverlayOr(fallback ui.Animation) ui.Animation {
	if m.Overlay != nil {
		return *m.Overlay
	}
	return fallback
}

// PageOr returns the skin's page animation, or fallback when it has none.
func (m Motion) PageOr(fallback ui.Animation) ui.Animation {
	if m.Page != nil {
		return *m.Page
	}
	return fallback
}
