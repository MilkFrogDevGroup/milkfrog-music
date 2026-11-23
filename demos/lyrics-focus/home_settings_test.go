package main

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

// Opening a created playlist starts its chosen track without losing it across settings and player navigation.
func TestHomePlaylistNavigation(t *testing.T) {
	a := newDemo()
	a.playing = false
	a.openHome()
	tt := demoFrame(a)
	click(t, tt, "打开歌单 奶蛙的散步时间")
	click(t, tt, "歌单播放 夜の余白")
	if a.current().title != "夜の余白" || !a.playing || a.position != 0 {
		t.Fatal("playlist input failed to select track")
	}
	click(t, tt, "返回首页")
	click(t, tt, "打开设置")
	click(t, tt, "主题 系统取色")
	if a.settings.theme != themeSystem || a.current().title != "夜の余白" {
		t.Fatal("theme change lost current track")
	}
	click(t, tt, "返回音乐")
	if a.page != "home" {
		t.Fatal("settings returned to wrong page")
	}
	click(t, tt, "打开播放页面")
	click(t, tt, "收起播放页面")
	if a.page != "home" || !a.closed {
		t.Fatal("player did not restore home")
	}
	click(t, tt, "打开歌单 我喜欢")
	click(t, tt, "歌单播放 1% Battery Girl 低电量女孩")
	if a.song != 0 {
		t.Fatal("liked playlist did not play favorite")
	}
}

// Reordering lyric sources carries the source's enabled state, including after rebuilding the view.
func TestSettingsSourceReorder(t *testing.T) {
	a := newDemo()
	a.playing = false
	a.settings.sourceEnabled = [2]bool{true, false}
	a.openHome()
	a.openSettings()
	tt := demoFrame(a)
	a.settings.scroll.ScrollTo(0, 440, ui.Animation{})
	tt.Frame()
	tt.Advance(time.Second)
	click(t, tt, "下移网易云音乐")
	if a.settings.sources[1] != "网易云音乐" || !a.settings.sourceEnabled[1] || a.settings.sourceEnabled[0] {
		t.Fatal("source toggles detached from identities")
	}
	click(t, tt, "启用QQ 音乐")
	tt.Frame()
	if !a.settings.sourceEnabled[0] {
		t.Fatal("source switch failed after reorder")
	}
}

// Favorite membership is derived from saved tracks, so changing a like updates the home playlist.
func TestHomeFavorites(t *testing.T) {
	a := newDemo()
	a.playing = false
	a.openHome()
	tt := demoFrame(a)
	click(t, tt, "打开歌单 我喜欢")
	click(t, tt, "打开播放页面")
	click(t, tt, "切换到歌词")
	click(t, tt, "喜欢歌曲")
	click(t, tt, "关闭歌词")
	if got := a.playlistSongs(0); len(got) != 0 {
		t.Fatalf("removed favorite remained: %v", got)
	}
}

// The recommendation and belly control remain actionable when switching between theme layouts.
func TestThemeRecommendationPlayback(t *testing.T) {
	for _, theme := range []themeChoice{themeMilk, themeSystem} {
		t.Run(string(theme), func(t *testing.T) {
			a := newDemo()
			a.settings.theme = theme
			a.song = 2
			a.playing = false
			a.openHome()
			tt := demoFrame(a)
			click(t, tt, "打开今日推荐")
			if a.page != "playlist" || a.selectedPlaylist != 5 {
				t.Fatal("recommendation opened the wrong playlist")
			}
			click(t, tt, "播放歌单")
			if a.song != 0 || !a.playing {
				t.Fatal("recommendation did not start its first track")
			}
			click(t, tt, "播放/暂停")
			if a.playing {
				t.Fatal("mini-player did not pause")
			}
			click(t, tt, "播放/暂停")
			if !a.playing || a.song != 0 {
				t.Fatal("mini-player did not resume the selected track")
			}
		})
	}
}

// Playlist expansion and selecting a row preserve track identity across collection navigation.
func TestPlaylistCollectionInteractions(t *testing.T) {
	for _, theme := range []themeChoice{themeMilk, themeSystem} {
		t.Run(string(theme), func(t *testing.T) {
			a := newDemo()
			a.settings.theme = theme
			a.playing = false
			a.openHome()
			a.openPlaylist(1)
			tt := demoFrame(a)
			click(t, tt, "展开或收起简介")
			if !a.expanded {
				t.Fatal("playlist intro did not expand")
			}
			click(t, tt, "展开或收起简介")
			if a.expanded {
				t.Fatal("playlist intro did not collapse")
			}
			click(t, tt, "歌单播放 Love Story")
			if a.song != 2 || a.collectionPlaying || !a.playing || a.position != 0 {
				t.Fatal("shared song row did not select the requested playlist track")
			}
			click(t, tt, "打开设置")
			click(t, tt, "返回音乐")
			if a.page != "playlist" || a.selectedPlaylist != 1 || a.song != 2 {
				t.Fatal("settings lost playlist or playback")
			}
			click(t, tt, "展开或收起简介")
			click(t, tt, "返回首页")
			click(t, tt, "打开歌单 我喜欢")
			if a.expanded || a.selectedPlaylist != 0 {
				t.Fatal("new collection retained expanded details")
			}
		})
	}
}

// An empty favorites collection must not start an unrelated track through its disabled play button.
func TestEmptyFavoritePlayback(t *testing.T) {
	a := newDemo()
	a.saved = nil
	a.playing = false
	a.song = 2
	a.openHome()
	a.openPlaylist(0)
	tt := demoFrame(a)
	// A disabled control may decline the test click; its state is the assertion.
	_ = tt.Click("播放歌单")
	tt.Frame()
	if a.playing || a.song != 2 || len(a.playlistSongs(0)) != 0 {
		t.Fatal("empty favorites started a different track")
	}
}
