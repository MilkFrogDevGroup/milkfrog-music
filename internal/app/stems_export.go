//go:build !android && !ios

package app

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
)

// Saving the stems: one track as the WAV the separation wrote, or all of
// them packed into a zip, wherever the listener chooses.

// stemExportBase is the file name a song's stems are saved under, without
// an extension: the song and its artists, with what a file name cannot
// hold replaced.
func stemExportBase(t netease.Track) string {
	s := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, t.Name+" - "+t.ArtistNames())
	for len(s) > 120 {
		_, n := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-n]
	}
	return strings.TrimSpace(s)
}

// stemExportDir is where the save dialog opens first: the download
// directory, or the home's music.
func (a *app) stemExportDir() string {
	if dir := a.settings.DownloadDir; dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	music := filepath.Join(home, "Music")
	if st, err := os.Stat(music); err == nil && st.IsDir() {
		return music
	}
	return home
}

// say shows one line in place of the toast, after the save.
func (a *app) say(msg string) {
	a.post(func() {
		a.toast = msg
		a.redraw()
	})
}

// saveStem asks where to put stem i and copies it there.
func (a *app) saveStem(i int) {
	mix := a.stems.mix
	if mix == nil || i < 0 || i >= len(mix.Paths) {
		return
	}
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	name := stemExportBase(*tr) + " - " + mix.Names[i] + ".wav"
	src := mix.Paths[i]
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "保存分轨",
			DefaultPath: filepath.Join(a.stemExportDir(), name),
			Filters:     []mygo.FileFilter{{Name: "WAV", Extensions: []string{"wav"}}},
		})
		if err != nil {
			a.say("保存失败：" + err.Error())
			return
		}
		if path == "" {
			return
		}
		if err := copyFile(src, path); err != nil {
			a.say("保存失败：" + err.Error())
			return
		}
		a.say("已保存到 " + filepath.Base(path))
	}()
}

// saveStemsPack asks where to put all the stems and packs them there, as a
// zip beside the song.
func (a *app) saveStemsPack() {
	mix := a.stems.mix
	if mix == nil {
		return
	}
	tr := a.pl.Current()
	if tr == nil {
		return
	}
	base := stemExportBase(*tr)
	entries := make([]zipEntry, len(mix.Paths))
	for i, p := range mix.Paths {
		entries[i] = zipEntry{src: p, name: base + " - " + mix.Names[i] + ".wav"}
	}
	go func() {
		tmp, err := os.CreateTemp("", "stems-*.zip")
		if err != nil {
			a.say("打包失败：" + err.Error())
			return
		}
		tmpPath := tmp.Name()
		tmp.Close()
		defer os.Remove(tmpPath)
		if err := writeZip(tmpPath, entries); err != nil {
			a.say("打包失败：" + err.Error())
			return
		}
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      a.win,
			Title:       "保存全部分轨",
			DefaultPath: filepath.Join(a.stemExportDir(), base+" - 分轨.zip"),
			Filters:     []mygo.FileFilter{{Name: "ZIP", Extensions: []string{"zip"}}},
		})
		if err != nil {
			a.say("保存失败：" + err.Error())
			return
		}
		if path == "" {
			return
		}
		if err := copyFile(tmpPath, path); err != nil {
			a.say("保存失败：" + err.Error())
			return
		}
		a.say(fmt.Sprintf("已保存 %d 条分轨到 %s", len(entries), filepath.Base(path)))
	}()
}

// zipEntry is a file to pack, under the name it takes in the zip.
type zipEntry struct {
	src, name string
}

// writeZip packs entries into the zip at dest.
func writeZip(dest string, entries []zipEntry) error {
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for _, e := range entries {
		if err := addToZip(zw, e); err != nil {
			zw.Close()
			f.Close()
			return err
		}
	}
	if err := zw.Close(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func addToZip(zw *zip.Writer, e zipEntry) error {
	src, err := os.Open(e.src)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil {
		return err
	}
	h, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	h.Name, h.Method = e.name, zip.Store // the stems are already WAVs
	w, err := zw.CreateHeader(h)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, src)
	return err
}

// copyFile writes src to dst, keeping the file only once it is whole.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// stemsLevelText is what a mixer row shows beside its slider: the level as
// a percentage, or the state that keeps the level out of the mix.
func stemsLevelText(mix *player.StemMix, i int) string {
	switch {
	case mix.Muted(i):
		return "静音"
	case mix.SoloAny() && !mix.Soloed(i):
		return "独奏中"
	}
	return fmt.Sprintf("%.0f%%", mix.Level(i)*100)
}
