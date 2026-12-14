package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"milkfrog-music/internal/library"
	"milkfrog-music/internal/player"
)

// Where playback was left is kept in session.json in the user data
// directory: on quitting, and every little while as it plays, in case the
// app does not get to quit.

var sessionPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session.json"), nil
}

// saveSession keeps where playback is, if it moved on since last kept.
func (a *app) saveSession() {
	s, ok := a.pl.Session()
	if !ok {
		// Nothing has been queued in this process yet; leave restoration alone.
		if a.pl.QueueRevision() == 0 {
			return
		}
		// An explicitly emptied queue must replace the saved one, or deleting
		// its final entry would resurrect all songs on the next launch.
		s = player.Session{Shuffle: a.pl.Shuffle(), Repeat: a.pl.Repeat()}
	}
	b, err := json.Marshal(s)
	if err != nil || string(b) == a.savedSession {
		return
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	if os.WriteFile(path+".part", b, 0o600) == nil && os.Rename(path+".part", path) == nil {
		a.savedSession = string(b)
	}
}

// saveSessionNow keeps where playback is as the app leaves the screen: a
// phone is not quit, the system ends it, so the timed save may never come
// round before the process goes.
func (a *app) saveSessionNow() {
	if a.pl == nil {
		return
	}
	a.saveSession()
}

// sessionEvery is how long after playback changed, and how often as it
// plays, the session is kept.
const sessionEvery = 30 * time.Second

// keepSession saves the session a while after playback changed, and every
// while again as it plays. Paused, nothing is due, and the app sleeps.
func (a *app) keepSession() {
	if a.sessionDue {
		return
	}
	a.sessionDue = true
	sessionAfter(sessionEvery, func() {
		a.sessionDue = false
		a.saveSession()
		if a.pl.Playing() {
			a.keepSession()
		}
	})
}

// sessionAfter runs fn on the main thread after d, without redrawing a
// window as Update would.
var sessionAfter = func(d time.Duration, fn func()) {
	time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
}

// restoreSession picks up playback where it was left, paused, once the
// listener's session is back: the songs they may play depend on it.
func (a *app) restoreSession() { a.restoreSessionIf(false) }
func (a *app) restoreSessionIf(localOnly bool) {
	if a.restored {
		return
	}
	if !localOnly {
		a.restored = true
		// A user may already have started a local queue while the account check was pending.
		if a.pl.QueueRevision() != 0 {
			return
		}
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var s player.Session
	if json.Unmarshal(b, &s) != nil {
		return
	}
	if localOnly && !s.LocalOnly {
		return
	}
	a.restored = true
	a.savedSession = string(b)
	if s.LocalOnly {
		a.playingFrom(library.HistoryLocal)
	} else {
		a.playingFrom(activeChannel())
	}
	for _, t := range s.Queue {
		restorePrivateLinks(t)
	}
	for _, t := range s.Source {
		restorePrivateLinks(t)
	}
	a.pl.Restore(s)
	if s.Radio != "" && a.pl.Current() != nil {
		a.pl.AttachRadio(s.Radio, a.radioFeed(s.Radio))
	}
}
