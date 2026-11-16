package player

import (
	"time"

	"github.com/egoist/mygo/audio"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/lyricsource"
	"netease-music-mygo/internal/netease"
)

// These set a player up as it would be after loading, without loading
// anything, for the tests of the views that show it.

// Cue makes tracks the queue, in order, with the first current.
func (p *Player) Cue(tracks []netease.Track) {
	p.queueRevision++
	p.queue = append([]netease.Track(nil), tracks...)
	p.queueIDs, p.source, p.sourceIDs = nil, nil, nil
	p.round, p.history = nil, nil
	for _, track := range tracks {
		id := p.newQueueID()
		p.queueIDs = append(p.queueIDs, id)
		p.source = append(p.source, track)
		p.sourceIDs = append(p.sourceIDs, id)
		p.round = append(p.round, id)
	}
	p.roundAt = 0
	p.transitionDir = 1
	p.identityOrder()
	p.track = &p.queue[0]
}

// SetLyrics gives the current track lines, as loaded.
func (p *Player) SetLyrics(lines []lyrics.Line) {
	p.SetLyricsResult(lyricsource.Result{Lines: lines})
}

// SetLyricsResult gives the current track lyrics and their committed provider.
func (p *Player) SetLyricsResult(result lyricsource.Result) {
	p.lyrics, p.lyricSource, p.lyricsLoaded = result.Lines, result.Source, true
}

// Hold makes the player play at pos with nothing to play: its position
// stays there.
func (p *Player) Hold(pos time.Duration) {
	p.pending = pos
	p.playing = true
}

// Attach makes out the current track's audio, playing.
func (p *Player) Attach(out *audio.Player) {
	p.out = out
	p.playing = true
}

// SetStream makes st what the current track streams.
func (p *Player) SetStream(st *netease.Stream) { p.info = st }
