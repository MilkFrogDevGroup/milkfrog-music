package skin

import "github.com/egoist/mygo/ui"

// TypeRole names a step in a skin's type scale.
type TypeRole int

const (
	TypeDisplay TypeRole = iota
	TypeTitle
	TypeHeadline
	TypeBody
	TypeLabel
	TypeCaption
)

// TextStyle is one step's metrics. A zero field keeps the view's own, so a
// skin overrides only the parts of a step it changes.
type TextStyle struct {
	Size          float32
	Weight        int
	LetterSpacing float32
	LineHeight    float32
}

// Or fills the fields s leaves zero from fallback.
func (s TextStyle) Or(fallback TextStyle) TextStyle {
	if s.Size == 0 {
		s.Size = fallback.Size
	}
	if s.Weight == 0 {
		s.Weight = fallback.Weight
	}
	if s.LetterSpacing == 0 {
		s.LetterSpacing = fallback.LetterSpacing
	}
	if s.LineHeight == 0 {
		s.LineHeight = fallback.LineHeight
	}
	return s
}

// Apply sets the metrics s names on el, leaving the rest alone.
func (s TextStyle) Apply(el ui.Element) ui.Element {
	if s.Size > 0 {
		el = el.FontSize(s.Size)
	}
	if s.Weight > 0 {
		el = el.FontWeight(s.Weight)
	}
	if s.LetterSpacing != 0 {
		el = el.LetterSpacing(s.LetterSpacing)
	}
	if s.LineHeight > 0 {
		el = el.LineHeight(s.LineHeight)
	}
	return el
}

// TypeScale is a skin's type: one family for the whole view and the steps
// it overrides. A zero TypeScale keeps the classic view's own type.
type TypeScale struct {
	Family   string
	Display  TextStyle
	Title    TextStyle
	Headline TextStyle
	Body     TextStyle
	Label    TextStyle
	Caption  TextStyle
}

// Role returns the style of one step, without a fallback.
func (t TypeScale) Role(role TypeRole) TextStyle {
	switch role {
	case TypeDisplay:
		return t.Display
	case TypeTitle:
		return t.Title
	case TypeHeadline:
		return t.Headline
	case TypeBody:
		return t.Body
	case TypeLabel:
		return t.Label
	case TypeCaption:
		return t.Caption
	default:
		return t.Body
	}
}

// Apply sets the skin's family and one step on el, taking the fields the
// skin leaves zero from fallback. The classic views pass what they drew
// before the step moved into the skin, so a zero TypeScale changes nothing.
func (t TypeScale) Apply(el ui.Element, role TypeRole, fallback TextStyle) ui.Element {
	if t.Family != "" {
		el = el.Font(t.Family)
	}
	return t.Role(role).Or(fallback).Apply(el)
}

// ApplyTheme sets the skin's family as the theme's default font. A skin
// with no family leaves the platform's alone; steps that views draw are
// applied with Apply, not through the theme's single size.
func (t TypeScale) ApplyTheme(th *ui.Theme) {
	if th != nil && t.Family != "" {
		th.Font = t.Family
	}
}
