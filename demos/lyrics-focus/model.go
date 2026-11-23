package main

import (
	"bytes"
	"embed"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"rookie-music/demos/lyrics-focus/mediasession"
	"rookie-music/internal/lyrics"
)

//go:embed assets/*.png assets/*.jpg
var assets embed.FS

type lyric struct {
	at                        float64
	text, translation, romaji string
}
type track struct {
	title, artist string
	cover         *ui.Bitmap
	tint          ui.Color
	duration      float64
	lines         []lyric
	words         [][]lyrics.Word
}

func (t *track) hasRomaji() bool {
	for _, l := range t.lines {
		if l.romaji != "" {
			return true
		}
	}
	return false
}

type demo struct {
	systemBarStyle   string
	setSystemBars    func(bool)
	homeArt          [3]*ui.Bitmap
	mascot           *ui.Bitmap
	search           searchState
	homeScroll       ui.ScrollState
	selectedPlaylist int
	settingsReturn   string
	settings         demoSettings
	systemColors     systemColors
	tools            toolState
	platformRefresh  func()
	toolsAction      func(string, bool)

	media                                  *mediasession.Session
	mediaStamp                             mediaStamp
	mediaSent                              bool
	mediaRevision                          uint64
	font                                   string
	tracks                                 []track
	song                                   int
	playing, translated, romanized, closed bool
	position                               float64
	anchor                                 time.Time
	scroll                                 ui.ScrollState
	follow                                 int
	scrub                                  float64
	held, scrubbed                         bool
	glow                                   glowState
	orb                                    *ui.Bitmap
	layouts                                map[string]*timedLayout
	artistArt                              *ui.Bitmap
	forestArt, portraitArt                 *ui.Bitmap
	forestTint                             ui.Color
	page                                   string
	expanded, following                    bool
	playerPage                             string
	mode                                   playbackMode
	queueOpen, playlistsOpen               bool
	sheetState                             [2]bool
	sheetWarmup                            int
	queueScroll, playlistScroll            ui.ScrollState
	saved                                  map[string]map[int]bool
	history                                []int
	browseScroll                           ui.ScrollState
	collectionSong                         int
	collectionPlaying                      bool
	collectionAlbum                        bool
	collectionTrack                        track
}

