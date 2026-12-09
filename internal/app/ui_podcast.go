package app

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/scene"
	"milkfrog-music/internal/skin"
	"milkfrog-music/internal/source"
)

// These load a podcast and its episodes from NetEase, and subscribe to it,
// and the podcasts the tab picks and the most popular; tests replace them.
var (
	podcastDetail    = netease.PodcastDetail
	podcastPrograms  = netease.PodcastPrograms
	subscribePodcast = netease.SubscribePodcast

	recommendedPodcasts = netease.RecommendedPodcasts
	hotPodcasts         = netease.HotPodcasts
)

// programsPage is how many of a podcast's episodes load at a time.
const programsPage = 30

// podcastData is what the app has of a podcast: what it is, and its
// episodes, the newest first, as far as they have loaded.
type podcastData struct {
	podcast     *netease.Podcast
	loading     bool
	err         string
	programs    []netease.Program
	page        paged
	subscribing bool   // a subscription or its end is on its way
	subErr      string // why the last subscription failed
	thenPlay    bool   // its card's play button waits for it to load
}

func (a *app) loadPodcast(ref source.Ref) {
	d := a.podcasts[ref]
	if d == nil {
		d = &podcastData{}
		a.podcasts[ref] = d
	}
	if !d.page.loaded {
		a.loadPrograms(ref)
	}
	if d.podcast != nil || d.loading {
		return
	}
	d.loading, d.err = true, ""
	go func() {
		id, _ := legacyID(ref)
		pod, err := podcastDetail(id)
		a.post(func() {
			d.loading = false
			if err != nil {
				d.err, d.thenPlay = "播客加载失败", false
				return
			}
			d.podcast = pod
			a.playLoaded(d)
		})
	}()
}

// loadPrograms loads the next page of a podcast's episodes.
func (a *app) loadPrograms(ref source.Ref) {
	d := a.podcasts[ref]
	if d.page.loading {
		return
	}
	d.page.loading, d.page.err = true, ""
	offset := len(d.programs)
	go func() {
		id, _ := legacyID(ref)
		programs, more, err := podcastPrograms(id, programsPage, offset)
		a.post(func() {
			d.page.loading = false
			if err != nil {
				d.page.err, d.thenPlay = "节目加载失败", false
				return
			}
			d.programs = append(d.programs, programs...)
			d.page.loaded, d.page.more = true, more && len(programs) > 0
			// Which the listener likes, for their hearts.
			ids := make([]int64, len(programs))
			for i := range programs {
				ids[i] = programs[i].ID
			}
			a.askProgramLikes(ids)
			a.playLoaded(d)
		})
	}()
}

// playProgram plays the episodes loaded, from the one at i: those with
// audio to play.
func (a *app) playProgram(d *podcastData, i int) {
	var queue []netease.Track
	at := 0
	for j := range d.programs {
		if d.programs[j].MainSong.ID == 0 {
			continue
		}
		if j <= i {
			at = len(queue)
		}
		queue = append(queue, d.programs[j].Track(d.podcast))
	}
	if len(queue) > 0 {
		a.pl.PlayQueue(queue, at)
	}
}

// playPodcast plays a podcast's episodes from the newest, from its card,
// once it and they have loaded.
func (a *app) playPodcast(ref source.Ref) {
	a.loadPodcast(ref)
	d := a.podcasts[ref]
	d.thenPlay = true
	a.playLoaded(d)
}

// playLoaded plays a podcast its card asked to play, once it can.
func (a *app) playLoaded(d *podcastData) {
	if d.thenPlay && d.podcast != nil && d.page.loaded {
		d.thenPlay = false
		a.playProgram(d, 0)
	}
}

// toggleSubscribe subscribes the listener to a podcast, or unsubscribes
// them, at once, going back if NetEase refuses. Signed out, it asks the
// listener to sign in.
func (a *app) toggleSubscribe(d *podcastData) {
	if d.podcast == nil || d.subscribing {
		return
	}
	if a.profile == nil {
		a.openLogin()
		return
	}
	pod := d.podcast
	tab := a.podcastTab
	sub := !pod.Subed
	pod.Subed, d.subscribing, d.subErr = sub, true, ""
	if sub {
		pod.SubCount++
	} else {
		pod.SubCount--
	}
	go func() {
		err := subscribePodcast(pod.ID, sub)
		a.post(func() {
			d.subscribing = false
			switch {
			case err != nil:
				pod.Subed = !sub
				d.subErr = "操作失败，请稍后再试"
				if sub {
					pod.SubCount--
				} else {
					pod.SubCount++
				}
				a.toast = "操作失败，请稍后再试"
			case sub:
				tab.subscribed(pod)
				a.toast = "已订阅"
			default:
				tab.unsubscribed(pod.ID)
				a.toast = "已取消订阅"
			}
		})
	}()
}

