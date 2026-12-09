package app

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
)

func editableQueue(t *testing.T, n int) (*app, *ui.Tester) {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	tracks := make([]netease.Track, n)
	for i := range tracks {
		tracks[i] = netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("队列歌曲%02d", i+1), Duration: 200000}
	}
	a.pl.Cue(tracks)
	a.pl.Hold(31 * time.Second)
	a.nowPlaying, a.npPane = true, paneQueue
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	return a, tt
}

func appQueueIDs(a *app) []int64 {
	order, _ := a.pl.PlayOrder()
	ids := make([]int64, len(order))
	for r, i := range order {
		ids[r] = a.pl.Queue()[i].ID
	}
	return ids
}

func queueRect(t *testing.T, tt *ui.Tester, i int) ui.Rect {
	t.Helper()
	name := fmt.Sprintf("从待播清单移除：队列歌曲%02d", i)
	b, ok := tt.Find(name)
	if !ok {
		t.Fatalf("missing row %s", name)
	}
	// Use a point on the row body, away from both the remove button and artist links.
	return ui.Rect{X: b.X - 80, Y: b.Y + (b.H-58)/2, W: 70, H: 58}
}

// A playlist's context-menu action schedules its song next without starting or seeking the current one.
func TestQueueNextFromPlaylist(t *testing.T) {
	a, tt := editableQueue(t, 4)
	a.nowPlaying = false
	a.playlists[catalogRef(42)] = &netease.Playlist{ID: 42, Name: "歌单", Tracks: []netease.Track{{ID: 9, Name: "歌单中的新歌", Duration: 200000}}}
	a.route = route{page: pagePlaylist, ref: catalogRef(42)}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.RightClick("歌单中的新歌"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("下一首播放"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !slices.Equal(appQueueIDs(a), []int64{1, 9, 2, 3, 4}) || a.pl.Current().ID != 1 || a.pl.Position() != 31*time.Second || !a.pl.Playing() {
		t.Fatal("next action interrupted playback or did not insert", appQueueIDs(a))
	}
}

// Queue buttons and menus remove only their target; scheduling within the queue moves rather than duplicates.
func TestQueueRemoveAndSchedule(t *testing.T) {
	for _, action := range []string{"button", "remove menu", "next menu"} {
		t.Run(action, func(t *testing.T) {
			a, tt := editableQueue(t, 5)
			if action == "button" {
				if err := tt.Click("从待播清单移除：队列歌曲03"); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := tt.RightClick("队列歌曲03"); err != nil {
					t.Fatal(err)
				}
				item := "从待播清单移除"
				if action == "next menu" {
					item = "下一首播放"
				}
				if err := tt.ChooseMenuItem(item); err != nil {
					t.Fatal(err)
				}
			}
			tt.Frame()
			tt.Frame()
			want := []int64{1, 2, 4, 5}
			if action == "next menu" {
				want = []int64{1, 3, 2, 4, 5}
			}
			if !slices.Equal(appQueueIDs(a), want) || a.pl.Current().ID != 1 || a.pl.Position() != 31*time.Second || !a.pl.Playing() {
				t.Fatal("wrong edit or playback interrupted", appQueueIDs(a))
			}
		})
	}
}

// Dragging reorders the actual queue with no row-click playback or position change, even when paused.
func TestQueueDragReorders(t *testing.T) {
	for _, direction := range []string{"down", "up", "current", "last"} {
		t.Run(direction, func(t *testing.T) {
			a, tt := editableQueue(t, 5)
			// Cue again holds a paused position without opening an audio device.
			if direction == "up" {
				tracks := slices.Clone(a.pl.Queue())
				a.pl = player.New(func(func()) {})
				a.pl.Cue(tracks)
				a.pl.Seek(31 * time.Second)
				tt.Frame()
			}
			from, target := 2, 4
			want := []int64{1, 3, 4, 2, 5}
			switch direction {
			case "up":
				from, target = 4, 2
				want = []int64{1, 4, 2, 3, 5}
			case "current":
				from, target = 1, 4
				want = []int64{1, 2, 3, 4, 5}
			case "last":
				from, target = 2, 5
				want = []int64{1, 3, 4, 5, 2}
			}
			src, dst := queueRect(t, tt, from), queueRect(t, tt, target)
			x, y := src.X+12, src.Y+src.H/2
			end := dst.Y + dst.H - 4
			if direction == "up" {
				end = dst.Y + 4
			}
			playing := a.pl.Playing()
			tt.Press(x, y)
			tt.Move(x+6, y)
			tt.Move(x, end)
			tt.Advance(200 * time.Millisecond)
			tt.Frame()
			tt.Release(x, end)
			tt.Frame()
			if !slices.Equal(appQueueIDs(a), want) {
				t.Fatalf("order %v want %v", appQueueIDs(a), want)
			}
			if a.pl.Current().ID != 1 || a.pl.Position() != 31*time.Second || a.pl.Playing() != playing {
				t.Fatal("drag triggered playback")
			}
		})
	}
}

// Swiping song cards in the phone drawer must scroll, not reorder; the grip still reorders.
func TestPhoneQueueFlickAndGrip(t *testing.T) {
	asPhone(t)
	a := newTestApp()
	tracks := make([]netease.Track, 24)
	for i := range tracks {
		tracks[i] = netease.Track{ID: int64(i + 1), Name: fmt.Sprintf("队列歌曲%02d", i+1)}
	}
	a.pl.Cue(tracks)
	a.queueSheet = true
	tt := ui.NewTester(func(c *ui.Context) { a.phoneQueueSheet(c, &a.queueSheet) }, 360, 720)
	tt.Frame()
	tt.Advance(time.Second)
	src, ok := tt.Find("拖动排序：队列歌曲02")
	if !ok {
		t.Fatal("missing row grip")
	}
	dst := queueRect(t, tt, 4)
	x, y := src.X+src.W/2, src.Y+src.H/2
	end := dst.Y + dst.H - 8
	tt.FingerDown(x, y)
	tt.FingerMove(x, y+12)
	tt.FingerMove(x, end)
	tt.FingerUp(x, end)
	tt.Advance(250 * time.Millisecond)
	want := appQueueIDs(a)
	if !slices.Equal(want[:5], []int64{1, 3, 4, 2, 5}) {
		t.Fatalf("grip didn't reorder: %v", want[:5])
	}
	row := queueRect(t, tt, 4)
	x, y = row.X+10, row.Y+row.H/2
	tt.FingerDown(x, y)
	tt.Advance(12 * time.Millisecond)
	tt.FingerMove(x, y-12)
	tt.Advance(12 * time.Millisecond)
	tt.FingerMove(x, y-25)
	atRelease := queueRect(t, tt, 4).Y
	tt.FingerUp(x, y-25)
	tt.Advance(80 * time.Millisecond)
	if got := queueRect(t, tt, 4).Y; atRelease >= row.Y || got >= atRelease {
		t.Fatalf("queue didn't pan and coast: %g -> %g -> %g", row.Y, atRelease, got)
	}
	if !slices.Equal(appQueueIDs(a), want) || !a.queueSheet || a.pl.Current().ID != 1 {
		t.Fatal("queue flick changed playback, order or drawer visibility")
	}
}

// Escape, an outside drop, and replacement of a queue during a drag must leave the order untouched.
func TestQueueDragCancellation(t *testing.T) {
	for _, action := range []string{"escape", "outside", "replace", "shuffle", "remove"} {
		t.Run(action, func(t *testing.T) {
			a, tt := editableQueue(t, 5)
			src, dst := queueRect(t, tt, 2), queueRect(t, tt, 4)
			x, y, end := src.X+12, src.Y+src.H/2, dst.Y+dst.H-4
			tt.Press(x, y)
			tt.Move(x+8, y)
			tt.Move(x, end)
			switch action {
			case "escape":
				tt.Key(0, ui.KeyEscape)
			case "outside":
				x, end = 10, 10
				tt.Move(x, end)
			case "replace":
				a.pl.Cue(slices.Clone(a.pl.Queue()))
				tt.Frame()
			case "shuffle":
				a.pl.ToggleShuffle()
				tt.Frame()
			case "remove":
				a.pl.RemoveQueue(4)
				tt.Frame()
			}
			want := appQueueIDs(a)
			tt.Release(x, end)
			tt.Frame()
			if !slices.Equal(appQueueIDs(a), want) {
				t.Fatal("stale or cancelled drag reordered", appQueueIDs(a), want)
			}
		})
	}
}

// An open menu from an old queue cannot remove or schedule an entry in a replacement queue.
func TestQueueMenuRejectsReplacement(t *testing.T) {
	a, tt := editableQueue(t, 5)
	if err := tt.RightClick("队列歌曲03"); err != nil {
		t.Fatal(err)
	}
	a.pl.Cue(slices.Clone(a.pl.Queue()))
	_ = tt.ChooseMenuItem("从待播清单移除")
	tt.Frame()
	if len(a.pl.Queue()) != 5 {
		t.Fatal("old menu deleted from replacement queue")
	}
}

// Holding a dragged row at the edge reaches virtualized entries and still moves the original entry once.
func TestQueueDragAutoScroll(t *testing.T) {
	a, tt := editableQueue(t, 40)
	src := queueRect(t, tt, 2)
	_, initialLast := a.queueView.List.Visible()
	edge, ok := tt.Find("待播清单")
	if !ok {
		t.Fatal("queue list missing")
	}
	x, y, end := src.X+12, src.Y+src.H/2, edge.Y+edge.H-3
	tt.Press(x, y)
	tt.Move(x+8, y)
	tt.Move(x, end)
	for range 60 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	first, last := a.queueView.List.Visible()
	if last <= initialLast {
		t.Fatalf("no edge scroll: %d..%d (before %d)", first, last, initialLast)
	}
	tt.Release(x, end)
	tt.Frame()
	ids := appQueueIDs(a)
	if at := slices.Index(ids, int64(2)); at < initialLast-1 {
		t.Fatal("drag lost after virtualizing source", at, ids)
	}
	if len(ids) != 40 || a.pl.Current().ID != 1 || a.pl.Position() != 31*time.Second {
		t.Fatal("autoscroll changed playback or lost entries")
	}
}

// Saving an emptied queue must replace the old session, not resurrect deleted entries at next launch.
func TestQueueEmptySession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	old := sessionPath
	sessionPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { sessionPath = old })
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "last"}})
	a.saveSession()
	a.pl.RemoveQueue(0)
	a.saveSession()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s player.Session
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Queue) != 0 || len(s.Order) != 0 {
		t.Fatal("empty queue not persisted")
	}
}

