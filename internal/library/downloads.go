package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/transfer"
)

// Storage allocates a new destination, never an existing user file. The intent
// (directory and random name) is journaled before allocation for crash recovery.
type Storage interface {
	Create(dir, name string) (string, error)
	Write(context.Context, string, string) error
	Publish(location, name string) (string, error)
	Open(string) (*os.File, error)
	Remove(string) error
	Recover(dir, name, location string) error
}

type Entry struct {
	Track        netease.Track
	Location     string
	Frames, Size int64
	Missing      bool `json:"-"`
}

type Task struct {
	Progress transfer.Progress
	Upload   *Upload
	Track    netease.Track
	Stage    string
	Failed   bool
	opts     player.ExportOptions
	dir      string
	cancel   context.CancelFunc
	ctx      context.Context
}

// Upload is captured once per batch. Existing local files never belong to the task.
type Upload struct {
	Target string
	Keep   bool
	Check  func(context.Context) error
	Send   func(context.Context, *os.File) error
	Local  func(context.Context, int64) (*os.File, int64, error)
}

// Completion is a receipt, independent of the local file index. Upload-only
// jobs have no local entry, and deleting a file does not undo a transfer.
type Completion struct {
	Name, Artist, Target string
	Local                bool
	At                   time.Time
}

type Export func(context.Context, netease.Track, player.ExportOptions, string, func(string)) (player.Exported, error)
type journal struct {
	Published           bool `json:",omitempty"` // Location is the actual destination returned by a path-changing publish.
	MusicDefault        bool `json:",omitempty"` // Older empty-dir journals belong to Downloads/MilkFrog Music.
	Dir, Name, Location string
	ID                  int64
}

type Downloads struct {
	mu              sync.Mutex
	disk            sync.Mutex
	root            string
	storage         Storage
	export          Export
	changed         func(int64)
	entries         []Entry
	history         []Completion
	byID            map[int64]int
	tasks           []*Task
	running, closed bool
	wg              sync.WaitGroup
}

func OpenDownloads(root string, store Storage, export Export, changed func(int64)) (*Downloads, error) {
	d := &Downloads{root: root, storage: store, export: export, changed: changed}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	if err := readJSON(d.index(), &d.entries); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.RemoveAll(filepath.Join(root, "stage")); err != nil {
		return nil, err
	}
	d.reindex()
	if err := readJSON(d.historyPath(), &d.history); err != nil {
		d.history = nil
		for _, e := range d.entries {
			d.history = append(d.history, Completion{Name: e.Track.Name, Artist: e.Track.ArtistNames(), Local: true})
		}
	}
	return d, nil
}

func (d *Downloads) historyPath() string { return filepath.Join(d.root, "download-history.json") }

func (d *Downloads) History() []Completion {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.history)
}

func (d *Downloads) index() string { return filepath.Join(d.root, "downloads.json") }

// reindex runs under mu, or during construction. Rendering rows only consults memory.
func (d *Downloads) reindex() {
	d.byID = make(map[int64]int, len(d.entries))
	for i, e := range d.entries {
		d.byID[e.Track.ID] = i
	}
}
func (d *Downloads) recover(path string) error {
	var j journal
	err := readJSON(path, &j)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	d.mu.Lock()
	committed := slices.ContainsFunc(d.entries, func(e Entry) bool { return e.Location == j.Location && e.Track.ID == j.ID })
	d.mu.Unlock()
	if !committed {
		dir := j.Dir
		if dir == "" {
			dir, err = defaultRecoveryDir(!j.MusicDefault)
			if err != nil {
				return err
			}
		}
		if j.Published {
			err = d.storage.Remove(j.Location)
			if errors.Is(err, os.ErrNotExist) {
				err = nil
			}
		} else {
			err = d.storage.Recover(dir, j.Name, j.Location)
		}
		if err != nil {
			return err
		}
	}
	return os.Remove(path)
}

func (d *Downloads) Entries() []Entry {
	d.mu.Lock()
	defer d.mu.Unlock()
	return slices.Clone(d.entries)
}

func (d *Downloads) Tasks() []Task {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Task, len(d.tasks))
	for i, t := range d.tasks {
		out[i] = *t
	}
	return out
}

func (d *Downloads) Has(id int64) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	i, ok := d.byID[id]
	return ok && !d.entries[i].Missing
}

func (d *Downloads) Open(ctx context.Context, id int64) (*os.File, int64, error) {
	d.mu.Lock()
	i, ok := d.byID[id]
	if !ok {
		d.mu.Unlock()
		return nil, 0, os.ErrNotExist
	}
	e := d.entries[i]
	d.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	f, err := d.storage.Open(e.Location)
	if err == nil {
		var st os.FileInfo
		st, err = f.Stat()
		if err == nil && (st.Size() != e.Size || !st.Mode().IsRegular()) {
			err = errors.New("文件已改变")
		}
		if err != nil {
			f.Close()
		}
	}
	d.mu.Lock()
	i, ok = d.byID[id]
	changed := ok && d.entries[i].Location == e.Location && d.entries[i].Missing != (err != nil)
	if changed {
		d.entries[i].Missing = err != nil
	}
	d.mu.Unlock()
	if changed {
		d.notify(id)
	}
	return f, e.Frames, err
}

