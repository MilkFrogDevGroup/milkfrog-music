package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/skin/skinfile"
)

// maxSkinFile keeps an accidental giant paste from filling the app's storage
// before the parser gets a chance to reject it.
const maxSkinFile = 256 << 10

type skinDeletePrompt struct {
	open     bool
	id, name string
}

type skinPastePrompt struct {
	open bool
	code string
	err  string
}

// savedSkins lists the external skins whose files live in the default
// folder. Those are the ones the phone's save and delete buttons can change.
func (a *app) savedSkins() []skin.Skin {
	var list []skin.Skin
	for _, s := range skin.All() {
		if !skin.IsExternal(s.ID) {
			continue
		}
		if _, ok := a.savedSkinPath(s.ID); ok {
			list = append(list, s)
		}
	}
	return list
}

// savedSkinPath resolves a skin id to its own file in the default folder,
// refusing anything that could point outside it.
func (a *app) savedSkinPath(id string) (string, bool) {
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

// openSkinPaste asks for a skin's TOML code.
func (a *app) openSkinPaste() {
	a.skinPaste = skinPastePrompt{open: true}
	a.redraw()
}

// submitSkinPaste saves the pasted code, or keeps the box open with the
// parser's error so the listener can fix it.
func (a *app) submitSkinPaste() {
	if err := a.savePastedSkin(a.skinPaste.code); err != nil {
		a.skinPaste.err = err.Error()
		a.redraw()
		return
	}
	a.skinPaste = skinPastePrompt{}
	a.redraw()
}

// pastedSkinID turns the display name written in a pasted skin into a file
// id, since a paste has no file name. Anything else becomes a hyphen, and an
// id that would shadow a built-in gets a suffix.
func pastedSkinID(name string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			sep = false
			continue
		}
		if b.Len() > 0 && !sep {
			b.WriteByte('-')
			sep = true
		}
	}
	id := strings.Trim(b.String(), "-")
	if runes := []rune(id); len(runes) > 48 {
		id = strings.TrimRight(string(runes[:48]), "-")
	}
	if id == "" {
		id = "pasted"
	}
	for skin.IsBuiltin(id) {
		id += "-skin"
	}
	return id
}

// savePastedSkin validates pasted TOML as a skin, writes it into the default
// skin folder without replacing an existing file, and offers it right away.
func (a *app) savePastedSkin(code string) error {
	if strings.TrimSpace(code) == "" {
		return errors.New("请先粘贴皮肤代码")
	}
	data := []byte(code)
	if len(data) > maxSkinFile {
		return errors.New("皮肤代码太大（最多 256 KB）")
	}
	name, err := skinfile.Name(data)
	if err != nil {
		return err
	}
	id := pastedSkinID(name)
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
		existing := s.Name
		if old := skin.Lookup(id); old.ID != "" {
			existing = old.Name
		}
		return fmt.Errorf("同名皮肤已存在，请先删除“%s”", existing)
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
	a.toast = "已保存皮肤“" + s.Name + "”"
	a.skinReloaded()
	return nil
}

// askDeleteSkin opens the confirmation for removing a saved skin file.
func (a *app) askDeleteSkin(id string) {
	if !skin.IsExternal(id) {
		return
	}
	if _, ok := a.savedSkinPath(id); !ok {
		a.toast = "皮肤文件不存在或已被移除"
		a.redraw()
		return
	}
	s := skin.Lookup(id)
	a.skinConfirm = skinDeletePrompt{open: true, id: id, name: s.Name}
	a.redraw()
}

// deleteSavedSkin removes the file of a skin saved in the app and falls back
// to another skin when it was the one selected.
func (a *app) deleteSavedSkin(id string) error {
	if !skin.IsExternal(id) {
		return errors.New("只能删除应用内保存的皮肤")
	}
	path, ok := a.savedSkinPath(id)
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

// skinPasteDialog edits the code of a skin to save in the app.
func (a *app) skinPasteDialog(c *ui.Context) {
	d := &a.skinPaste
	if !d.open {
		return
	}
	p := a.palette(c)
	w, _ := c.Size()
	a.styleOf().Dialog(a.env(c), skin.Dialog{
		Key: "skin-paste", Open: &d.open, Label: "粘贴皮肤代码", Width: min(360, w-36), Radius: 18, Gap: 8,
		Padding: skin.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24},
		Content: func(c *ui.Context) {
			ui.Text(c, "粘贴皮肤代码").FontSize(17).FontWeight(700)
			ui.Text(c, "把 .toml 皮肤的内容粘贴到下面，保存后立即生效。").FontSize(13).TextColor(p.Muted).LineHeight(1.45)
			ui.TextArea(c, &d.code).
				Label("皮肤代码").
				Placeholder("在这里粘贴 TOML 皮肤代码").
				Lines(6, 10).
				MaxLength(maxSkinFile).
				FontSize(12.5).
				FillWidth().
				AutoFocus()
			if d.err != "" {
				ui.Text(c, d.err).FontSize(12.5).TextColor(p.Danger).LineHeight(1.4)
			}
			ui.Row(c).Gap(10).Justify(ui.End).Margin(8, 0, 0, 0).Children(func() {
				if pillButton(c.Key("cancel"), nil, "取消", p.Hover.Over(p.BG), p.Text).Clicked() {
					d.open = false
				}
				if pillButton(c.Key("save"), nil, "保存", p.Accent, p.OnAccent).Clicked() {
					a.submitSkinPaste()
				}
			})
		},
	})
}

// skinDeleteDialog confirms that a saved skin file should be deleted.
func (a *app) skinDeleteDialog(c *ui.Context) {
	d := &a.skinConfirm
	if !d.open {
		return
	}
	p := a.palette(c)
	w, _ := c.Size()
	a.styleOf().Dialog(a.env(c), skin.Dialog{
		Key: "skin-delete", Open: &d.open, Label: "删除皮肤", Width: min(360, w-36), Radius: 18, Gap: 8,
		Padding: skin.Edges{Top: 24, Right: 24, Bottom: 24, Left: 24},
		Content: func(c *ui.Context) {
			ui.Text(c, "删除皮肤").FontSize(17).FontWeight(700)
			ui.Text(c, "确定删除皮肤“"+d.name+"”吗？删除后无法恢复，但可以重新粘贴代码添加。").FontSize(13).TextColor(p.Muted).LineHeight(1.45)
			ui.Row(c).Gap(10).Justify(ui.End).Margin(8, 0, 0, 0).Children(func() {
				if pillButton(c.Key("cancel"), nil, "取消", p.Hover.Over(p.BG), p.Text).Clicked() {
					d.open = false
				}
				if pillButton(c.Key("ok"), nil, "确认删除", p.Accent, p.OnAccent).Clicked() {
					id := d.id
					d.open = false
					if err := a.deleteSavedSkin(id); err != nil {
						a.toast = "删除失败：" + err.Error()
						a.redraw()
					}
				}
			})
		},
	})
}
