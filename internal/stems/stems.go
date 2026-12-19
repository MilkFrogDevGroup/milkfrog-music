// Package stems separates a song into the instruments it is made of, four
// or six, on the device: htdemucs through ONNX Runtime, which it loads
// without cgo. A separation wants several gigabytes of memory, so the app
// runs one in a child process (Worker); nothing is uploaded.
//go:build !android && !ios

package stems

import (
	"errors"
	"os"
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

// libDir is the directory a runtime variant lives in: the CPU runtime at
// lib, and the GPU runtime beside it at lib/gpu, so a fallback to the CPU
// can replace its library without overwriting the one a process loaded.
func (s Store) libDir(gpu bool) string {
	if gpu {
		return filepath.Join(s.Root, "lib", "gpu")
	}
	return filepath.Join(s.Root, "lib")
}

// LibPath is where the CPU ONNX Runtime is, or downloads to.
func (s Store) LibPath() string {
	return filepath.Join(s.Root, "lib", runtimeLibName())
}

// LibPathFor is where a runtime variant's ONNX Runtime is, or downloads to.
func (s Store) LibPathFor(gpu bool) string {
	return filepath.Join(s.libDir(gpu), runtimeLibName())
}

// ModelPath is where a mode's model is, or downloads to.
func (s Store) ModelPath(m Mode) string {
	return filepath.Join(s.Root, m.ModelFile())
}

// Installed reports whether a mode's model and the runtime that runs it are
// in the store, whole: the files are read, and checked against their
// digests, so it costs a moment.
func (s Store) Installed(m Mode) bool {
	md, ok := models[m]
	if !ok || !Available() {
		return false
	}
	gpu := useGPU.Load()
	lib, ok := nativeLibFor(gpu)
	if !ok {
		return false
	}
	dir := s.libDir(gpu)
	for _, a := range lib.archives() {
		for _, p := range a.parts {
			if !partMatches(filepath.Join(dir, p.name), p) {
				return false
			}
		}
	}
	return matches(s.ModelPath(m), md.size, md.sha256)
}

// Present reports whether a mode's model and a runtime variant look
// installed, without reading them: the quick check the pane uses.
func (s Store) Present(m Mode, gpu bool) bool {
	md, ok := models[m]
	if !ok || !Available() {
		return false
	}
	lib, ok := nativeLibFor(gpu)
	if !ok {
		return false
	}
	if info, err := os.Stat(s.ModelPath(m)); err != nil || info.Size() != md.size {
		return false
	}
	dir := s.libDir(gpu)
	for _, a := range lib.archives() {
		for _, p := range a.parts {
			if info, err := os.Stat(filepath.Join(dir, p.name)); err != nil || info.Size() != p.size {
				return false
			}
		}
	}
	return true
}

// DownloadSize is how many bytes Download downloads for a mode: the model,
// and the selected runtime's archives.
func (s Store) DownloadSize(m Mode) int64 {
	return s.DownloadSizeFor(m, useGPU.Load())
}

// DownloadSizeFor is DownloadSize for the CPU runtime, or the GPU one.
func (s Store) DownloadSizeFor(m Mode, gpu bool) int64 {
	md, ok := models[m]
	if !ok {
		return 0
	}
	n := md.size
	if lib, ok := nativeLibFor(gpu); ok {
		for _, a := range lib.archives() {
			n += a.size
		}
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
