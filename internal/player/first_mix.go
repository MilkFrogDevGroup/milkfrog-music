package player

import (
	"time"

	"github.com/egoist/mygo/audio"

	"milkfrog-music/internal/netease"
)

func (p *Player) newPlay(t netease.Track) {
	p.firstMix = nil
	p.finished = false
	p.report.reset(t)
	if notify := p.FirstPlayed; notify != nil {
		p.firstMix = audio.NewFirstMix(func(at time.Time) { notify(t, at) })
	}
}

func (p *Player) repeatPlay() {
	if p.out != nil && p.track != nil {
		p.newPlay(*p.track)
		p.out.WatchFirstMix(p.firstMix)
	}
}
