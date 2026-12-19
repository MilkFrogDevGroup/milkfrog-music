//go:build android || ios

package player

import "errors"

// Mobile builds leave the stems mixer out. Only the shared player's type and
// entry points remain, so the stems path can never be selected here.
type StemMix struct {
	TrackID int64
}

func (p *Player) SetStemMix(*StemMix) {}
func (p *Player) StemMix() *StemMix   { return nil }
func (p *Player) StemsPlaying() bool  { return false }

func openStems(*StemMix) (stream, error) {
	return nil, errors.New("player: stems are not available on mobile")
}
