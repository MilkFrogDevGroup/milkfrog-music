package player

import (
	"github.com/egoist/mygo/audio"
	"testing"
	"time"
)

// Pending and paused seeks invalidate lyric effects immediately, even when
// the decoder jump waits for bytes off the UI thread.
func TestIslandTimelineSeeks(t *testing.T) {
	posts := make(chan func(), 4)
	p := New(func(fn func()) { posts <- fn })
	p.seekGen = 17
	load, seek := p.TimelineVersion()
	p.Seek(time.Millisecond)
	l, s := p.TimelineVersion()
	if l != load || s != seek+1 || p.Position() != time.Millisecond {
		t.Fatal("pending seek was invisible to lyrics")
	}
	out := audio.NewPlayer(silence{})
	defer out.Close()
	p.out = out
	p.Seek(2 * time.Millisecond)
	l, s = p.TimelineVersion()
	if l != load || s != seek+2 || !p.seeking || p.seekGen != 18 || p.Position() != 2*time.Millisecond {
		t.Fatal("paused seek was invisible while waiting for the decoder")
	}
	next(t, posts)
	if p.seeking || out.Playing() {
		t.Fatal("paused seek did not settle without starting playback")
	}
	if _, landed := p.TimelineVersion(); landed != s {
		t.Fatal("landing the seek reset lyric effects a second time")
	}
	p.SetVolume(.3)
	_, after := p.TimelineVersion()
	if after != s {
		t.Fatal("volume change reset lyric timeline")
	}
}
