package player

import (
	"github.com/egoist/mygo/audio"
	"testing"
	"time"
)

// Pending and paused 1ms seeks invalidate lyric effects even without asynchronous playback.
func TestIslandTimelineSeeks(t *testing.T) {
	p := New(func(func()) {})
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
	if l != load || s != seek+2 || p.seeking || p.seekGen != 17 {
		t.Fatal("paused seek was invisible or became asynchronous")
	}
	p.SetVolume(.3)
	_, after := p.TimelineVersion()
	if after != s {
		t.Fatal("volume change reset lyric timeline")
	}
}
