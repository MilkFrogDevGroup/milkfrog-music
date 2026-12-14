package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
)

// Replays move to the top, older notifications cannot resurrect cleared plays, and the cap survives restart.
func TestRecentRestart(t *testing.T) {
	dir := t.TempDir()
	h, err := OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Unix(12, 0)
	for i := 1; i <= 301; i++ {
		h.Record(netease.Track{ID: int64(i)}, HistoryCatalog, at.Add(time.Duration(i)))
	}
	h.Record(netease.Track{ID: 2}, HistoryCatalog, at.Add(302))
	h.Record(netease.Track{ID: 2}, HistoryCatalog, at)
	if err = h.Close(); err != nil {
		t.Fatal(err)
	}
	h, err = OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	p := h.Plays()
	if len(p) != 300 || p[0].Track.ID != 2 || p[1].Track.ID != 301 || p[299].Track.ID != 3 {
		t.Fatalf("history order or retention incorrect (%d entries)", len(p))
	}
	h.Clear(at.Add(303), HistoryCatalog)
	if h.Record(netease.Track{ID: 9}, HistoryCatalog, at.Add(302)) || len(h.Plays()) != 0 {
		t.Fatal("clear resurrected a queued notification")
	}
}

func fakeExport(ctx context.Context, t netease.Track, o player.ExportOptions, dir string, report func(string)) (player.Exported, error) {
	p := filepath.Join(dir, "fixture")
	err := os.WriteFile(p, []byte("saved audio"), 0600)
	return player.Exported{Path: p, Frames: 12}, err
}

