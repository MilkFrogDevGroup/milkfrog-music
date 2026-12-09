package player

import (
	"context"
	"errors"
	"milkfrog-music/internal/lyrics"
	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/netease"
	"os"
	"testing"
	"testing/synctest"
	"time"
)

type lyricJob struct {
	ctx    context.Context
	track  netease.Track
	finish chan []lyrics.Line
}

func lyricsBarrier(p *Player) (chan lyricJob, chan func()) {
	jobs := make(chan lyricJob, 10)
	posts := make(chan func(), 10)
	p.post = func(fn func()) { posts <- fn }
	p.ResolveLyrics = func(ctx context.Context, tr netease.Track) (lyricsource.Result, error) {
		j := lyricJob{ctx, tr, make(chan []lyrics.Line, 1)}
		jobs <- j
		return lyricsource.Result{Source: tr.Name, Lines: <-j.finish}, nil // Deliberately ignore cancellation to exercise the commit guards.
	}
	return jobs, posts
}

// Settings refreshes and A-to-B-to-A switches cancel old jobs even when a provider ignores cancellation.
func TestLyricsSourceSupersededJobs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := New(func(func()) {})
		p.Cue([]netease.Track{{ID: 1, Name: "A"}})
		p.Hold(31 * time.Second)
		p.SetLyrics(lyrics.Build("[00:00.00]old", "", ""))
		jobs, posts := lyricsBarrier(p)
		load, seek := p.TimelineVersion()
		pos := p.Position()
		p.RefreshLyrics()
		first := <-jobs
		p.RefreshLyrics()
		second := <-jobs
		if first.ctx.Err() != context.Canceled {
			t.Fatal("refresh did not cancel previous job")
		}
		lines, _ := p.Lyrics()
		if lines[0].Text != "old" {
			t.Fatal("refresh cleared lyrics before replacement")
		}
		second.finish <- lyrics.Build("[00:00.00]new", "", "")
		synctest.Wait()
		(<-posts)()
		first.finish <- lyrics.Build("[00:00.00]stale", "", "")
		synctest.Wait()
		(<-posts)()
		lines, _ = p.Lyrics()
		if lines[0].Text != "new" {
			t.Fatal("late refresh overwrote current lyrics")
		}
		l, s := p.TimelineVersion()
		if l != load || s != seek || p.Position() != pos {
			t.Fatal("refresh reloaded audio")
		}
		p.RefreshLyrics()
		oldA := <-jobs
		p.Cue([]netease.Track{{ID: 2, Name: "B"}})
		p.RefreshLyrics()
		b := <-jobs
		p.Cue([]netease.Track{{ID: 1, Name: "new A identity"}})
		p.RefreshLyrics()
		newA := <-jobs
		newA.finish <- lyrics.Build("[00:00.00]final A", "", "")
		synctest.Wait()
		(<-posts)()
		for _, j := range []lyricJob{oldA, b} {
			j.finish <- lyrics.Build("[00:00.00]wrong", "", "")
			synctest.Wait()
			(<-posts)()
		}
		lines, _ = p.Lyrics()
		if lines[0].Text != "final A" || p.LyricsSource() != "new A identity" {
			t.Fatal("old identity overwrote A")
		}
	})
}

// Clearing the queue cancels requests and all-provider failure clears old lyrics rather than retaining a disabled source.
func TestLyricsSourceClearAndFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := New(func(func()) {})
		p.Cue([]netease.Track{{ID: 1}})
		jobs, posts := lyricsBarrier(p)
		p.RefreshLyrics()
		j := <-jobs
		if !p.RemoveQueue(0) || j.ctx.Err() != context.Canceled {
			t.Fatal("empty queue did not cancel lyrics")
		}
		j.finish <- lyrics.Build("[00:00.00]late", "", "")
		synctest.Wait()
		(<-posts)()
		lines, _ := p.Lyrics()
		if p.Current() != nil || len(lines) != 0 {
			t.Fatal("late request resurrected empty queue lyrics")
		}
		p.Cue([]netease.Track{{ID: 2}})
		p.SetLyricsResult(lyricsource.Result{Source: lyricsource.QQMusic, Lines: lyrics.Build("[00:00.00]disabled", "", "")})
		p.ResolveLyrics = func(context.Context, netease.Track) (lyricsource.Result, error) {
			return lyricsource.Result{}, errors.New("all unavailable")
		}
		p.RefreshLyrics()
		synctest.Wait()
		(<-posts)()
		lines, loaded := p.Lyrics()
		if len(lines) != 0 || !loaded || p.LyricsSource() != "" {
			t.Fatal("all-fail did not clear disabled lyrics")
		}
	})
}

// Pause, resume and seek during buffering change transport intent, not the independent lyric request.
func TestLyricsSourceTransportDoesNotRequestAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := New(func(func()) {})
		p.Cue([]netease.Track{{ID: 1}})
		p.loading, p.playing = true, true
		jobs, posts := lyricsBarrier(p)
		p.RefreshLyrics()
		j := <-jobs
		p.TogglePlay()
		if p.Playing() {
			t.Fatal("pause failed")
		}
		p.Seek(5 * time.Second)
		p.TogglePlay()
		if !p.Playing() {
			t.Fatal("resume failed")
		}
		if j.ctx.Err() != nil {
			t.Fatal("transport canceled lyrics")
		}
		select {
		case <-jobs:
			t.Fatal("transport issued another lyric request")
		default:
		}
		j.finish <- lyrics.Build("[00:00.00]same request", "", "")
		synctest.Wait()
		(<-posts)()
		if p.Position() != 5*time.Second || !p.Playing() {
			t.Fatal("lyric completion changed transport")
		}
	})
}

// A downloaded file played from the local list still asks for its words: a
// local queue keeps the audio off the network, not the lyrics.
func TestLocalQueueDownloadsAskForLyrics(t *testing.T) {
	p, posts, _ := preloadFixture(t)
	p.LocalAudio = func(context.Context, int64) (*os.File, int64, error) {
		f, err := os.Open("testdata/seek.mp3")
		return f, 0, err
	}
	asked := make(chan netease.Track, 1)
	p.ResolveLyrics = func(_ context.Context, tr netease.Track) (lyricsource.Result, error) {
		asked <- tr
		return lyricsource.Result{Source: lyricsource.NetEase, Lines: lyrics.Build("[00:00.00]words", "", "")}, nil
	}
	p.PlayLocalQueue([]netease.Track{{ID: 7, Name: "Downloaded", Duration: 5000}}, 0)
	for p.loading {
		next(t, posts)
	}
	select {
	case tr := <-asked:
		if tr.ID != 7 {
			t.Fatalf("asked for track %d", tr.ID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("local playback never asked for lyrics")
	}
	for {
		if lines, loaded := p.Lyrics(); loaded && len(lines) == 1 && lines[0].Text == "words" {
			return
		}
		next(t, posts)
	}
}
