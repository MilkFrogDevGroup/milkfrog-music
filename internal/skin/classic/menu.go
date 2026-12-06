package classic

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
)

// moreButton is the dots that open a menu of what can be done with what is
// beside them.
func moreButton(e *skin.Env, size float32, color ui.Color, d scene.Menu) ui.Element {
	be := *e
	be.Context = e.Context.Key("more")
	b := roundIconButton(&be, size, color, "更多")
	b.Children(func() { ui.Icon(be.Context, e.Icon(skin.IconMore)).Size(size, size) })
	b.Menu(func(m *ui.Menu) { e.Style.Menu(e, m, d) })
	return b
}

// menu fills the native menu with the scene's items, in their order, and
// runs what the one chosen asks for.
func menu(e *skin.Env, m *ui.Menu, d scene.Menu) {
	menuItems(e, m, d.Items)
}

func menuItems(e *skin.Env, m *ui.Menu, items []scene.MenuItem) {
	for _, it := range items {
		switch {
		case it.Separator:
			m.Separator()
		case len(it.Submenu) > 0:
			sub := m.Submenu(it.Label, func(m *ui.Menu) { menuItems(e, m, it.Submenu) })
			sub.Disabled(it.Disabled)
			if it.Checked {
				sub.Checked(true)
			}
			if it.Dangerous {
				sub.Danger()
			}
		default:
			item := m.Item(it.Label).Disabled(it.Disabled)
			if it.Checked {
				item.Checked(true)
			}
			if it.Dangerous {
				item.Danger()
			}
			if item.Chosen() && it.Action.Valid() {
				e.Do(it.Action)
			}
		}
	}
}
