package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/skin"
	"milkfrog-music/resources"
)

// phoneLibraryHeader is the top of the local page on a phone, where no
// sidebar lists the folders: the library's face, the folders to go into, and
// the line over its songs. A desktop keeps the folders in the sidebar.
func (a *app) phoneLibraryHeader(c *ui.Context, dir string, ts []netease.Track) {
	p := a.palette(c)
	title := "全部歌曲"
	meta := fmt.Sprintf("%d 首", len(ts))
	if roots := a.musicRoots(); len(roots) > 1 {
		meta = fmt.Sprintf("%d 首 · %d 个目录", len(ts), len(roots))
	}
	nodes := a.folderTree()
	sub := nodes
	if dir != "" {
		title, sub = a.musicDirName(dir), nil
		if n := findFolder(nodes, dir); n != nil {
			sub = n.children
		}
		if len(sub) > 0 {
			meta = fmt.Sprintf("%d 首 · %d 个文件夹", len(ts), len(sub))
		}
	}
	ui.Column(c).FillWidth().Children(func() {
		ui.Row(c).FillWidth().Gap(14).AlignItems(ui.Center).Padding(16, 20, 20, 20).Children(func() {
			a.localArtwork(c, dir, 64)
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, title).FontSize(26).FontWeight(750).LineHeight(1.08).MaxLines(2)
				ui.Text(c, meta).FontSize(11).TextColor(p.Muted)
			})
		})
		if note := a.scanNote(); note != "" {
			ui.Text(c, note).FontSize(12).TextColor(p.Muted).Padding(0, 20, 10, 20)
		}
		if a.libraryIssue != "" {
			ui.Text(c, a.libraryIssue).FontSize(12).TextColor(p.Danger).Padding(0, 20, 10, 20)
		}
		if a.downloads != nil && len(a.downloads.Tasks()) > 0 {
			ui.Column(c).FillWidth().Padding(0, 16, 8, 16).Children(func() { a.downloadQueue(c, a.downloads.Tasks()) })
		}
		if len(sub) > 0 {
			a.phoneFolderSection(c, sub)
		}
		a.phoneLocalTrackHeading(c, ts, dir)
		if len(ts) == 0 {
			a.phoneLibraryEmpty(c, dir)
		}
	})
}

// scanNote is the scan's word on a phone: the count under the title already
// says what the finished library holds, so only a scan in progress, or one
// that could not finish, has anything to add.
func (a *app) scanNote() string {
	if a.scanStatus == "" || (!a.scanRunning && strings.HasPrefix(a.scanStatus, "本地音乐")) {
		return ""
	}
	return a.scanStatus
}

// localArtwork is the library's face: the app's own icon, or the folder's
// when the page lists one.
func (a *app) localArtwork(c *ui.Context, dir string, size float32) {
	if dir == "" {
		ui.Image(c, resources.AppIcon()).Size(size, size).Fit(ui.Contain).Shrink(0)
		return
	}
	p := a.palette(c)
	if art := artUnder(a.localFiles(), dir); art != "" {
		a.cover(c, art, 216, size, size*.22)
		return
	}
	ui.Box(c).Size(size, size).Shrink(0).Radius(size * .24).Background(p.Accent.Alpha(.45)).Center().Children(func() {
		ui.Icon(c, iconFolder).Size(size*.46, size*.46).TextColor(p.Text.Alpha(.75))
	})
}

// findFolder is the node of a directory in the tree, or nil when a rescan
// took it away.
func findFolder(nodes []*folderNode, dir string) *folderNode {
	for _, n := range nodes {
		if n.dir == dir {
			return n
		}
		if f := findFolder(n.children, dir); f != nil {
			return f
		}
	}
	return nil
}

// phoneFolderSection lists the folders under this one, which a phone has no
// sidebar to show.
func (a *app) phoneFolderSection(c *ui.Context, nodes []*folderNode) {
	p := a.palette(c)
	ui.Row(c).FillWidth().Padding(8, 20, 6, 20).Children(func() {
		a.styleOf().Section(a.env(c), skin.Section{Title: "文件夹", Size: 17})
	})
	ui.Column(c).FillWidth().Dividers(1, p.Hairline).Children(func() {
		for _, n := range nodes {
			a.phoneFolderRow(c, n)
		}
	})
	ui.Box(c).Height(12)
}

