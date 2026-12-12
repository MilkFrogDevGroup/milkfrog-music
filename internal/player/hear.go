package player

import (
	"context"
	"errors"
	"io"
	"math"
	"sync"
	"time"

	"milkfrog-music/internal/analysis"
	"milkfrog-music/internal/netease"
)

// heardFor is how much of a song is heard: a few minutes is plenty of
// bars to plan a mix from, and keeps a long episode out of memory.
const heardFor = 12 * 60

// hearFor is how long a song is given to come in and be heard, and openFor
// to begin coming in. A download that goes quiet would otherwise hold the
// hearing for ever, and no song after it would be heard, so that no mix
// would ever happen again.
const (
	openFor = 30 * time.Second
	hearFor = 2 * time.Minute
)

// HearAhead hears out this song and the one after it, in the background,
// as a song plays: what a mix between them is planned from is what each of
// them is, its tempo, where its bars fall, and where its intro ends. The
// next is heard before this one ends, so that a mix into it has something
// to go on.
//
// It runs on the main thread, as the queue does, and does nothing unless
// the settings ask for a mix. What is heard is kept beside the songs, so
// that a song is heard once however often it plays.
func (p *Player) HearAhead() {
	p.RefreshPreparation()
	if p.Analyses == nil || p.AutoMix == nil || !p.AutoMix() || p.track == nil {
		return
	}
	p.hearNow()
	p.hearNext()
}

// HearNow hears the song that plays now, asked for by what shows it rather
// than by a mix: the analysis Now Playing shows, which a song would
// otherwise be heard for only if the next one were mixed into it.
func (p *Player) HearNow() {
	if p.Analyses == nil || p.track == nil {
		return
	}
	p.hearNow()
}

// Hearing reports whether a song is being heard now.
func (p *Player) Hearing() bool { return p.hearing }

// HearAgain drops what was heard of the song id, and hears it again: for
// when what it was heard to be is worth checking, or was heard wrong.
func (p *Player) HearAgain(id int64) {
	if p.Analyses == nil {
		return
	}
	if err := p.Analyses.Forget(id); err != nil {
		return
	}
	p.hearNow()
}

// Analysis returns what the song id was heard to be, if it was heard.
func (p *Player) Analysis(id int64) (analysis.Analysis, bool) {
	return p.Analyses.Get(id)
}

// hearNow analyzes the song playing, from the stream it plays from: the
// one song whose sound is here already.
func (p *Player) hearNow() {
	if p.hearing || p.track == nil {
		return
	}
	t := *p.track
	if _, ok := p.Analyses.Get(t.ID); ok {
		return
	}
	owner := streamOwner(p.stream)
	if owner == nil {
		return
	}
	owner.retain()
	p.hearing = true
	go func() {
		ctx, cancel := context.WithTimeout(owner.background, hearFor)
		defer cancel()
		s, err := owner.completedLease(ctx)
		owner.release()
		if err == nil {
			p.hearContext(ctx, t, s)
		}
		p.post(func() {
			p.hearing = false
			if p.track != nil && p.track.ID != t.ID {
				p.HearAhead()
			}
			p.armMix()
		})
	}()
}

// hearNext analyzes the song after this one, which comes into the cache as
// it is heard: the mix into it is planned from it, so it is fetched ahead.
func (p *Player) hearNext() {
	if p.hearingNext || p.Analyses == nil {
		return
	}
	next, ok := p.following()
	if !ok || next.ID == 0 || next.ProgramID != 0 {
		return
	}
	if _, ok := p.Analyses.Get(next.ID); ok {
		return
	}
	src := p.sourceForMix(next)
	p.hearingNext, p.fetching = true, next.ID
	gen := p.gen
	go func() {
		defer src.release()
		ctx, cancel := context.WithTimeout(src.background, hearFor)
		defer cancel()
		s, err := src.completedLease(ctx)
		if err != nil {
			mixLog("could not open %d to hear it", next.ID)
		} else {
			p.hearContext(ctx, next, s)
		}
		p.post(func() {
			p.hearingNext, p.fetching = false, 0
			if gen != p.gen || p.prepared == nil || p.prepared.source != src {
				p.HearAhead()
			}
			p.armMix()
		})
	}()
}

// hearing is held while a song is analyzed, so that this one and the next
// are heard one after the other, rather than both at once beside the song
// that plays.
var hearing sync.Mutex

// hear reads a song whole and keeps what it is, unless it was heard
// already. It runs on a goroutine of its own, and lets s go.
func (p *Player) hear(t netease.Track, s Audio) {
	p.hearContext(context.Background(), t, s)
}

func (p *Player) hearContext(ctx context.Context, t netease.Track, s Audio) {
	defer s.Close()
	ctx, cancel := context.WithTimeout(ctx, hearFor)
	defer cancel()
	if p.Analyses == nil {
		return
	}
	if _, ok := p.Analyses.Get(t.ID); ok {
		return
	}
	mono, rate, err := readMono(&contextAudio{Audio: s, ctx: ctx})
	if err != nil {
		mixLog("could not read %d to hear it: %v", t.ID, err)
		return
	}
	hearing.Lock()
	defer hearing.Unlock()
	// Heard meanwhile, by the other of this song and the next.
	if _, ok := p.Analyses.Get(t.ID); ok {
		return
	}
	a, err := analysis.Analyze(mono, rate)
	if err != nil {
		mixLog("could not hear %d: %v", t.ID, err)
		return
	}
	if ctx.Err() != nil {
		return
	}
	a.ID = t.ID
	if err := p.Analyses.Put(a); err != nil {
		mixLog("could not keep what %d is: %v", t.ID, err)
	}
	mixLog("heard %d: %v bpm, sure %.2f, %d phrases, intro %v, outro %v of %v",
		t.ID, math.Round(a.BPM), a.Confidence, len(a.Phrases),
		seconds(a.IntroEnd), seconds(a.OutroStart), seconds(a.Duration))
}

// readMono reads a song whole as one channel at the rate the analysis
// hears at, a chunk at a time: a song of minutes is never held at its own
// rate.
func readMono(s Audio) ([]float32, int, error) {
	rate, ch := s.SampleRate(), s.Channels()
	if rate <= 0 || ch < 1 {
		return nil, 0, errors.New("player: the song has no sound")
	}
	d := analysis.NewDownsampler(rate)
	buf := make([]float32, 8192/ch*ch)
	mono := make([]float32, 0, len(buf)/ch)
	limit := heardFor * d.Rate()
	for len(d.Mono()) < limit {
		n, err := s.Read(buf)
		n -= n % ch
		mono = mono[:0]
		for i := 0; i < n; i += ch {
			if ch == 1 {
				mono = append(mono, buf[i])
				continue
			}
			if ch == 2 {
				mono = append(mono, (buf[i]+buf[i+1])/2)
				continue
			}
			// A wide song folds down by the same table as playback, so the
			// center channel, where the voice and the beat sit, is not lost.
			left, right := downmixFrame(ch, buf[i:i+ch])
			mono = append(mono, float32((left+right)/2))
		}
		d.Write(mono)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, 0, err
		}
		if n == 0 {
			return nil, 0, io.ErrNoProgress
		}
	}
	return d.Mono(), d.Rate(), nil
}

// Context checks are per decoded chunk; background decoders only open once the
// source is complete, so a canceled analysis never owns a blocked network read.
type contextAudio struct {
	Audio
	ctx context.Context
}

func (a *contextAudio) Read(dst []float32) (int, error) {
	if err := a.ctx.Err(); err != nil {
		return 0, err
	}
	return a.Audio.Read(dst)
}
