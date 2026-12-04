// Package androidmedia adapts the existing Go player to Android's system transport.
// It does not decode audio or maintain a second playback clock.
package androidmedia

import (
	"context"
	"encoding/json"
	"log"
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// State is a snapshot copied on the UI thread. Active includes loading the next
// track, so the service must not release its wake lock between songs.
type State struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	Album     string `json:"album"`
	Duration  int64  `json:"duration"`
	Position  int64  `json:"position"`
	Active    bool   `json:"active"`
	Buffering bool   `json:"buffering"`
	Cover     []byte `json:"cover,omitempty"`
	Serial    int64  `json:"serial"` // latest native transport command applied by Go
}

type Command struct {
	Action   string `json:"action"`
	ID       string `json:"id"`
	Position int64  `json:"position"`
	Serial   int64  `json:"serial"`
}

type Session struct {
	pending chan State
	done    chan struct{}
	once    sync.Once
	off     func()
	serial  int64 // read and written on the Go main thread
}

// Open receives commands on MyGo's main thread, even with the Activity hidden.
func Open(command func(Command)) *Session {
	s := &Session{pending: make(chan State, 1), done: make(chan struct{})}
	plugin := mygo.Native("milkfrogeMedia")
	s.off = plugin.On("command", func(data []byte) {
		var cmd Command
		if json.Unmarshal(data, &cmd) == nil {
			if cmd.Serial != 0 && cmd.Serial <= s.serial {
				return
			}
			s.serial = max(s.serial, cmd.Serial)
			command(cmd)
		}
	})
	go func() {
		for {
			select {
			case <-s.done:
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				_ = plugin.Call(ctx, "close", nil, nil)
				cancel()
				return
			case state := <-s.pending:
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				err := plugin.Call(ctx, "update", state, nil)
				cancel()
				if err != nil {
					log.Printf("Android media: %v", err)
				}
			}
		}
	}()
	return s
}

// Publish coalesces obsolete snapshots without blocking playback or the UI.
func (s *Session) Publish(state State) {
	state.Serial = s.serial
	select {
	case s.pending <- state:
	default:
		select {
		case <-s.pending:
		default:
		}
		s.pending <- state
	}
}

func (s *Session) Close() { s.once.Do(func() { s.off(); close(s.done) }) }
