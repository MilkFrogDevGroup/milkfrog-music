//go:build windows

package stems

import (
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	procSetDefaultDllDirectories = kernel32.NewProc("SetDefaultDllDirectories")
	procAddDllDirectory          = kernel32.NewProc("AddDllDirectory")
	procSetDllDirectoryW         = kernel32.NewProc("SetDllDirectoryW")
)

// prepareLibraryDir adds dir to the DLL search path, so a provider loaded
// by ONNX Runtime finds the CUDA and cuDNN libraries beside it rather than
// only those installed on the machine.
func prepareLibraryDir(dir string) {
	const loadLibrarySearchDefaultDirs = 0x00001000
	if procSetDefaultDllDirectories.Find() == nil {
		procSetDefaultDllDirectories.Call(loadLibrarySearchDefaultDirs)
	}
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return
	}
	if procAddDllDirectory.Find() == nil {
		procAddDllDirectory.Call(uintptr(unsafe.Pointer(p)))
	}
	if procSetDllDirectoryW.Find() == nil {
		procSetDllDirectoryW.Call(uintptr(unsafe.Pointer(p)))
	}
}

// nvidiaDriver reports whether an NVIDIA driver is installed: its
// nvcuda.dll comes with the driver, not with the CUDA libraries.
func nvidiaDriver() bool {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	_, err := os.Stat(filepath.Join(root, "System32", "nvcuda.dll"))
	return err == nil
}

// openLibrary loads the DLL at path, which stays loaded for the process.
func openLibrary(path string) (uintptr, error) {
	h, err := syscall.LoadLibrary(path)
	return uintptr(h), err
}

func librarySymbol(h uintptr, name string) (uintptr, error) {
	return syscall.GetProcAddress(syscall.Handle(h), name)
}
