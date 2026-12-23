package skinfile

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// debounce is how long Watch waits after the last event before calling
// onChange, so an editor's burst of writes and renames reloads once.
const debounce = 80 * time.Millisecond

// Watch calls onChange after something changes in dir: a skin file written,
// removed or renamed into place, a symlink repointed, or the real file a
// symlink points at written. The directory is created when missing.
//
// The OS events are the fast path; a check once a second is the safety net
// under them, because some platforms miss a symlink being repointed or a
// directory swapped out (macOS's kqueue does), and a skin tool that switches
// themes by renaming a link should still take effect within a second.
//
// onChange runs on the watcher's own goroutine; a caller that touches UI
// state marshals it to its UI thread. Bursts of events are collected into
// one call. The returned stop function ends the watch and waits for the
// goroutine to exit; calling it more than once is safe.
func Watch(dir string, onChange func()) (stop func(), err error) {
	return WatchDirs([]string{dir}, onChange)
}

// WatchDirs is Watch for several directories at once. Each directory is
// created when missing; a directory that cannot be created or watched is
// reported in the returned error while the others keep being watched. One
// change in any of them calls onChange once.
func WatchDirs(dirs []string, onChange func()) (stop func(), err error) {
	if onChange == nil {
		return func() {}, nil
	}
	var watchedDirs []string
	seenDirs := map[string]bool{}
	for _, dir := range dirs {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		dir = filepath.Clean(dir)
		if seenDirs[dir] {
			continue
		}
		seenDirs[dir] = true
		watchedDirs = append(watchedDirs, dir)
	}
	if len(watchedDirs) == 0 {
		return func() {}, nil
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	var problems []error
	active := make([]string, 0, len(watchedDirs))
	watched := map[string]bool{}
	for _, dir := range watchedDirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", dir, err))
			continue
		}
		if err := w.Add(dir); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", dir, err))
			continue
		}
		active = append(active, dir)
		watched[dir] = true
	}
	if len(active) == 0 {
		w.Close()
		return func() {}, errors.Join(problems...)
	}
	stopCh := make(chan struct{})
	done := make(chan struct{})

	// watched holds the active directories and the real files of symlinked skin
	// files. A theme tool that rewrites the target of a symlink in place
	// never touches the directory, so the target is watched too.
	watchTargets := func(dir string) {
		// A real file a symlinked skin points at, so a theme tool that
		// rewrites its target in place (never touching the directory) is
		// reported by the OS too, not only by the once-a-second check.
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.Type()&fs.ModeSymlink == 0 || !strings.EqualFold(filepath.Ext(e.Name()), Ext) {
				continue
			}
			real, err := filepath.EvalSymlinks(filepath.Join(dir, e.Name()))
			if err != nil || watched[real] {
				continue
			}
			if err := w.Add(real); err == nil {
				watched[real] = true
			}
		}
	}
	// Finish the initial watch and fingerprint synchronously. Otherwise a
	// write between Watch returning and the goroutine starting would be missed:
	// it would be folded into the first fingerprint and no event would follow.
	for _, dir := range active {
		watchTargets(dir)
	}
	last := make(map[string]string, len(active))
	for _, dir := range active {
		last[dir] = fingerprint(dir)
	}

	go func() {
		defer close(done)
		defer w.Close()
		var timer *time.Timer
		var fire <-chan time.Time
		schedule := func() {
			if timer == nil {
				timer = time.NewTimer(debounce)
				fire = timer.C
				return
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(debounce)
		}

		// A directory replaced under a watch (deleted and recreated) drops
		// silently; the tick notices and attaches again.
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		changed := func() bool {
			different := false
			for _, dir := range active {
				if fp := fingerprint(dir); fp != last[dir] {
					last[dir] = fp
					different = true
				}
			}
			return different
		}

		for {
			select {
			case <-stopCh:
				if timer != nil {
					timer.Stop()
				}
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if ev.Op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename) == 0 {
					continue
				}
				if dir := filepath.Clean(ev.Name); watched[dir] && ev.Op&(fsnotify.Remove|fsnotify.Rename) != 0 {
					delete(watched, dir)
				}
				schedule()
			case _, ok := <-w.Errors:
				if !ok {
					return
				}
				// Nothing to do here: a dropped watch is re-attached on the
				// next tick, and a failed reload is reported by the caller's
				// own load.
			case <-tick.C:
				for _, dir := range active {
					if !watched[dir] {
						if err := os.MkdirAll(dir, 0o755); err == nil {
							if err := w.Add(dir); err == nil {
								watched[dir] = true
							}
						}
					}
					watchTargets(dir)
				}
				// Files may have changed in a way no event reported, or may
				// already sit in the directory after it was made again.
				if changed() {
					schedule()
				}
			case <-fire:
				timer, fire = nil, nil
				for _, dir := range active {
					watchTargets(dir)
					last[dir] = fingerprint(dir)
				}
				onChange()
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			close(stopCh)
			<-done
		})
	}, errors.Join(problems...)
}

// fingerprint is a cheap summary of what a reload would find: the skin files'
// names, where symlinks point, and the size and modification time of each
// real file. A directory that is gone has its own value, so the files put
// back into a recreated directory differ from it.
func fingerprint(dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "<none>"
	}
	var b strings.Builder
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") || !strings.EqualFold(filepath.Ext(name), Ext) {
			continue
		}
		path := filepath.Join(dir, name)
		line := name
		if e.Type()&fs.ModeSymlink != 0 {
			if real, err := filepath.EvalSymlinks(path); err == nil {
				line += "->" + real
			} else {
				line += "->?"
			}
		}
		info, err := os.Stat(path)
		switch {
		case err != nil:
			line += "|!"
		case info.IsDir():
			continue
		default:
			line += fmt.Sprintf("|%d|%d", info.Size(), info.ModTime().UnixNano())
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}