// Upload-only jobs must never publish staging files or delete a previous download.
func TestUploadRetention(t *testing.T) {
	root, dest := t.TempDir(), t.TempDir()
	d, err := OpenDownloads(root, diskStorage{}, fakeExport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	var sent []string
	send := func(_ context.Context, f *os.File) error { sent = append(sent, f.Name()); return nil }
	run := func(id int64, keep bool) {
		t.Helper()
		if err := d.EnqueueUpload(netease.Track{ID: id}, player.ExportOptions{}, dest, &Upload{Keep: keep, Check: func(context.Context) error { return nil }, Send: send}); err != nil {
			t.Fatal(err)
		}
		d.wg.Wait()
	}
	run(1, false)
	if len(sent) != 1 || d.Has(1) {
		t.Fatal("upload-only task published a local copy")
	}
	if _, e := os.Stat(sent[0]); !os.IsNotExist(e) {
		t.Fatal("staging not cleaned")
	}
	run(2, true)
	if !d.Has(2) {
		t.Fatal("copy missing")
	}
	path := d.Entries()[0].Location
	run(2, false)
	if len(sent) != 3 || sent[2] != path || !d.Has(2) {
		t.Fatal("did not reuse existing file")
	}
	if _, e := os.Stat(path); e != nil {
		t.Fatal(e)
	}
	send = func(context.Context, *os.File) error { return errors.New("rejected") }
	run(3, true)
	if jobs := d.Tasks(); len(jobs) != 1 || !jobs[0].Failed || jobs[0].Upload == nil || d.Has(3) {
		t.Fatal("failed transfer lost retry state")
	}
	reopened, err := OpenDownloads(root, diskStorage{}, fakeExport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if h := reopened.History(); len(h) != 3 || !h[0].Local || !h[1].Local || h[2].Local || h[2].At.IsZero() {
		t.Fatal("incorrect receipts after restart", h)
	}
}

// A queued destination is stable; removal, missing files, and interruption never purge unrelated audio.
func TestDownloadsLifecycle(t *testing.T) {
	root := t.TempDir()
	one, two := t.TempDir(), t.TempDir()
	start, release := make(chan struct{}), make(chan struct{})
	d, err := OpenDownloads(root, diskStorage{}, func(ctx context.Context, tr netease.Track, o player.ExportOptions, dir string, report func(string)) (player.Exported, error) {
		if tr.ID == 1 {
			close(start)
			<-release
		}
		return fakeExport(ctx, tr, o, dir, report)
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	add := func(id int64, dir string) error { return d.Enqueue(netease.Track{ID: id}, player.ExportOptions{}, dir) }
	if err = add(1, one); err != nil {
		t.Fatal(err)
	}
	<-start
	if add(1, two) == nil {
		t.Fatal("accepted duplicate")
	}
	if err = add(2, two); err != nil {
		t.Fatal(err)
	}
	close(release)
	d.wg.Wait()
	es := d.Entries()
	if len(es) != 2 {
		t.Fatalf("entries=%+v tasks=%+v", es, d.Tasks())
	}
	if filepath.Dir(es[0].Location) != two || filepath.Dir(es[1].Location) != one {
		t.Fatal("changed destination of a queued task")
	}
	if err = os.Rename(es[1].Location, es[1].Location+".moved"); err != nil {
		t.Fatal(err)
	}
	d.Refresh()
	if d.Has(1) || !d.Has(2) {
		t.Fatal("missing audio not marked")
	}
	if err = d.Remove(1, false); err != nil {
		t.Fatal(err)
	}
	if err = d.Remove(2, true); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(es[0].Location); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	if _, err = os.Stat(es[1].Location + ".moved"); err != nil {
		t.Fatal(err)
	}
	d.Close()
	d, err = OpenDownloads(root, diskStorage{}, fakeExport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if len(d.Entries()) != 0 {
		t.Fatal("removed entries resurrected")
	}
}

// Cancellation cleans the task's partial bytes, and startup rolls back an unindexed publication without touching other files.
func TestDownloadRollback(t *testing.T) {
	root, dir := t.TempDir(), t.TempDir()
	started := make(chan struct{})
	d, err := OpenDownloads(root, diskStorage{}, func(ctx context.Context, tr netease.Track, o player.ExportOptions, stage string, report func(string)) (player.Exported, error) {
		r, err := fakeExport(ctx, tr, o, stage, report)
		close(started)
		<-ctx.Done()
		return r, errors.Join(ctx.Err(), err)
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.Enqueue(netease.Track{ID: 11}, player.ExportOptions{}, dir); err != nil {
		t.Fatal(err)
	}
	<-started
	d.Cancel(11)
	d.wg.Wait()
	if len(d.Tasks())+len(d.Entries()) != 0 {
		t.Fatal("cancelled task survived")
	}
	if _, err = os.Stat(filepath.Join(root, "stage")); !os.IsNotExist(err) {
		t.Fatal("stage survived cancellation")
	}
	p := filepath.Join(dir, "owned.mp3")
	if err = os.WriteFile(p, []byte("orphan"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = writeJSON(filepath.Join(root, "pending-interrupted.json"), journal{Dir: dir, Name: "owned.mp3", Location: p, ID: 11}); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "keep.mp3")
	os.WriteFile(other, []byte("keep"), 0600)
	d.Refresh()
	if _, err = os.Stat(p); !os.IsNotExist(err) {
		t.Fatal("orphan survived recovery")
	}
	if _, err = os.Stat(other); err != nil {
		t.Fatal(err)
	}
}

type revokedStorage struct {
	diskStorage
	denied bool
}

func (s *revokedStorage) Open(p string) (*os.File, error) {
	if s.denied {
		return nil, os.ErrPermission
	}
	return s.diskStorage.Open(p)
}

// Losing read access disables the download, restoring access re-enables it, and a failed destination can be retried elsewhere.
func TestDownloadPermissionRetry(t *testing.T) {
	s := &revokedStorage{}
	d, err := OpenDownloads(t.TempDir(), s, fakeExport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	tr := netease.Track{ID: 7}
	dst := t.TempDir()
	if err = d.Enqueue(tr, player.ExportOptions{}, filepath.Join(dst, "unavailable")); err != nil {
		t.Fatal(err)
	}
	d.wg.Wait()
	jobs := d.Tasks()
	if len(jobs) != 1 || !jobs[0].Failed || d.Has(7) {
		t.Fatal("failed download appeared in library")
	}
	if err = d.Enqueue(tr, player.ExportOptions{}, dst); err != nil {
		t.Fatal(err)
	}
	d.wg.Wait()
	if !d.Has(7) || len(d.Tasks()) != 0 {
		t.Fatalf("retry failed: %+v", d.Tasks())
	}
	s.denied = true
	d.Refresh()
	if d.Has(7) {
		t.Fatal("revoked file still advertised as playable")
	}
	s.denied = false
	d.Refresh()
	if !d.Has(7) {
		t.Fatal("restored permission did not recover file")
	}
}

// A friendly filename is independent of the task ID; a second song cannot replace the first one's bytes.
func TestFriendlyDownloadCollision(t *testing.T) {
	d, err := OpenDownloads(t.TempDir(), diskStorage{}, fakeExport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	dir := t.TempDir()
	tr := netease.Track{ID: 11, Name: "我不难过", Artists: []netease.Artist{{Name: "李荣浩"}}}
	want := filepath.Join(dir, "我不难过 - 李荣浩.mp3")
	for _, id := range []int64{11, 12} {
		tr.ID = id
		if err = d.Enqueue(tr, player.ExportOptions{}, dir); err != nil {
			t.Fatal(err)
		}
		d.wg.Wait()
	}
	es := d.Entries()
	if len(es) != 1 || es[0].Track.ID != 11 || es[0].Location != want || len(d.Tasks()) != 1 || !d.Tasks()[0].Failed {
		t.Fatalf("entries=%+v tasks=%+v", es, d.Tasks())
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("files %v: %v", files, err)
	}
	b, err := os.ReadFile(want)
	if err != nil || string(b) != "saved audio" {
		t.Fatalf("existing file: %q, %v", b, err)
	}
}

// Each channel keeps its own plays; clearing one leaves the other, and a file
// written before the split is filed by the only sign it has.
func TestRecentChannels(t *testing.T) {
	dir := t.TempDir()
	legacy := `[{"track":{"id":-1,"name":"File"},"at":"2026-12-09T00:00:00Z"},{"track":{"id":2,"name":"Cloud"},"at":"2026-12-09T00:01:00Z"}]`
	if err := os.WriteFile(filepath.Join(dir, "recent-plays.json"), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	h, err := OpenHistory(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	if p := h.PlaysFrom(HistoryLocal); len(p) != 1 || p[0].Track.ID != -1 {
		t.Fatalf("legacy local plays %+v", p)
	}
	if p := h.PlaysFrom(HistoryCatalog); len(p) != 1 || p[0].Track.ID != 2 {
		t.Fatalf("legacy catalog plays %+v", p)
	}
	// The same song downloaded and played as a file is a play of its own.
	at := time.Unix(100, 0)
	if !h.Record(netease.Track{ID: 2, Name: "Cloud"}, HistoryLocal, at) {
		t.Fatal("local play of a downloaded song refused")
	}
	if n := len(h.PlaysFrom(HistoryLocal)); n != 2 {
		t.Fatalf("local plays %d, want 2", n)
	}
	if n := len(h.PlaysFrom(HistoryCatalog)); n != 1 {
		t.Fatalf("catalog plays %d, want 1", n)
	}
	h.Clear(at.Add(time.Minute), HistoryLocal)
	if len(h.PlaysFrom(HistoryLocal)) != 0 || len(h.PlaysFrom(HistoryCatalog)) != 1 {
		t.Fatal("clearing the local channel changed the catalog's plays")
	}
}
