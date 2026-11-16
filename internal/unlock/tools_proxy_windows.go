package unlock

import (
	"syscall"
	"unsafe"
)

// WinHTTP returns the current user's active WinINet proxy configuration. Each
// returned string is GlobalAlloc-owned and must be released with GlobalFree.
func toolSystemProxy() (server, bypass string) {
	var config struct {
		autoDetect                        int32
		autoConfigURL, proxy, proxyBypass *uint16
	}
	get := syscall.NewLazyDLL("winhttp.dll").NewProc("WinHttpGetIEProxyConfigForCurrentUser")
	if get.Find() != nil {
		return
	}
	ok, _, _ := get.Call(uintptr(unsafe.Pointer(&config)))
	free := syscall.NewLazyDLL("kernel32.dll").NewProc("GlobalFree")
	for _, p := range []*uint16{config.autoConfigURL, config.proxy, config.proxyBypass} {
		if p != nil {
			defer free.Call(uintptr(unsafe.Pointer(p)))
		}
	}
	if ok == 0 {
		return
	}
	return toolWideString(config.proxy), toolWideString(config.proxyBypass)
}

func toolWideString(p *uint16) string {
	if p == nil {
		return ""
	}
	var text []uint16
	for i := 0; i < 32768; i++ {
		ch := *(*uint16)(unsafe.Add(unsafe.Pointer(p), uintptr(i)*2))
		if ch == 0 {
			break
		}
		text = append(text, ch)
	}
	return syscall.UTF16ToString(text)
}
