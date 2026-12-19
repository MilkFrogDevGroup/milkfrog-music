//go:build android || ios

package stems

// Available reports there is no ONNX Runtime for this platform. The mobile
// build leaves the stems package out altogether; these two reports remain so
// the package still builds when listed on its own.
func Available() bool { return false }

// GPUReady reports there is no CUDA runtime on mobile.
func GPUReady() bool { return false }
