//go:build android || ios

package stems

import "context"

// Available reports there is no ONNX Runtime for this platform. Installed
// says so too, and Download fails with ErrUnavailable; WriteMix, which needs
// no runtime, works.
func Available() bool { return false }

func nativeLib() (nativeFile, bool) { return nativeFile{}, false }

// Separate cannot run here: these platforms have no runtime to run it in.
func (s Store) Separate(ctx context.Context, m Mode, input string, frames int64, dir string, progress func(done, total int64)) error {
	return ErrUnavailable
}
