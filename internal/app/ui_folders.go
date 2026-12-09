package app

import (
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// A folder is a local page that lists one directory, named by its route so
// that going back to it returns to the same folders.
const localFolderPrefix = "folder:"

func localFolderRef(dir string) source.Ref {
	return source.Ref{Source: source.SourceLocal, ID: localFolderPrefix + dir}
}

// localFolderDir is the directory a route lists, or "" for the page that
// lists every song the local source holds.
func localFolderDir(r route) string {
	if r.page != pageLocal || r.ref.Source != source.SourceLocal {
		return ""
	}
	dir, ok := strings.CutPrefix(r.ref.ID, localFolderPrefix)
	if !ok {
		return ""
	}
	return dir
}

// localFolderRoute is the page of one folder.
func localFolderRoute(dir string) route {
	return route{page: pageLocal, ref: localFolderRef(dir)}
}

// musicRoot is the folder the scan reads. A test points it at its own tree,
// since the real one is the listener's.
var musicRoot = library.MusicRoot

// localFiles is the local library as the folders see it: the songs the scan
// indexed, then the downloads that landed inside the music folder, which the
// scan leaves out as files it owns. A download outside it shows in 全部歌曲
// alone, since it belongs to no folder here.
func (a *app) localFiles() []library.TrackFile {
	var files []library.TrackFile
	if a.music != nil {
		files = a.music.TrackFiles()
	}
	if a.downloads == nil {
		return files
	}
	roots := a.musicRoots()
	for _, e := range a.downloads.Entries() {
		if e.Missing {
			continue
		}
		dir := filepath.Dir(e.Location)
		if len(roots) > 0 && !underAnyRoot(roots, dir) {
			continue
		}
		files = append(files, library.TrackFile{Dir: dir, Track: e.Track})
	}
	return files
}

// localTracks is what a local page lists: every song the local source holds,
// or only those directly in the folder the route names.
func (a *app) localTracks() []netease.Track {
	dir := localFolderDir(a.route)
	if dir == "" {
		return a.libraryTracks(true)
	}
	var ts []netease.Track
	for _, f := range a.localFiles() {
		if f.Dir == dir {
			ts = append(ts, f.Track)
		}
	}
	return ts
}

// underRoot reports whether dir is root or sits inside it, by path, so that a
// song and the folder it is filed under agree on where they are.
func underRoot(root, dir string) bool {
	rel, err := filepath.Rel(root, dir)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// underAnyRoot reports whether dir sits in one of the scanned folders.
func underAnyRoot(roots []string, dir string) bool {
	for _, root := range roots {
		if underRoot(root, dir) {
			return true
		}
	}
	return false
}

// rootOf is the configured folder a directory sits under, the deepest one when
// folders overlap.
func rootOf(dir string, roots []string) string {
	best := ""
	for _, root := range roots {
		if underRoot(root, dir) && len(root) > len(best) {
			best = root
		}
	}
	return best
}

// folderNode is one directory of the sidebar's tree: the songs filed directly
// in it, the folders under it, and how many songs it holds with them.
type folderNode struct {
	name     string
	dir      string
	cover    string
	own      int
	count    int
	children []*folderNode
}

// folderCache is the tree the sidebar draws, kept between frames: building it
// walks the whole index, which no frame needs twice.
type folderCache struct {
	roots     []string
	revision  uint64
	downloads int
	stale     bool // the page was opened again, or a scan asked for a rebuild
	nodes     []*folderNode
}

// folderTree is the sidebar's tree of folders, built again only when what it
// is built from changed.
func (a *app) folderTree() []*folderNode {
	c := &a.folders
	roots := a.musicRoots()
	revision, downloads := uint64(0), 0
	if a.music != nil {
		revision = a.music.Revision()
	}
	if a.downloads != nil {
		downloads = len(a.downloads.Entries())
	}
	if !c.stale && c.nodes != nil && slices.Equal(c.roots, roots) && c.revision == revision && c.downloads == downloads {
		return c.nodes
	}
	c.roots, c.revision, c.downloads, c.stale = roots, revision, downloads, false
	files := a.localFiles()
	c.nodes = buildFolders(files, roots)
	// Every folder shows the first song in it as its face, and a scanned
	// folder goes by the name it was given.
	var name func(nodes []*folderNode)
	name = func(nodes []*folderNode) {
		for _, n := range nodes {
			if slices.Contains(roots, n.dir) {
				n.name = a.musicDirName(n.dir)
			}
			n.cover = artUnder(files, n.dir)
			name(n.children)
		}
	}
	name(c.nodes)
	if a.foldersOpen == nil {
		a.foldersOpen = map[string]bool{}
	}
	for _, n := range c.nodes {
		if _, ok := a.foldersOpen[n.dir]; !ok {
			// A scanned folder starts unfolded: what is inside it is why it
			// is in the list.
			a.foldersOpen[n.dir] = true
		}
	}
	return c.nodes
}

// buildFolders groups the songs by the folder holding them, one tree for each
// configured folder, in the order they were chosen. The folders themselves are
// rows of the tree: a listener with several libraries needs to see which one a
// folder belongs to. Without configured folders, as on a phone, the folders
// found are listed flat.
func buildFolders(files []library.TrackFile, roots []string) []*folderNode {
	if len(roots) == 0 {
		return flatFolders(files)
	}
	nodes := make([]*folderNode, 0, len(roots))
	byDir := make(map[string]*folderNode, len(roots))
	for _, root := range roots {
		n := &folderNode{name: folderName(root), dir: root}
		nodes = append(nodes, n)
		byDir[root] = n
	}
	// A phone's system library is filed by a path of its own, outside the
	// folders chosen: those songs still get folders of their own.
	var rest []library.TrackFile
	for _, f := range files {
		root := rootOf(f.Dir, roots)
		if root == "" {
			rest = append(rest, f)
			continue
		}
		if f.Dir == root {
			top := byDir[root]
			top.own++
			top.count++
			continue
		}
		rel, err := filepath.Rel(root, f.Dir)
		if err != nil || strings.HasPrefix(rel, "..") {
			continue
		}
		if top := byDir[root]; top != nil {
			top.count++
		}
		parent := root
		for _, part := range strings.Split(rel, string(filepath.Separator)) {
			dir := filepath.Join(parent, part)
			n := byDir[dir]
			if n == nil {
				n = &folderNode{name: part, dir: dir}
				byDir[dir] = n
				if p := byDir[parent]; p != nil {
					p.children = append(p.children, n)
				}
			}
			n.count++
			parent = dir
		}
		if n := byDir[f.Dir]; n != nil {
			n.own++
		}
	}
	for _, n := range nodes {
		sortFolders(n.children)
	}
	nodes = append(flatFolders(rest), nodes...)
	// A folder with nothing in it is no place to go.
	return slices.DeleteFunc(nodes, func(n *folderNode) bool { return n.count == 0 })
}

// musicDirName is the name a scanned folder goes by: the one chosen, or its
// last part.
func (a *app) musicDirName(dir string) string {
	if dir == musicRoot() && a.settings.MusicDefaultName != "" {
		return a.settings.MusicDefaultName
	}
	for _, d := range a.settings.MusicDirs {
		if d.Path == dir {
			return d.Display()
		}
	}
	return folderName(dir)
}

// firstLocalArt is the cover of the first song the local source holds, which
// stands for the library where the account would.
func (a *app) firstLocalArt() string {
	for _, f := range a.localFiles() {
		if f.Track.Album.PicURL != "" {
			return f.Track.Album.PicURL
		}
	}
	return ""
}

// artUnder is the cover of the first song in a folder, which faces the folder
// it belongs to.
func artUnder(files []library.TrackFile, root string) string {
	for _, f := range files {
		if f.Track.Album.PicURL != "" && underRoot(root, f.Dir) {
			return f.Track.Album.PicURL
		}
	}
	return ""
}

// folderNamesChanged rebuilds the tree the next time it is drawn, for names
// that changed without a scan.
func (a *app) folderNamesChanged() {
	a.folders.stale = true
}

// folderName is the name a folder is shown by: the last part of a path, or
// of a phone's document tree, whose id is escaped and carries a colon.
func folderName(dir string) string {
	if strings.HasPrefix(dir, "content://") {
		name := dir
		if i := strings.LastIndexByte(name, '/'); i >= 0 {
			name = name[i+1:]
		}
		if u, err := url.PathUnescape(name); err == nil {
			name = u
		}
		if i := strings.LastIndexByte(name, ':'); i >= 0 {
			name = name[i+1:]
		}
		if name != "" {
			return name
		}
	}
	return filepath.Base(dir)
}

// flatFolders lists the folders a scan found, for when no folder was chosen
// and the music lives where the system keeps it.
func flatFolders(files []library.TrackFile) []*folderNode {
	var tops []*folderNode
	byDir := map[string]*folderNode{}
	for _, f := range files {
		if f.Dir == "" {
			continue
		}
		n := byDir[f.Dir]
		if n == nil {
			n = &folderNode{name: folderName(f.Dir), dir: f.Dir}
			byDir[f.Dir] = n
			tops = append(tops, n)
		}
		n.own++
		n.count++
	}
	sortFolders(tops)
	return tops
}

// sortFolders files the folders by name, as a file browser does, ignoring the
// case a name happens to be written in.
func sortFolders(nodes []*folderNode) {
	slices.SortFunc(nodes, func(a, b *folderNode) int {
		if d := strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)); d != 0 {
			return d
		}
		return strings.Compare(a.name, b.name)
	})
	for _, n := range nodes {
		sortFolders(n.children)
	}
}

