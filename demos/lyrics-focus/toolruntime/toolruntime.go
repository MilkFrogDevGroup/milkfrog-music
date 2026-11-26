// Package toolruntime packages Android executable bootstraps and locates their
// OS-managed nativeLibraryDir. Large tool resources are installed on demand.
package toolruntime

// Runtime describes the packaged Android tool environment.
//
//mygo:native
type Runtime interface {
 // Environment returns ABI, private directories and bootstrap directory as JSON.
 Environment() (string, error)
 // InspectAudio verifies a private-cache audio file with Android's extractor and decoder.
 InspectAudio(path string) (string, error)
}