func (a *app) podcastPage(c *ui.Context) {
	ref := a.route.ref
	d := a.podcasts[ref]
	if d == nil {
		d = &podcastData{}
	}
	if d.podcast == nil {
		if !d.loading {
			a.centered(c, d.err, func() { a.loadPodcast(ref) })
			return
		}
		s := a.pageShimmer(c)
		a.trackSkeleton(c, s, true, func(c *ui.Context) { a.podcastHeaderSkeleton(c, s) })
		return
	}
	e := a.pageEnv(c)
	e.Bars = a.nowPlayingBars
	e.Foot = func(c *ui.Context) { a.pageFoot(c, &d.page, func() { a.loadPrograms(ref) }) }
	a.pages().Podcast(e, a.podcastScene(ref))
}

// podcastScene describes a podcast's page: its cover and what it is, then
// its episodes, the newest first, with the one playing marked.
func (a *app) podcastScene(ref source.Ref) scene.Podcast {
	d := a.podcasts[ref]
	out := scene.Podcast{}
	if d == nil || d.podcast == nil {
		return out
	}
	pod := d.podcast
	id, _ := legacyID(ref)
	kind := "播客"
	if pod.Category != "" {
		kind += " · " + pod.Category
	}
	desc := strings.TrimSpace(pod.Description)
	px := 600
	if phone {
		px = 400
	}
	out.Loaded = d.page.loaded
	out.Header = scene.PodcastHeader{
		Kind:       kind,
		Title:      pod.Name,
		Picture:    scene.Picture{URL: pod.PicURL, PX: px},
		Host:       pod.DJ.Nickname,
		HostID:     pod.DJ.UserID,
		Meta:       fmt.Sprintf("%d 期 · %s 人订阅", pod.ProgramCount, count(int(pod.SubCount))),
		Desc:       strings.ReplaceAll(desc, "\n", " "),
		Subscribed: pod.Subed,
		Play:       scene.Action{Kind: scene.Play, Target: scene.Target{Page: scene.PagePodcast, ID: id}},
		Subscribe: scene.Command{
			Action:  scene.Action{Kind: scene.Subscribe, Target: scene.Target{Page: scene.PagePodcast, ID: id}},
			Pending: d.subscribing,
			Error:   d.subErr,
		},
	}
	ids := make([]int64, len(d.programs))
	for i := range d.programs {
		ids[i] = d.programs[i].ID
	}
	a.askProgramLikes(ids)
	cur := a.pl.Current()
	out.Programs = make([]scene.Program, len(d.programs))
	for i := range d.programs {
		pr := &d.programs[i]
		tr := pr.Track(pod)
		cover := pr.CoverURL
		if cover == "" {
			cover = pod.PicURL
		}
		out.Programs[i] = scene.Program{
			ID:       pr.ID,
			Title:    pr.Name,
			Date:     time.UnixMilli(pr.CreateTime).Format("2006-01-02"),
			Length:   clock(time.Duration(pr.Duration) * time.Millisecond),
			Picture:  scene.Picture{URL: cover, PX: 96},
			Playing:  cur != nil && programIDOf(cur) == pr.ID,
			Playable: pr.MainSong.ID != 0,
			Like:     a.likeOf(&tr),
			Play:     scene.Action{Kind: scene.PlayProgram, Target: scene.Target{Page: scene.PagePodcast, ID: id, Index: i}},
		}
	}
	return out
}

// podcastRow is a podcast in a list, opening its page.
func (a *app) podcastRow(c *ui.Context, pod *netease.Podcast) {
	meta := []string{fmt.Sprintf("%d 期", pod.ProgramCount)}
	if pod.DJ.Nickname != "" {
		meta = append([]string{pod.DJ.Nickname}, meta...)
	}
	d := skin.PodcastRow{
		Name: pod.Name, Meta: strings.Join(meta, " · "), Description: pod.Description,
		Cover: skin.Cover{URL: pod.PicURL, PX: 160},
	}
	if a.styleOf().PodcastRow(a.env(c), d).Clicked() {
		a.open(route{page: pagePodcast, ref: catalogRef(pod.ID)})
	}
}

