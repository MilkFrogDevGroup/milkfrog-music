// Package stems separates a song into the instruments it is made of, four
// or six, on the device: htdemucs through ONNX Runtime, which it loads
// without cgo. A separation wants several gigabytes of memory, so the app
// runs one in a child process (Worker); nothing is uploaded.
package stems

import (
	"errors"
	"path/filepath"
	"runtime"
)

const (
	// SampleRate is the rate of the mix the model takes, and of each stem.
	SampleRate = 44100
	// SegmentFrames is the frames the model takes at a time: 7.8 seconds.
	SegmentFrames = 343980
)

// A Mode is how many stems a separation makes.
type Mode int

const (
	Four Mode = 4
	Six  Mode = 6
)

// Names returns the stems of a mode, in the order the model writes them.
func (m Mode) Names() []string {
	if m == Six {
		return []string{"drums", "bass", "other", "vocals", "guitar", "piano"}
	}
	return []string{"drums", "bass", "other", "vocals"}
}

// ModelFile returns the mode's model, named as its repository has it.
func (m Mode) ModelFile() string {
	if m == Six {
		return "htdemucs_6s_fp16weights.onnx"
	}
	return "htdemucs_fp16weights.onnx"
}

// A model is a mode's file: its bytes, and their digest.
type model struct {
	size   int64
	sha256 string
}

var models = map[Mode]model{
	Four: {165612636, "d05c269d0178d2a72ad484b10b11dd370193fc923201c3b27a99f848745db70a"},
	Six:  {136428532, "7ce55792e2231c93fbf92de95f5fd5b3a5e6c89f7db690dfd693e8f1dce56869"},
}

// ErrUnavailable says there is no ONNX Runtime for this platform.
var ErrUnavailable = errors.New("stems: no ONNX Runtime for this platform")

// A Store holds a root directory's models, the ONNX Runtime that runs them
// and the separated stems.
type Store struct{ Root string }

// LibPath is where the ONNX Runtime is, or downloads to.
func (s Store) LibPath() string {
	return filepath.Join(s.Root, "lib", runtimeLibName())
}

// ModelPath is where a mode's model is, or downloads to.
func (s Store) ModelPath(m Mode) string {
	return filepath.Join(s.Root, m.ModelFile())
}

// Installed reports whether a mode's model and the runtime that runs it are
// in the store, whole: both files are read, and checked against their
// digests, so it costs a moment.
func (s Store) Installed(m Mode) bool {
	md, ok := models[m]
	if !ok || !Available() {
		return false
	}
	lib, ok := nativeLib()
	if !ok {
		return false
	}
	for _, p := range lib.parts {
		if !matches(filepath.Join(s.Root, "lib", p.name), p.size, p.sha256) {
			return false
		}
	}
	return matches(s.ModelPath(m), md.size, md.sha256)
}

// DownloadSize is how many bytes Download downloads for a mode: the model,
// and the runtime's archive.
func (s Store) DownloadSize(m Mode) int64 {
	md, ok := models[m]
	if !ok {
		return 0
	}
	n := md.size
	if lib, ok := nativeLib(); ok {
		n += lib.archiveSize
	}
	return n
}

// runtimeLibName is ONNX Runtime's library, as each system names it.
func runtimeLibName() string {
	switch runtime.GOOS {
	case "darwin":
		return "libonnxruntime.dylib"
	case "windows":
		return "onnxruntime.dll"
	}
	return "libonnxruntime.so"
}

// platform is GOOS-GOARCH, the key of the runtime library's manifest.
func platform() string { return runtime.GOOS + "-" + runtime.GOARCH }