// foldersSection is the sidebar's tree of folders under a header that opens
// and closes it, as the playlists' headers do.
func (a *app) foldersSection(c *ui.Context) {
	if a.foldersOpen == nil {
		a.foldersOpen = map[string]bool{}
	}
	nodes := a.folderTree()
	if len(nodes) == 0 {
		return
	}
	p := a.palette(c)
	ui.Row(c.Key("folders")).AlignItems(ui.Center).Margin(18, 4, 6, 6).Children(func() {
		b := ui.ButtonBase(c.Key("toggle")).Grow(1).Height(26).PaddingX(4).Gap(6).Radius(6).
			AlignItems(ui.Center).Justify(ui.Start).Role(ui.RoleDisclosure).Label("文件夹")
		if b.Clicked() {
			a.foldersShut = !a.foldersShut
		}
		b.Expanded(!a.foldersShut)
		if b.Hovered() {
			b.Background(p.Hover)
		}
		b.Children(func() {
			ui.Text(c, "文件夹").FontSize(11.5).FontWeight(600).TextColor(p.Faint).Grow(1)
			arrow := iconDown
			if a.foldersShut {
				arrow = iconForward
			}
			ui.Icon(c, arrow).Size(12, 12).TextColor(p.Faint)
		})
	})
	if a.foldersShut {
		return
	}
	a.folderRows(c, nodes, 0)
}

