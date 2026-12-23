package library

import (
	"context"
	"os"
	"strings"

	"github.com/egoist/mygo"
)

// A transferred ParcelFileDescriptor belongs to Go. Never abandon a native
// call returning an fd on context cancellation: receive it and close it.
type PlatformStorage struct{}

func storageCall(method string, args map[string]string, result any) error {
	return mygo.Native("milkfrogDownloads").Call(context.Background(), method, args, result)
}

func PickDirectory(*mygo.Window, string) (string, error) {
	var s string
	err := storageCall("pick", nil, &s)
	return s, err
}

// SkinFile is a skin the listener picked from the system file browser.
type SkinFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// PickSkinFile opens the system file browser and reads the chosen file. An
// empty Name means the listener went back without choosing anything.
func PickSkinFile() (SkinFile, error) {
	var f SkinFile
	err := storageCall("pickSkin", nil, &f)
	return f, err
}

func (PlatformStorage) Create(dir, name string) (string, error) {
	var s string
	err := storageCall("create", map[string]string{"dir": dir, "name": name}, &s)
	return s, err
}

func storageFD(p, mode string) (*os.File, error) {
	var fd int
	err := storageCall("open", map[string]string{"uri": p, "mode": mode}, &fd)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), p), nil
}

func (PlatformStorage) Write(ctx context.Context, p, src string) error {
	if !strings.HasPrefix(p, "content://") {
		return diskStorage{}.Write(ctx, p, src)
	}
	f, err := storageFD(p, "w")
	if err != nil {
		return err
	}
	return copyAudio(ctx, f, src)
}

func (PlatformStorage) Open(p string) (*os.File, error) {
	if !strings.HasPrefix(p, "content://") {
		return os.Open(p)
	}
	return storageFD(p, "r")
}

func (PlatformStorage) Publish(p, name string) (string, error) {
	if !strings.HasPrefix(p, "content://") {
		return diskStorage{}.Publish(p, name)
	}
	var final string
	err := storageCall("publish", map[string]string{"uri": p, "name": name}, &final)
	return final, err
}

func (PlatformStorage) Remove(p string) error {
	if !strings.HasPrefix(p, "content://") {
		return os.Remove(p)
	}
	return storageCall("delete", map[string]string{"uri": p}, nil)
}

func (PlatformStorage) Recover(dir, name, p string) error {
	return storageCall("recover", map[string]string{"dir": dir, "name": name, "uri": p}, nil)
}

// MusicRoot is the folder the scan reads, which the sidebar's tree hangs
// under. A phone's files are found through the media store rather than a
// folder, so there is none to name.
func MusicRoot() string { return "" }

// listMusic reads the device's music library, or the document trees the
// listener chose in the settings when there are any.
func listMusic(ctx context.Context, roots []string) ([]musicFile, error) {
	var files []musicFile
	err := storageCall("scanMusic", map[string]string{"roots": strings.Join(roots, "\n")}, &files)
	if err == nil {
		err = ctx.Err()
	}
	return files, err
}

func OpenDownloadDirectory(dir string) error {
	return storageCall("openDownloadDirectory", map[string]string{"dir": dir}, nil)
}
func defaultRecoveryDir(old bool) (string, error) {
	if old {
		return "legacy-downloads", nil
	}
	return "", nil
}
