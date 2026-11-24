package main

import "testing"

// Typing a title with a space searches the catalog without toggling the current song.
func TestDemoSearchSong(t *testing.T) {
	a := newDemo()
	a.playing = false
	a.openHome()
	tt := demoFrame(a)
	click(t, tt, "打开搜索")
	click(t, tt, "搜索关键词")
	tt.Type("  battery GIRL  ")
	if a.playing || a.search.query != "  battery GIRL  " {
		t.Fatalf("typing changed playback or lost input: %q / playing=%t", a.search.query, a.playing)
	}
	click(t, tt, "搜索播放 1% Battery Girl 低电量女孩")
	if !a.playing || a.song != 0 || a.position != 0 || a.page != "search" {
		t.Fatal("song result did not start playback while preserving search")
	}
	click(t, tt, "清空搜索")
	if a.search.query != "" || !a.playing {
		t.Fatal("clearing search changed playback or did not clear the query")
	}
}

// Switching search categories routes the chosen result and returning preserves the query.
func TestDemoSearchCategoryBack(t *testing.T) {
	a := newDemo()
	a.playing = false
	a.openHome()
	tt := demoFrame(a)
	click(t, tt, "打开搜索")
	click(t, tt, "搜索 Bon Iver")
	click(t, tt, "搜索分类 专辑")
	if a.search.kind != searchAlbum {
		t.Fatal("category click did not select albums")
	}
	click(t, tt, "打开搜索结果 Bon Iver, Bon Iver")
	if a.page != "album" || a.playing {
		t.Fatal("album result did not open the album without changing playback")
	}
	click(t, tt, "返回搜索")
	if a.page != "search" || a.search.query != "Bon Iver" || a.search.kind != searchAlbum {
		t.Fatal("return did not restore search results")
	}
}

// Private FM starts a demo track directly, while radio lets the listener choose a station first.
func TestDemoDiscoveryRoutes(t *testing.T) {
	a := newDemo()
	a.playing = false
	a.openHome()
	tt := demoFrame(a)
	click(t, tt, "私人 FM")
	if a.closed || a.playerPage != "cover" || a.song != 1 || !a.playing {
		t.Fatal("private FM did not start the next demo track")
	}
	click(t, tt, "收起播放页面")
	click(t, tt, "电台")
	if a.page != "radio" || a.song != 1 {
		t.Fatal("opening stations changed the song or missed the radio screen")
	}
	click(t, tt, "收听晒晒太阳")
	if a.closed || a.playerPage != "cover" || a.song != 2 {
		t.Fatal("station did not start its demo track")
	}
}