// phoneFolderRow is one folder as a phone lists it: its name, its cover, and
// how many songs it holds.
func (a *app) phoneFolderRow(c *ui.Context, n *folderNode) {
	p := a.palette(c)
	b := ui.ButtonBase(c.Key(n.dir)).FillWidth().Height(56).Padding(0, 16, 0, 12).Gap(12).AlignItems(ui.Center).Label(n.name)
	bg := ui.Transparent
	if b.Hovered() {
		bg = p.Hover
	}
	b.Background(b.AnimateColor("bg", bg, ui.Animation{Duration: 120 * time.Millisecond}))
	b.Children(func() {
		if n.cover != "" {
			a.cover(c, n.cover, 68, 34, 10)
		} else {
			ui.Box(c).Size(34, 34).Shrink(0).Radius(10).Background(p.Accent.Alpha(.34)).Center().Children(func() {
				ui.Icon(c, iconFolder).Size(17, 17).TextColor(p.Text.Alpha(.72))
			})
		}
		ui.Text(c, n.name).FontSize(15).FontWeight(600).Grow(1).Shrink(1).MinWidth(0).SingleLine()
		ui.Textf(c, "%d", n.count).FontSize(12).TextColor(p.Muted)
		ui.Icon(c, iconForward).Size(13, 13).TextColor(p.Faint)
	})
	if b.Clicked() {
		a.open(localFolderRoute(n.dir))
	}
}

// phoneLocalTrackHeading starts the songs, with what can be done with them in
// its menu rather than a row of buttons over the list.
func (a *app) phoneLocalTrackHeading(c *ui.Context, ts []netease.Track, dir string) {
	d := skin.TrackHeading{Title: "歌曲", Count: len(ts)}
	if len(ts) > 0 {
		d.Menu = func(m *ui.Menu) {
			if m.Item("随机播放").Chosen() {
				if !a.pl.Shuffle() {
					a.pl.ToggleShuffle()
				}
				a.pl.PlayLocalQueue(ts, 0)
			}
			if m.Item("打开本地目录").Chosen() {
				a.openLocalFolder(dir)
			}
			if m.Item("重新匹配").Chosen() {
				a.scanMusic(true)
			}
		}
		// A folder plays only its files, never the same song from a source.
		d.Play = func() { a.pl.PlayLocalQueue(ts, 0) }
	}
	a.styleOf().TrackHeading(a.env(c), d)
}

// phoneLibraryEmpty says why the list is empty, where a phone would otherwise
// show nothing under the heading.
func (a *app) phoneLibraryEmpty(c *ui.Context, dir string) {
	p := a.palette(c)
	hint := "把音频放进系统的「音乐」文件夹，会自动收录"
	if dir != "" {
		hint = "这个文件夹里还没有歌曲"
	}
	ui.Column(c).FillWidth().Height(400).Padding(30, 34, 30, 34).Center().Gap(10).Children(func() {
		ui.Image(c, resources.AppIcon()).Size(76, 76).Fit(ui.Contain).Opacity(.6)
		ui.Text(c, "这里还没有歌曲").FontSize(17).FontWeight(700)
		ui.Text(c, hint).FontSize(12).TextColor(p.Muted).TextAlign(ui.Center).MaxLines(3).LineHeight(1.5)
		ui.Row(c).Gap(6).Margin(6, 0, 0, 0).Children(func() {
			pillButton(c.Key("open-folder"), nil, "打开本地目录", p.Hover.Over(p.BG), p.Text).OnClick(func() {
				a.openLocalFolder(dir)
			})
			pillButton(c.Key("rematch"), iconReload, "重新匹配", ui.Transparent, p.Muted).OnClick(func() {
				a.scanMusic(true)
			})
		})
	})
}
