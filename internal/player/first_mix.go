package player

import (
	"time"

	"github.com/egoist/mygo/audio"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

func (p *Player) newPlay(t netease.Track) {
	p.firstMix = nil
	p.finished = false
	p.report.reset(t)
	if notify := p.FirstPlayed; notify != nil || t.Ref.Source.Private() {
		p.report.mu.Lock()
		gen := p.report.gen
		p.report.mu.Unlock()
		p.firstMix = audio.NewFirstMix(func(at time.Time) {
			if notify != nil {
				notify(t, at)
			}
			if t.Ref.Source.Private() {
				p.post(func() {
					if p.info == nil || p.info.Provider != t.Ref.Source || p.localOnly {
						return
					}
					p.report.mu.Lock()
					if gen != p.report.gen || p.report.mixed {
						p.report.mu.Unlock()
						return
					}
					p.report.mixed = true
					p.report.mu.Unlock()
					sendPlaybackReport(sourcepkg.PlaybackReport{Track: t.Ref, Source: t.Ref.Source, StartedAt: at})
					p.observePlaybackReport(at)
				})
			}
		})
	}
}

func (p *Player) repeatPlay() {
	if p.out != nil && p.track != nil {
		p.newPlay(*p.track)
		p.out.WatchFirstMix(p.firstMix)
	}
}
