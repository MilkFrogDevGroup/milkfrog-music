//go:build !windows && !android && !ios

package stems

// ortChar is ORTCHAR_T on these platforms: a plain C char.
type ortChar = byte

// ortPath passes model as ONNX Runtime wants it.
func ortPath(model string) *ortChar { return cstring(model) }