// programPane is what the episode playing is about, in Now Playing, in
// place of a song's lyrics.
func (a *app) programPane(c *ui.Context, tr *netease.Track) {
	ui.Scroll(c.Key(programIDOf(tr))).Grow(1).Padding(4, 12, 48, 0).Children(func() {
		desc := strings.TrimSpace(tr.Description)
		if desc == "" {
			desc = "这期节目没有简介"
		}
		ui.Text(c, desc).FontSize(15).LineHeight(1.7).TextColor(white.Alpha(0.75))
	})
}

// podcastTab is what the podcasts tab lists: the podcasts the listener
// subscribes to, NetEase's picks, and the most popular, as far as they have
// loaded.
type podcastTab struct {
	subs    []netease.Podcast // the latest subscribed first
	picks   []netease.Podcast
	hot     []netease.Podcast
	hotPage paged
	hotAt   int // how far into NetEase's list the next page starts
	loading bool
	err     string
}

func (a *app) loadPodcastTab() {
	t := a.podcastTab
	if t.hotPage.loaded || t.loading {
		return
	}
	t.loading, t.err = true, ""
	signedIn := a.profile != nil
	go func() {
		var subs []netease.Podcast
		if signedIn {
			subs, _ = subscribedPodcasts()
		}
		picks, err1 := recommendedPodcasts()
		hot, more, err2 := hotPodcasts(programsPage, 0)
		a.post(func() {
			t.loading = false
			if err1 != nil && err2 != nil {
				t.err = "无法连接网易云音乐，请检查网络"
				return
			}
			t.subs, t.picks = subs, picks
			t.addHot(hot)
			t.hotPage = paged{loaded: true, more: more && len(hot) > 0}
			if err2 != nil {
				t.hotPage.err = "热门播客加载失败"
			}
		})
	}()
}

// loadHotPodcasts loads the next page of the most popular podcasts.
func (a *app) loadHotPodcasts() {
	t := a.podcastTab
	if t.hotPage.loading {
		return
	}
	t.hotPage.loading, t.hotPage.err = true, ""
	offset := t.hotAt
	go func() {
		hot, more, err := hotPodcasts(programsPage, offset)
		a.post(func() {
			t.hotPage.loading = false
			if err != nil {
				t.hotPage.err = "热门播客加载失败"
				return
			}
			t.addHot(hot)
			t.hotPage.more = more && len(hot) > 0
		})
	}()
}

// addHot lists a page of the most popular podcasts after those listed,
// but those already listed: NetEase's pages overlap, a podcast often
// coming again a page or two later.
func (t *podcastTab) addHot(page []netease.Podcast) {
	t.hotAt += len(page)
	for _, pod := range page {
		if !slices.ContainsFunc(t.hot, func(p netease.Podcast) bool { return p.ID == pod.ID }) {
			t.hot = append(t.hot, pod)
		}
	}
}

// subscribed lists a podcast the listener just subscribed to first, once
// the tab has loaded what they subscribe to.
func (t *podcastTab) subscribed(pod *netease.Podcast) {
	if !t.hotPage.loaded {
		return
	}
	t.unsubscribed(pod.ID)
	t.subs = append([]netease.Podcast{*pod}, t.subs...)
}

// unsubscribed takes a podcast out of the listener's subscriptions.
func (t *podcastTab) unsubscribed(id int64) {
	t.subs = slices.DeleteFunc(t.subs, func(p netease.Podcast) bool { return p.ID == id })
}

func (a *app) podcastsPage(c *ui.Context) {
	e := a.pageEnv(c)
	e.Skeleton = func(c *ui.Context) { a.podcastsSkeleton(c) }
	e.Foot = func(c *ui.Context) { a.pageFoot(c, &a.podcastTab.hotPage, a.loadHotPodcasts) }
	a.pages().Podcasts(e, a.podcastsScene())
}

// podcastsSkeleton stands in for the page's bands while they load: its
// picks, then the most popular.
func (a *app) podcastsSkeleton(c *ui.Context) {
	cols := a.columns(c, 150)
	s := a.pageShimmer(c)
	a.section(c, "精选播客").Margin(0, 0, 14, 0)
	a.playlistCardsSkeleton(c, s, cols, 150, true)
	a.section(c, "热门播客")
	a.playlistCardsSkeleton(c, s, cols*2, 150, true)
}
