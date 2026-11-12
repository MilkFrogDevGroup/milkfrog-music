//go:build !windows

package app

import "github.com/egoist/mygo"

// macOS retains the original nonactivating panel above the menu bar.
func newNotchWindow(_ *app, opts mygo.WindowOptions) *mygo.Window { return mygo.NewWindow(opts) }
func notchCursorPoint(_ *notch) mygo.Point                        { return cursorPoint() }