func newDemo() *demo {
	a := &demo{settings: defaultDemoSettings(), font: "sans-serif", playing: true, translated: true, position: 52, follow: -1, saved: map[string]map[int]bool{"demo-0": {0: true}}}
	cover := func(name string) (*ui.Bitmap, ui.Color) {
		data, err := assets.ReadFile("assets/" + name)
		if err != nil {
			panic(err)
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			panic(err)
		}
		return ui.NewBitmap(img), dominantColor(img)
	}
	b, p := cover("battery-cover.png")
	a.tracks = append(a.tracks, track{
		title: "1% Battery Girl 低电量女孩", artist: "ChiliChill乐团 / 三Z-STUDIO / HOYO-MiX", cover: b, tint: p, duration: 190,
		lines: []lyric{
			{0, "Battery running low", "电量正在慢慢耗尽", ""},
			{24, "How much is left?", "帮我检查电压…还剩多少？", ""},
			{48, "Maybe 20 percent or maybe less", "20%或是更低", ""},
			{72, "A tiny spike and I could drop dead", "轻微的伤害就会当场死机", ""},
			{96, "Maybe 20 percent or maybe less", "20%或是更低", ""},
			{120, "A tiny tiny spike and I could drop dead", "再多一点点，就会当场死机", ""},
			{144, "Let the city lights recharge me", "让城市的灯火为我充电", ""},
			{168, "Stay a little longer", "再多停留一会儿", ""},
		},
	})
	b, p = cover("night-cover.png")
	a.tracks = append(a.tracks, track{
		title: "夜の余白", artist: "Milkfroge · 原创交互示例", cover: b, tint: p, duration: 168,
		lines: []lyric{
			{0, "夜風が 窓をたたく", "夜风轻轻叩响窗沿", "Yokaze ga mado o tataku"},
			{24, "遠くの 灯りが揺れる", "远处的灯火轻轻摇曳", "Tōku no akari ga yureru"},
			{48, "言葉より 静かな音", "比言语更安静的声音", "Kotoba yori shizuka na oto"},
			{72, "そのままで 歩いてゆこう", "就这样慢慢向前走吧", "Sono mama de aruite yukō"},
			{96, "月明かり ポケットに", "将月光放进口袋", "Tsukiakari poketto ni"},
			{120, "明日まで 夢のつづき", "让梦延续到明天", "Ashita made yume no tsuzuki"},
			{144, "またここで 会えるから", "因为我们还会在这里相遇", "Mata koko de aeru kara"},
		},
	})
	b, p = cover("fearless-cover.png")
	a.tracks = append(a.tracks, track{
		title: "Love Story", artist: "Taylor Swift · Fearless", cover: b, tint: p, duration: 236,
		lines: []lyric{
			{0, "Let the evening settle slowly", "让暮色缓缓落下 · 原创演示歌词", ""},
			{40, "Leave a little room for light", "为微光留一点空隙", ""},
			{80, "Every quiet moment finds its way", "每个安静的片刻终会抵达", ""},
			{120, "Through the trees and into the night", "穿过树林，走进夜色", ""},
			{160, "We can take the longer road", "我们可以走远一点", ""},
			{200, "Stay until the morning comes", "等到清晨来临", ""},
		},
	})
	for i, name := range []string{"frog-waterlilies.jpg", "frog-starry.jpg", "frog-sunflower.jpg"} {
		a.homeArt[i], _ = cover(name)
	}
	a.mascot, _ = cover("milkfrog-mascot.png")
	a.artistArt, _ = cover("bon-iver.png")
	a.forestArt, a.forestTint = cover("forest-cover.png")
	a.portraitArt, _ = cover("portrait-cover.png")
	a.orb = blurredOrb()
	a.layouts = make(map[string]*timedLayout)
	// These are synthetic fixtures. Real parsed Word timings can replace
	// them without changing rendering, playback-clock or seeking behavior.
	for ti := range a.tracks {
		prepareTiming(&a.tracks[ti])
	}

	return a
}
func prepareTiming(t *track) {
	t.words = nil
	for i, l := range t.lines {
		end := t.duration
		if i+1 < len(t.lines) {
			end = t.lines[i+1].at
		}
		t.words = append(t.words, lyrics.SpreadWords(l.text, time.Duration(l.at*1e9), time.Duration(end*1e9)))
	}
}
func (a *demo) current() *track {
	if a.collectionPlaying {
		return &a.collectionTrack
	}
	return &a.tracks[a.song]
}
func (a *demo) at(now time.Time) float64 {
	p := a.position
	if a.playing && !a.anchor.IsZero() {
		p += now.Sub(a.anchor).Seconds()
	}
	return min(a.current().duration, max(0, p))
}
func (a *demo) seek(p float64, now time.Time) {
	a.position, a.anchor = min(a.current().duration, max(0, p)), now
	a.follow = -1
}
func (a *demo) toggle(now time.Time) {
	a.position, a.anchor = a.at(now), now
	if !a.playing && a.position >= a.current().duration {
		a.position = 0
	}
	a.playing = !a.playing
}
func (a *demo) lineAt(p float64) int {
	i := 0
	for j, l := range a.current().lines {
		if l.at > p {
			break
		}
		i = j
	}
	return i
}

// A hue histogram ignores near-white highlights and near-black outlines.
// We keep the dominant hue rather than averaging complementary colors to gray.
func dominantColor(img image.Image) ui.Color {
	var weights [24]float64
	var rgb [24][3]float64
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			rr, gg, bb, aa := img.At(x, y).RGBA()
			if aa < 32768 {
				continue
			}
			r, g, bl := float64(rr)/float64(aa), float64(gg)/float64(aa), float64(bb)/float64(aa)
			hi, lo := max(r, g, bl), min(r, g, bl)
			d := hi - lo
			if hi < .12 || d < .10 {
				continue
			}
			var h float64
			switch hi {
			case r:
				h = math.Mod((g-bl)/d, 6)
			case g:
				h = (bl-r)/d + 2
			default:
				h = (r-g)/d + 4
			}
			if h < 0 {
				h += 6
			}
			bin := min(23, int(h*4))
			w := d * (.4 + hi)
			weights[bin] += w
			rgb[bin][0] += r * w
			rgb[bin][1] += g * w
			rgb[bin][2] += bl * w
		}
	}
	best := 0
	for i, w := range weights {
		if w > weights[best] {
			best = i
		}
	}
	if weights[best] == 0 {
		return ui.RGB(130, 135, 148)
	}
	c := rgb[best]
	w := weights[best]
	return ui.RGB(uint8(c[0]/w*255), uint8(c[1]/w*255), uint8(c[2]/w*255))
}