// With NM_FRAMES set, render the queue at rest and during displacement for visual inspection.
func TestQueueFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to render queue")
	}
	_, tt := editableQueue(t, 12)
	save := func(name string) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}
	save("queue-rest")
	src, dst := queueRect(t, tt, 2), queueRect(t, tt, 5)
	x, y := src.X+12, src.Y+src.H/2
	tt.Press(x, y)
	tt.Move(x+8, y)
	tt.Move(x+36, dst.Y+dst.H-4)
	tt.Advance(180 * time.Millisecond)
	tt.Frame()
	save("queue-drag")
	tt.Release(x+36, dst.Y+dst.H-4)
	tt.Advance(200 * time.Millisecond)
	tt.Frame()
	save("queue-dropped")
}

// Before restoration, an untouched player must not overwrite the previous session with an empty one.
func TestQueueUntouchedSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	const prior = `{"Queue":[{"id":42}]}`
	if err := os.WriteFile(path, []byte(prior), 0600); err != nil {
		t.Fatal(err)
	}
	old := sessionPath
	sessionPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { sessionPath = old })
	a := newTestApp()
	a.saveSession()
	b, err := os.ReadFile(path)
	if err != nil || string(b) != prior {
		t.Fatal("overwrote unrestored session", string(b), err)
	}
}

