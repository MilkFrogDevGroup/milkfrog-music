// Package mediasession is the demo's Android MediaSession/MediaStyle bridge.
// It registers system controls for the simulated clock; it plays no audio.
package mediasession

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

const pluginID = "lyricsDemoMedia"

type State struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Artist   string `json:"artist"`
	Duration int64  `json:"duration"` // milliseconds
	Position int64  `json:"position"`
	Playing  bool   `json:"playing"`
	Revision uint64 `json:"revision"`
	Cover    []byte `json:"cover,omitempty"`
}

type Command struct {
	Action   string `json:"action"`
	Position int64  `json:"position"`
	Revision uint64 `json:"revision"`
}

type request struct {
	state  State
	queued time.Time
}

// Session serializes native calls and coalesces superseded snapshots. No UI
// Context, Element or mutable demo data crosses into its worker.
type Session struct {
	pending chan request
	done    chan struct{}
	once    sync.Once
	off     func()
}

// Open must run after App is ready. Commands arrive on MyGo's main thread,
// including while the Activity is in the background.
func Open(command func(Command)) *Session {
	s := &Session{pending: make(chan request, 1), done: make(chan struct{})}
	plugin := mygo.Native(pluginID)
	s.off = plugin.On("command", func(data []byte) {
		var cmd Command
		if err := json.Unmarshal(data, &cmd); err == nil {
			command(cmd)
		}
	})
	go func() {
		var artwork []byte
		for {
			select {
			case <-s.done:
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				_ = plugin.Call(ctx, "close", nil, nil)
				cancel()
				return
			case req := <-s.pending:
				state := req.state
				if state.Playing {
					state.Position = min(state.Duration, state.Position+time.Since(req.queued).Milliseconds())
				}
				// Native retains the cover when it is omitted. Always send it after a
				// failed call, so a later service creation never loses its artwork.
				if bytes.Equal(state.Cover, artwork) {
					state.Cover = nil
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				err := plugin.Call(ctx, "update", state, nil)
				cancel()
				if err != nil {
					artwork = nil
					log.Printf("Android demo media session: %v", err)
				} else if len(state.Cover) > 0 {
					artwork = state.Cover
				}
			}
		}
	}()
	return s
}

// Publish is nonblocking; call it only from the app's main thread.
func (s *Session) Publish(state State) {
	req := request{state, time.Now()}
	select {
	case s.pending <- req:
	default:
		select {
		case <-s.pending:
		default:
		}
		s.pending <- req
	}
}

func (s *Session) Close() {
	s.once.Do(func() { s.off(); close(s.done) })
}

// ShowLiveUpdates opens the native opt-in experiment and capability diagnostics.
// It never waits for a permission dialog on MyGo's UI thread.
func (s *Session) ShowLiveUpdates() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := mygo.Native(pluginID).Call(ctx, "liveUpdates", nil, nil); err != nil {
			log.Printf("Android Live Updates: %v", err)
		}
	}()
}