func (d *Downloads) Refresh() {
	d.disk.Lock()
	// An inaccessible old tree keeps its own journal and never blocks a new destination.
	paths, _ := filepath.Glob(filepath.Join(d.root, "pending-*.json"))
	for _, path := range paths {
		_ = d.recover(path)
	}
	d.disk.Unlock()
	for _, e := range d.Entries() {
		if f, _, err := d.Open(context.Background(), e.Track.ID); err == nil {
			f.Close()
		}
	}
}

func (d *Downloads) notify(id int64) {
	if d.changed != nil {
		d.changed(id)
	}
}

func (d *Downloads) Enqueue(t netease.Track, opt player.ExportOptions, dir string) error {
	return d.EnqueueUpload(t, opt, dir, nil)
}

func (d *Downloads) EnqueueUpload(t netease.Track, opt player.ExportOptions, dir string, upload *Upload) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || t.ID == 0 || t.ID < 0 && (upload == nil || upload.Local == nil) || t.ProgramID != 0 {
		return errors.New("不能下载此歌曲")
	}
	if upload == nil && slices.ContainsFunc(d.entries, func(e Entry) bool { return e.Track.ID == t.ID && !e.Missing }) {
		return errors.New("歌曲已下载")
	}
	if at := slices.IndexFunc(d.tasks, func(j *Task) bool { return j.Track.ID == t.ID }); at >= 0 {
		if !d.tasks[at].Failed {
			return errors.New("已在下载队列中")
		}
		d.tasks = slices.Delete(d.tasks, at, at+1)
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.tasks = append(d.tasks, &Task{Track: t, opts: opt, dir: dir, Stage: "排队中", ctx: ctx, cancel: cancel, Upload: upload})
	if !d.running {
		d.running = true
		d.wg.Add(1)
		go d.worker()
	}
	return nil
}

func (d *Downloads) Cancel(id int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i, t := range d.tasks {
		if t.Track.ID == id {
			t.cancel()
			if t.Stage == "排队中" || t.Failed {
				d.tasks = slices.Delete(d.tasks, i, i+1)
			}
			return
		}
	}
}

func (d *Downloads) Close() { d.Stop(); d.wg.Wait() }
func (d *Downloads) Stop() {
	d.mu.Lock()
	d.closed = true
	for _, t := range d.tasks {
		t.cancel()
	}
	d.mu.Unlock()
}

func (d *Downloads) worker() {
	defer d.wg.Done()
	for {
		d.mu.Lock()
		i := slices.IndexFunc(d.tasks, func(j *Task) bool { return !j.Failed })
		if i < 0 || d.closed {
			d.running = false
			d.mu.Unlock()
			return
		}
		t := d.tasks[i]
		t.Stage = "找源"
		work := *t
		var last time.Time
		d.mu.Unlock()
		report := func(s string) {
			d.mu.Lock()
			t.Stage, t.Progress, last = s, transfer.Progress{}, time.Time{}
			d.mu.Unlock()
			d.notify(0)
		}
		work.ctx = transfer.WithReporter(t.ctx, func(p transfer.Progress) {
			d.mu.Lock()
			if t.ctx.Err() != nil {
				d.mu.Unlock()
				return
			}
			t.Progress = p
			if p.Retrying {
				t.Stage = "正在重新连接私人库"
			} else if p.Total > 0 && t.Stage == "正在重新连接私人库" {
				t.Stage = "上传到私人音乐库"
			}
			if p.Confirming {
				t.Stage = "等待服务器确认"
			}
			redraw := p.Retrying || p.Confirming || p.Done == p.Total || time.Since(last) >= 120*time.Millisecond
			if redraw {
				last = time.Now()
			}
			d.mu.Unlock()
			if redraw {
				d.notify(0)
			}
		})
		d.notify(0)
		err := d.run(&work, report)
		d.mu.Lock()
		if err != nil && t.ctx.Err() == nil {
			t.Stage += "：" + err.Error()
			t.Failed = true
		} else {
			d.tasks = slices.DeleteFunc(d.tasks, func(j *Task) bool { return j == t })
		}
		if err == nil {
			receipt := Completion{Name: t.Track.Name, Artist: t.Track.ArtistNames(), At: time.Now(), Local: true}
			if u := t.Upload; u != nil {
				receipt.Target = u.Target
				_, found := d.byID[t.Track.ID]
				receipt.Local = found || t.Track.ID < 0
			}
			d.history = append([]Completion{receipt}, d.history...)
		}
		history := d.history
		t.cancel()
		d.mu.Unlock()
		d.notify(t.Track.ID)
		if err == nil {
			_ = writeJSON(d.historyPath(), history)
		}
	}
}

