//go:build !windows && (!darwin || ios) && (!linux || android)

package player

import "errors"

func checkDesktopM4A(string) error { return errors.New("player: desktop AAC decoder unavailable") }
