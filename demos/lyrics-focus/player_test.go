package main

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Mode clicks cycle all modes, and previous restores the song chosen before a shuffle.
func TestPlayerTransport(t *testing.T) {
	a := newDemo()
	a.playing = false
	tt := demoFrame(a)
	click(t, tt, "播放模式：列表循环")
	if a.mode != shuffleQueue {
		t.Fatal("mode did not switch to shuffle")
	}
	click(t, tt, "下一首")
	if a.song == 0 || a.position != 0 || a.playing {
		t.Fatal("next lost paused state or did not change track")
	}
	click(t, tt, "上一首")
	if a.song != 0 {
		t.Fatal("previous did not restore shuffle history")
	}
	click(t, tt, "播放模式：随机播放")
	if a.mode != repeatTrack {
		t.Fatal("mode did not switch to repeat one")
	}
	click(t, tt, "下一首")
	if a.song != 1 {
		t.Fatal("manual next was trapped in repeat one")
	}
	click(t, tt, "播放模式：单曲循环")
	if a.mode != loopQueue {
		t.Fatal("mode did not wrap to queue loop")
	}
	click(t, tt, "切换到封面")
	click(t, tt, "上一首")
	if a.song != 0 || a.playerPage != "cover" {
		t.Fatal("cover previous did not preserve page")
	}
	click(t, tt, "播放/暂停")
	if !a.playing {
		t.Fatal("cover play did not start")
	}
	click(t, tt, "查看歌词")
	if a.playerPage != "lyrics" {
		t.Fatal("artwork did not switch to lyrics")
	}
}

// Saving from the sheet remembers each song's memberships and supports multiple playlists.
func TestPlaylistSelection(t *testing.T) {
	a := newDemo()
	a.playing = false
	a.openCover()
	tt := demoFrame(a)
	click(t, tt, "添加到歌单")
	tt.Advance(time.Second)
	click(t, tt, "歌单 夜间漫游")
	click(t, tt, "歌单 林间来信")
	if !a.saved["demo-0"][1] || !a.saved["demo-0"][2] {
		t.Fatal("multi-select did not save memberships")
	}
	click(t, tt, "完成歌单选择")
	tt.Advance(time.Second)
	click(t, tt, "下一首")
	click(t, tt, "添加到歌单")
	tt.Advance(time.Second)
	if a.saved[a.trackKey()][1] {
		t.Fatal("another song inherited membership")
	}
	click(t, tt, "歌单 夜间漫游")
	click(t, tt, "完成歌单选择")
	tt.Advance(time.Second)
	click(t, tt, "上一首")
	click(t, tt, "添加到歌单")
	tt.Advance(time.Second)
	click(t, tt, "歌单 夜间漫游")
	if a.saved["demo-0"][1] || !a.saved["demo-0"][2] || !a.saved["demo-1"][1] {
		t.Fatal("removing membership changed another playlist or song")
	}
	tt.Key(0, ui.KeyEscape)
	if a.playlistsOpen {
		t.Fatal("Escape did not dismiss playlist sheet")
	}
	tt.Advance(time.Second)
	if a.playerPage != "cover" || a.playing {
		t.Fatal("sheet lost underlying player state")
	}
}

// Queue selection keeps the original collection when the visible browsing page changes.
func TestQueueSource(t *testing.T) {
	a := newDemo()
	a.closed = true
	a.openPage("album")
	a.playCollection(0, time.Unix(1000, 0))
	a.playing = false
	a.openPage("artist")
	tt := demoFrame(a)
	click(t, tt, "打开播放队列")
	tt.Advance(time.Second)
	click(t, tt, "队列播放 Holocene")
	if !a.collectionAlbum || a.collectionSong != 2 || a.page != "artist" || !a.playing {
		t.Fatal("queue replaced the original album with visible artist songs")
	}
	click(t, tt, "关闭播放队列")
	tt.Advance(time.Second)
	click(t, tt, "打开播放页面")
	click(t, tt, "下一首")
	if a.current().title != "Towers" {
		t.Fatal("cover next did not follow album queue")
	}
	click(t, tt, "上一首")
	if a.current().title != "Holocene" {
		t.Fatal("previous did not return within album queue")
	}
}

// Reaching the end loops the same song or advances the queue according to its mode.
func TestPlaybackCompletion(t *testing.T) {
	for _, mode := range []playbackMode{loopQueue, shuffleQueue, repeatTrack} {
		t.Run(mode.String(), func(t *testing.T) {
			a := newDemo()
			now := time.Unix(1000, 0)
			a.mode = mode
			a.anchor = now
			a.seek(a.current().duration, now)
			a.finish(now)
			want := 1
			if mode == repeatTrack {
				want = 0
			}
			validSong := a.song == want
			if mode == shuffleQueue {
				validSong = a.song != 0
			}
			if !validSong || a.position != 0 || !a.playing {
				t.Fatal("completion did not honor mode or reset playback position")
			}
		})
	}
}

// On a short phone the artwork leaves room to seek, pause, and open the playlist sheet.
func TestCompactPlayerControls(t *testing.T) {
	a := newDemo()
	a.playing = false
	a.openCover()
	tt := ui.NewTester(a.view, 320, 640)
	tt.SetInsets(28, 0, 24, 0)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	click(t, tt, "播放/暂停")
	if !a.playing {
		t.Fatal("compact play control did not start playback")
	}
	click(t, tt, "添加到歌单")
	tt.Advance(time.Second)
	click(t, tt, "歌单 夜间漫游")
	if !a.saved["demo-0"][1] {
		t.Fatal("compact sheet did not add song")
	}
	click(t, tt, "完成歌单选择")
	tt.Advance(time.Second)
	click(t, tt, "切换到歌词")
	click(t, tt, "下一首")
	click(t, tt, "罗马音")
	click(t, tt, "翻译")
	if !a.romanized || a.translated {
		t.Fatal("compact language controls did not receive input")
	}
}
