package player

import (
	"errors"
	"io"
	"math"
	"sync"
	"time"

	"netease-music-mygo/internal/analysis"
	"netease-music-mygo/internal/netease"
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
	if p.Analyses == nil || p.AutoMix == nil || !p.AutoMix() || p.track == nil {
		return
	}
	p.hearNow()
	p.hearNext()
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
	src, err := p.OpenAudio()
	if err != nil {
		return
	}
	p.hearing = true
	go func() {
		p.hear(t, src)
		p.post(func() {
			p.hearing = false
			// Another song played while this one was heard: hear that
			// one instead.
			if p.track != nil && p.track.ID != t.ID {
				p.HearAhead()
			}
			// What both songs are is known now: the mix between them can
			// be planned.
			p.armMix()
		})
	}()
}

// hearNext analyzes the song after this one, which comes into the cache as
// it is heard: the mix into it is planned from it, so it is fetched ahead.
func (p *Player) hearNext() {
	if p.hearingNext || p.at < 0 || p.at+1 >= len(p.order) || p.Cache == nil {
		return
	}
	next := p.queue[p.order[p.at+1]]
	if next.ID == 0 || next.ProgramID != 0 {
		return
	}
	if _, ok := p.Analyses.Get(next.ID); ok {
		return
	}
	level := "exhigh"
	if p.Quality != nil {
		level = p.Quality()
	}
	p.hearingNext = true
	p.fetching = next.ID
	go func() {
		// Opened apart, so that a server that never answers does not hold
		// the hearing, and every song after this one with it.
		type opened struct {
			s   stream
			err error
		}
		ch := make(chan opened, 1)
		go func() {
			_, s, err := p.open(next, level)
			ch <- opened{s, err}
		}()
		var o opened
		select {
		case o = <-ch:
		case <-time.After(openFor):
			mixLog("%d did not begin to come in within %v", next.ID, openFor)
			go func() {
				if o := <-ch; o.s != nil {
					o.s.Close()
				}
			}()
			o = opened{err: errNoAnswer}
		}
		if o.err != nil {
			mixLog("could not open %d to hear it: %v", next.ID, o.err)
		} else {
			p.hear(next, o.s)
		}
		p.post(func() {
			p.hearingNext = false
			p.fetching = 0
			// The song after this one changed while it was fetched: fetch
			// the one there is now.
			if p.at >= 0 && p.at+1 < len(p.order) && p.queue[p.order[p.at+1]].ID != next.ID {
				p.HearAhead()
			}
			p.armMix()
		})
	}()
}

// errNoAnswer is what a song that never began to come in is heard as.
var errNoAnswer = errors.New("player: no answer")

// hearing is held while a song is analyzed, so that this one and the next
// are heard one after the other, rather than both at once beside the song
// that plays.
var hearing sync.Mutex

// hear reads a song whole and keeps what it is, unless it was heard
// already. It runs on a goroutine of its own, and lets s go.
func (p *Player) hear(t netease.Track, s Audio) {
	defer s.Close()
	giveUp := time.AfterFunc(hearFor, func() { s.Close() })
	defer giveUp.Stop()
	if p.Analyses == nil {
		return
	}
	if _, ok := p.Analyses.Get(t.ID); ok {
		return
	}
	mono, rate, err := readMono(s)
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
			mono = append(mono, (buf[i]+buf[i+1])/2)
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
