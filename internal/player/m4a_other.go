//go:build !windows && (!darwin || ios) && (!linux || android) && (!android || !cgo)

package player

import "errors"

const supportsM4A = false

func openM4AStream(*download, bool) (stream, error) {
	return nil, errors.New("player: AAC decoder unavailable")
}