// folderRows draws a level of the tree, and what is unfolded under it.
func (a *app) folderRows(c *ui.Context, nodes []*folderNode, level int) {
	for _, n := range nodes {
		a.folderRow(c, n, level)
		// A scanned folder starts at the edge, with no chevron to shut it:
		// what is inside it is always shown.
		if a.foldersOpen[n.dir] || level == 0 {
			a.folderRows(c, n.children, level+1)
		}
	}
}

// folderRow is one folder: the chevron that unfolds it, its name, which opens
// it, and how many songs it holds with the folders under it.
func (a *app) folderRow(c *ui.Context, n *folderNode, level int) {
	p := a.palette(c)
	selected := a.route.page == pageLocal && localFolderDir(a.route) == n.dir && !a.nowPlaying
	ui.Row(c.Key(n.dir)).Height(34).AlignItems(ui.Center).Padding(0, 0, 0, float32(level)*18).Children(func() {
		// Only folders inside a library fold up: a library's own row sits
		// where a playlist row sits, with nothing in front of it.
		if level > 0 {
			if len(n.children) > 0 {
				// A closed folder points at what it hides; an open one points
				// down at what it shows.
				icon, label := iconForward, "展开 "+n.name
				if a.foldersOpen[n.dir] {
					icon, label = iconDown, "收起 "+n.name
				}
				if iconButtonIn(c.Key("chevron"), icon, 12, 22, p.Faint, label).Clicked() {
					a.foldersOpen[n.dir] = !a.foldersOpen[n.dir]
				}
			} else {
				ui.Box(c).Size(22, 22)
			}
		}
		b := ui.ButtonBase(c.Key("open")).Grow(1).Height(34).PaddingX(8).Gap(10).Radius(8).AlignItems(ui.Center).Justify(ui.Start).FocusRing(false).Label(n.name)
		switch {
		case selected:
			b.Background(p.Press)
		case b.Hovered():
			b.Background(p.Hover)
		}
		b.Children(func() {
			if n.cover != "" {
				// A folder in the library shows the first song in it.
				a.cover(c, n.cover, 80, 22, 5)
			} else {
				ui.Icon(c, iconFolder).Size(16, 16).TextColor(p.Muted)
			}
			ui.Text(c, n.name).FontSize(13).SingleLine().Grow(1).Shrink(1).MinWidth(0)
			ui.Text(c, strconv.Itoa(n.count)).FontSize(11.5).TextColor(p.Faint)
		})
		if b.Clicked() {
			a.foldersOpen[n.dir] = true
			a.open(localFolderRoute(n.dir))
		}
	})
}

// folderTitle is a folder page's name, and where it sits under the music
// folder, when the scan knows that.
func (a *app) folderTitle(dir string) (string, string) {
	name := a.musicDirName(dir)
	for _, root := range a.musicRoots() {
		if !underRoot(root, dir) {
			continue
		}
		rel, err := filepath.Rel(root, dir)
		if err != nil || rel == "." {
			return name, ""
		}
		// The scanned folder's name first, so two libraries with the same
		// album folder do not read alike.
		return name, filepath.Join(folderName(root), rel)
	}
	return name, ""
}

// openLocalFolder shows a folder in the system's file browser: the one the
// page lists, or the music folder the scan reads, falling back to where the
// app downloads.
func (a *app) openLocalFolder(dir string) {
	if dir == "" {
		if roots := a.musicRoots(); len(roots) > 0 {
			dir = roots[0]
		}
	}
	if dir == "" {
		dir = a.settings.DownloadDir
	}
	open := openDownloadDirectory
	go func() {
		if err := open(dir); err != nil {
			a.post(func() { a.toast = "无法打开本地目录：" + err.Error() })
		}
	}()
}

// refreshDownloads checks the downloads against the disk, once for each time
// the page is opened, and draws the page again when it is done: a row whose
// file went away leaves then, without holding up the frame that drew it.
func (a *app) refreshDownloads() {
	if a.downloads == nil || !a.downloadsDue {
		return
	}
	a.downloadsDue = false
	d := a.downloads
	go func() {
		d.Refresh()
		a.post(func() { a.folders.stale = true })
	}()
}
