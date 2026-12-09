package app

import (
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
)

// dirNameDialog is a scanned folder being named, and what is typed.
type dirNameDialog struct {
	open  bool
	index int
	name  string
}

// openDirName asks for one scanned folder's name.
func (a *app) openDirName(i int) {
	if i < 0 {
		// The system's music folder, which is no chosen folder.
		a.dirNaming = dirNameDialog{open: true, index: -1, name: a.settings.MusicDefaultName}
		return
	}
	if i >= len(a.settings.MusicDirs) {
		return
	}
	a.dirNaming = dirNameDialog{open: true, index: i, name: a.settings.MusicDirs[i].Name}
}

// submitDirName saves the name typed, or the folder's own when cleared.
func (a *app) submitDirName() {
	if a.dirNaming.index < -1 {
		return
	}
	a.setMusicDirectoryName(a.dirNaming.index, a.dirNaming.name)
	a.dirNaming.open = false
}

// askDirName draws the box asking for a folder's name, over the settings or
// whatever page the folder's row was pressed on.
func (a *app) askDirName(c *ui.Context) {
	p := a.palette(c)
	d := &a.dirNaming
	a.styleOf().Dialog(a.env(c), skin.Dialog{
		Key: "dir-name", Open: &d.open, Label: "扫描目录", Width: 360, Radius: 18, Gap: 16,
		Padding: skin.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24},
		Content: func(c *ui.Context) {
			ui.Text(c, "显示名称").FontSize(17).FontWeight(700)
			ui.Text(c, "只改这里显示的名字，磁盘上的文件夹不动。").FontSize(12.5).TextColor(p.Muted)
			path := musicRoot()
			if d.index >= 0 && d.index < len(a.settings.MusicDirs) {
				path = a.settings.MusicDirs[d.index].Path
			}
			ui.Text(c, path).FontSize(12).TextColor(p.Faint).SingleLine()
			in := ui.TextInput(c.Key("name"), &d.name).Placeholder("留空则用文件夹原名").Label("显示名称").FontSize(14).AutoFocus()
			if in.Submitted() {
				a.submitDirName()
			}
			ui.Row(c).Gap(10).Justify(ui.End).Children(func() {
				if pillButton(c.Key("cancel"), nil, "取消", p.Hover.Over(p.BG), p.Text).Clicked() {
					d.open = false
				}
				if pillButton(c.Key("ok"), nil, "保存", p.Accent, p.OnAccent).Clicked() {
					a.submitDirName()
				}
			})
		},
	})
}