func fileName(t netease.Track) string {
	s := strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, t.Name+" - "+t.ArtistNames())
	for len(s) > 150 {
		_, n := utf8.DecodeLastRuneInString(s)
		s = s[:len(s)-n]
	}
	return strings.TrimSpace(s) + ".mp3"
}

func (d *Downloads) run(t *Task, report func(string)) error {
	if u := t.Upload; u != nil {
		report("连接私人音乐库")
		if err := u.Check(t.ctx); err != nil {
			return err
		}
		if t.Track.ID < 0 || d.Has(t.Track.ID) {
			open := d.Open
			if t.Track.ID < 0 {
				open = u.Local
			}
			f, _, err := open(t.ctx, t.Track.ID)
			if err != nil {
				return errors.New("无法打开已有的本地文件")
			}
			defer f.Close()
			report("上传到私人音乐库")
			return u.Send(t.ctx, f)
		}
	}
	dir := filepath.Join(d.root, "stage")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	result, err := d.export(t.ctx, t.Track, t.opts, dir, report)
	if err != nil {
		return err
	}
	st, err := os.Stat(result.Path)
	if err != nil {
		return err
	}
	if u := t.Upload; u != nil {
		report("上传到私人音乐库")
		f, e := os.Open(result.Path)
		if e != nil {
			return e
		}
		e = u.Send(t.ctx, f)
		f.Close()
		if e != nil || !u.Keep {
			return e
		}
	}
	report("保存")
	d.disk.Lock()
	defer d.disk.Unlock()
	if err = t.ctx.Err(); err != nil {
		return err
	}
	ext := ".mp3"
	if t.Track.Ref.Source.Private() {
		ext = filepath.Ext(result.Path)
	}
	j := journal{MusicDefault: t.dir == "", Dir: t.dir, Name: "milkfrog-" + token() + ext, ID: t.Track.ID}
	jp := filepath.Join(d.root, "pending-"+token()+".json")
	if err = writeJSON(jp, j); err != nil {
		return err
	}
	j.Location, err = d.storage.Create(j.Dir, j.Name)
	if err != nil {
		_ = os.Remove(jp)
		return fmt.Errorf("无法写入下载目录：%w", err)
	}
	defer func() { _ = d.recover(jp) }()
	if err = writeJSON(jp, j); err != nil {
		return err
	}
	if err = d.storage.Write(t.ctx, j.Location, result.Path); err != nil {
		return err
	}
	if err = t.ctx.Err(); err != nil {
		return err
	}
	base := strings.TrimSuffix(fileName(t.Track), ".mp3")
	final, err := d.storage.Publish(j.Location, base+ext)
	// Two independent libraries can contain different masters with identical tags.
	for n := 2; t.Track.Ref.Source.Private() && errors.Is(err, errDuplicateName) && n <= 999; n++ {
		if e := t.ctx.Err(); e != nil {
			return e
		}
		final, err = d.storage.Publish(j.Location, fmt.Sprintf("%s (%d)%s", base, n, ext))
	}
	if err != nil {
		return err
	}
	if final != j.Location {
		j.Location = final
		// A path-changing publication is now owned. Never recover by a guessed display name.
		j.Published = true
		if err = writeJSON(jp, j); err != nil {
			_ = d.storage.Remove(final)
			return err
		}
	}
	// A document provider may supply a pipe or short data even after a successful write.
	f, err := d.storage.Open(final)
	if err != nil {
		return err
	}
	saved, err := f.Stat()
	_, seekErr := f.Seek(0, 0)
	f.Close()
	if err != nil || seekErr != nil || !saved.Mode().IsRegular() || saved.Size() != st.Size() {
		return errors.New("目标目录未保存可离线播放的完整文件")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if err = t.ctx.Err(); err != nil {
		return err
	}
	entries := slices.DeleteFunc(slices.Clone(d.entries), func(e Entry) bool { return e.Track.ID == t.Track.ID })
	entries = append([]Entry{{Track: t.Track, Location: j.Location, Frames: result.Frames, Size: st.Size()}}, entries...)
	if err = writeJSON(d.index(), entries); err == nil {
		d.entries = entries
		d.reindex()
	}
	return err
}

func (d *Downloads) Remove(id int64, file bool) error {
	d.disk.Lock()
	defer d.disk.Unlock()
	d.mu.Lock()
	i := slices.IndexFunc(d.entries, func(e Entry) bool { return e.Track.ID == id })
	if i < 0 {
		d.mu.Unlock()
		return nil
	}
	e := d.entries[i]
	d.mu.Unlock()
	if file {
		if err := d.storage.Remove(e.Location); err != nil {
			return err
		}
	}
	d.mu.Lock()
	next := slices.Delete(slices.Clone(d.entries), i, i+1)
	err := writeJSON(d.index(), next)
	if err == nil {
		d.entries = next
		d.reindex()
	}
	d.mu.Unlock()
	d.notify(id)
	return err
}