// Leaving a song as the phone goes to the background must keep it at once, with its position: the system may end the app before the timed save comes due.
func TestQueueSessionKeptOnBackground(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	old := sessionPath
	sessionPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { sessionPath = old })
	a := newTestApp()
	a.pl.Cue([]netease.Track{{ID: 7, Name: "晚风"}})
	a.pl.Hold(73 * time.Second)
	a.saveSessionNow() // what going to the background does, without sessionEvery.
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var s player.Session
	if err := json.Unmarshal(b, &s); err != nil {
		t.Fatal(err)
	}
	if len(s.Queue) != 1 || s.Queue[0].ID != 7 || s.Position != 73000 {
		t.Fatalf("background save kept %v at %dms", s.Queue, s.Position)
	}
	// The launch after the system ended the app comes back to that song and second, paused.
	next := newTestApp()
	next.restoreSession()
	if tr := next.pl.Current(); tr == nil || tr.ID != 7 || next.pl.Position() != 73*time.Second || next.pl.Playing() {
		t.Fatalf("restored %v at %v (playing %v)", tr, next.pl.Position(), next.pl.Playing())
	}
}

// Removing the only row closes Now Playing cleanly and leaves no clickable stale queue on later frames.
func TestQueueRemoveOnlyRow(t *testing.T) {
	a, tt := editableQueue(t, 1)
	if err := tt.Click("从待播清单移除：队列歌曲01"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if a.pl.Current() != nil || a.pl.Playing() || len(a.pl.Queue()) != 0 {
		t.Fatal("last row did not clear playback")
	}
	if _, ok := tt.Find("从待播清单移除：队列歌曲01"); ok {
		t.Fatal("removed row still interactive")
	}
}

// Drop slots must use layout coordinates even when an ancestor visually translates the opening pane.
func TestQueueDragTranslatedPane(t *testing.T) {
	a, _ := editableQueue(t, 5)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Translate(0, 66).Children(func() { a.view(c) })
	}, 1200, 800)
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	src, dst := queueRect(t, tt, 2), queueRect(t, tt, 4)
	x, y, end := src.X+12, src.Y+src.H/2, dst.Y+4
	tt.Press(x, y)
	tt.Move(x+8, y)
	tt.Move(x, end)
	tt.Release(x, end)
	tt.Frame()
	if !slices.Equal(appQueueIDs(a), []int64{1, 3, 2, 4, 5}) {
		t.Fatal("transformed pane chose wrong drop slot", appQueueIDs(a))
	}
}
