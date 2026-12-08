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
	"unicode"
	"unicode/utf8"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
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
	Track  netease.Track
	Stage  string
	Failed bool
	opts   player.ExportOptions
	dir    string
	cancel context.CancelFunc
	ctx    context.Context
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
	return d, nil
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
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || t.ID <= 0 || t.ProgramID != 0 {
		return errors.New("不能下载此歌曲")
	}
	if slices.ContainsFunc(d.entries, func(e Entry) bool { return e.Track.ID == t.ID && !e.Missing }) {
		return errors.New("歌曲已下载")
	}
	if at := slices.IndexFunc(d.tasks, func(j *Task) bool { return j.Track.ID == t.ID }); at >= 0 {
		if !d.tasks[at].Failed {
			return errors.New("已在下载队列中")
		}
		d.tasks = slices.Delete(d.tasks, at, at+1)
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.tasks = append(d.tasks, &Task{Track: t, opts: opt, dir: dir, Stage: "排队中", ctx: ctx, cancel: cancel})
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
		d.mu.Unlock()
		report := func(s string) { d.mu.Lock(); t.Stage = s; d.mu.Unlock(); d.notify(0) }
		d.notify(0)
		err := d.run(t, report)
		d.mu.Lock()
		if err != nil && t.ctx.Err() == nil {
			t.Stage = err.Error()
			t.Failed = true
		} else {
			d.tasks = slices.DeleteFunc(d.tasks, func(j *Task) bool { return j == t })
		}
		t.cancel()
		d.mu.Unlock()
		d.notify(t.Track.ID)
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
	report("保存")
	d.disk.Lock()
	defer d.disk.Unlock()
	if err = t.ctx.Err(); err != nil {
		return err
	}
	j := journal{MusicDefault: t.dir == "", Dir: t.dir, Name: "milkfrog-" + token() + ".mp3", ID: t.Track.ID}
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
	final, err := d.storage.Publish(j.Location, fileName(t.Track))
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
