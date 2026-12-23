package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/skin/skinfile"
)

// maxSkinFile keeps an accidental giant file from filling the app's storage
// before the parser gets a chance to reject it.
const maxSkinFile = 256 << 10

type skinDeletePrompt struct {
	open     bool
	id, name string
}

// importedSkins lists the external skins whose files live in the default
// folder. Those are the ones the phone's import button can add and delete.
func (a *app) importedSkins() []skin.Skin {
	var list []skin.Skin
	for _, s := range skin.All() {
		if !skin.IsExternal(s.ID) {
			continue
		}
		if _, ok := a.importedSkinPath(s.ID); ok {
			list = append(list, s)
		}
	}
	return list
}

// importedSkinPath resolves a skin id to its own file in the default folder,
// refusing anything that could point outside it.
func (a *app) importedSkinPath(id string) (string, bool) {
	if id == "" || id == "." || id == ".." || strings.HasPrefix(id, ".") ||
		strings.ContainsAny(id, `/\`) || filepath.Base(id) != id {
		return "", false
	}
	dir, err := skinsDir()
	if err != nil {
		return "", false
	}
	path := filepath.Join(dir, id+skinfile.Ext)
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	return path, true
}

// importSkin opens the phone's file browser off the UI thread, then installs
// the chosen file back on the UI thread.
func (a *app) importSkin() {
	go func() {
		file, err := library.PickSkinFile()
		a.post(func() {
			switch {
			case err != nil:
				a.skinImportFailed(err)
			case file.Name == "":
				// The listener backed out of the picker.
			default:
				if err := a.saveImportedSkin(file.Name, []byte(file.Content)); err != nil {
					a.skinImportFailed(err)
				}
			}
		})
	}()
}

func (a *app) skinImportFailed(err error) {
	a.toast = "导入失败：" + err.Error()
	a.redraw()
}

// saveImportedSkin validates data as a skin file, writes it into the default
// skin folder without replacing an existing file, and offers it right away.
func (a *app) saveImportedSkin(name string, data []byte) error {
	name = strings.TrimSpace(name)
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, `/\`) {
		return errors.New("文件名无效")
	}
	if !strings.EqualFold(filepath.Ext(name), skinfile.Ext) {
		return errors.New("只能导入 .toml 皮肤文件")
	}
	id := strings.TrimSpace(strings.TrimSuffix(name, filepath.Ext(name)))
	if id == "" || strings.HasPrefix(id, ".") || filepath.Base(id) != id {
		return errors.New("文件名不能作为皮肤 id")
	}
	if len(data) > maxSkinFile {
		return errors.New("皮肤文件太大（最多 256 KB）")
	}
	s, err := skinfile.Parse(id, data)
	if err != nil {
		return err
	}
	dir, err := skinsDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	path := filepath.Join(dir, id+skinfile.Ext)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("同名皮肤已存在，请先删除“%s”", s.Name)
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(path)
		return err
	}
	a.loadExternalSkins(a.externalSkinDirs()...)
	a.toast = "已导入皮肤“" + s.Name + "”"
	a.skinReloaded()
	return nil
}

// askDeleteSkin opens the confirmation for removing an imported skin file.
func (a *app) askDeleteSkin(id string) {
	if !skin.IsExternal(id) {
		return
	}
	if _, ok := a.importedSkinPath(id); !ok {
		a.toast = "皮肤文件不存在或已被移除"
		a.redraw()
		return
	}
	s := skin.Lookup(id)
	a.skinConfirm = skinDeletePrompt{open: true, id: id, name: s.Name}
	a.redraw()
}

// deleteImportedSkin removes the file of an imported skin and falls back to
// another skin when it was the one selected.
func (a *app) deleteImportedSkin(id string) error {
	if !skin.IsExternal(id) {
		return errors.New("只能删除从文件导入的皮肤")
	}
	path, ok := a.importedSkinPath(id)
	if !ok {
		return errors.New("皮肤文件不存在或已被移除")
	}
	s := skin.Lookup(id)
	if err := os.Remove(path); err != nil {
		return err
	}
	a.loadExternalSkins(a.externalSkinDirs()...)
	a.toast = "已删除皮肤“" + s.Name + "”"
	a.skinReloaded()
	return nil
}

// skinDeleteDialog confirms that an imported skin file should be deleted.
func (a *app) skinDeleteDialog(c *ui.Context) {
	d := &a.skinConfirm
	if !d.open {
		return
	}
	p := a.palette(c)
	a.styleOf().Dialog(a.env(c), skin.Dialog{
		Key: "skin-delete", Open: &d.open, Label: "删除皮肤", Width: 360, Radius: 18, Gap: 8,
		Padding: skin.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24},
		Content: func(c *ui.Context) {
			ui.Text(c, "删除皮肤").FontSize(17).FontWeight(700)
			ui.Text(c, "确定删除皮肤“"+d.name+"”吗？删除后无法恢复，但可以重新导入。").FontSize(13).TextColor(p.Muted).LineHeight(1.45)
			ui.Row(c).Gap(10).Justify(ui.End).Margin(8, 0, 0, 0).Children(func() {
				if pillButton(c.Key("cancel"), nil, "取消", p.Hover.Over(p.BG), p.Text).Clicked() {
					d.open = false
				}
				if pillButton(c.Key("ok"), nil, "确认删除", p.Accent, p.OnAccent).Clicked() {
					id := d.id
					d.open = false
					if err := a.deleteImportedSkin(id); err != nil {
						a.toast = "删除失败：" + err.Error()
						a.redraw()
					}
				}
			})
		},
	})
}
