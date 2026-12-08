package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync"
	"time"
)

// DefaultActiveSource is the source chosen before the listener picks one.
const DefaultActiveSource = SourceNetEase

// ActiveSourceConfig is the single read/write point for the active source.
// save is optional; when set, it persists the choice (for example to the
// app's settings file) every time Set succeeds.
type ActiveSourceConfig struct {
	mu   sync.RWMutex
	id   SourceID
	save func(SourceID) error
}

// NewActiveSourceConfig returns a config holding id, or DefaultActiveSource
// when id is empty. save may be nil for an in-memory choice.
func NewActiveSourceConfig(id SourceID, save func(SourceID) error) *ActiveSourceConfig {
	if id == "" {
		id = DefaultActiveSource
	}
	return &ActiveSourceConfig{id: id, save: save}
}

// Get returns the current active source.
func (c *ActiveSourceConfig) Get() SourceID {
	if c == nil {
		return DefaultActiveSource
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.id
}

// Set stores id, calling save first so a failed write does not leave the
// registry ahead of the persisted setting.
func (c *ActiveSourceConfig) Set(id SourceID) error {
	if c == nil {
		return errors.New("source: no active-source config")
	}
	if id == "" {
		return errors.New("source: empty active source")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.save != nil {
		if err := c.save(id); err != nil {
			return err
		}
	}
	c.id = id
	return nil
}

// RegistryOption configures NewRegistry.
type RegistryOption func(*registry)

// WithActiveSourceConfig injects the active-source setting.
func WithActiveSourceConfig(cfg *ActiveSourceConfig) RegistryOption {
	return func(r *registry) { r.active = cfg }
}

type registryEntry struct {
	factory SourceFactory
	info    SourceInfo

	mu       sync.Mutex
	source   MusicSource
	state    SourceState
	lastErr  string
	lastUsed time.Time
}

type registry struct {
	mu      sync.RWMutex
	order   []SourceID
	entries map[SourceID]*registryEntry
	active  *ActiveSourceConfig
}

// NewRegistry returns a concurrency-safe registry. Factories are registered
// but not opened; Lookup opens one once and shares the instance.
func NewRegistry(opts ...RegistryOption) Registry {
	r := &registry{
		entries: make(map[SourceID]*registryEntry),
		active:  NewActiveSourceConfig(DefaultActiveSource, nil),
	}
	for _, opt := range opts {
		opt(r)
	}
	if r.active == nil {
		r.active = NewActiveSourceConfig(DefaultActiveSource, nil)
	}
	return r
}

var defaultRegistry Registry = NewRegistry()

// DefaultRegistry is the process-wide registry the app registers defaults
// into. It starts empty so constructing it never loads a source.
func DefaultRegistry() Registry { return defaultRegistry }

// SetDefaultRegistry replaces the process-wide registry, mainly for tests.
func SetDefaultRegistry(r Registry) {
	if r != nil {
		defaultRegistry = r
	}
}

func (r *registry) Register(factory SourceFactory) error {
	if factory == nil {
		return errors.New("source: nil factory")
	}
	info := factory.Info()
	if info.ID == "" {
		return errors.New("source: factory has no id")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.entries[info.ID]; exists {
		return fmt.Errorf("source: %q already registered", info.ID)
	}
	r.entries[info.ID] = &registryEntry{factory: factory, info: info, state: SourceUnloaded}
	r.order = append(r.order, info.ID)
	return nil
}

func (r *registry) entry(id SourceID) *registryEntry {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.entries[id]
}

func (r *registry) Lookup(ctx context.Context, id SourceID) (MusicSource, error) {
	e := r.entry(id)
	if e == nil {
		return nil, &SourceError{
			Source: id,
			Op:     "Lookup",
			Code:   CodeNotFound,
			Err:    fmt.Errorf("source: %q is not registered", id),
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.source != nil {
		e.lastUsed = time.Now()
		return e.source, nil
	}
	e.state = SourceLoading
	src, err := e.factory.Open(ctx, SourceConfig{})
	if err != nil {
		e.state = SourceFailed
		e.lastErr = err.Error()
		return nil, registryError(id, "Open", err)
	}
	if src == nil {
		e.state = SourceFailed
		e.lastErr = "factory returned no source"
		return nil, &SourceError{Source: id, Op: "Open", Code: CodeInternal, Err: errors.New("source: factory returned no source")}
	}
	e.source = src
	e.state = SourceReady
	e.lastErr = ""
	e.lastUsed = time.Now()
	return src, nil
}

func registryError(id SourceID, op string, err error) error {
	code, retryable := CodeInternal, false
	switch {
	case errors.Is(err, context.Canceled):
		code = CodeCanceled
	case errors.Is(err, context.DeadlineExceeded):
		code, retryable = CodeTemporary, true
	}
	return &SourceError{Source: id, Op: op, Code: code, Retryable: retryable, Err: err}
}

func (r *registry) List() []SourceInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]SourceInfo, 0, len(r.order))
	for _, id := range r.order {
		out = append(out, r.entries[id].info)
	}
	return out
}

func (r *registry) Statuses() []SourceStatus {
	r.mu.RLock()
	entries := make([]*registryEntry, 0, len(r.order))
	for _, id := range r.order {
		entries = append(entries, r.entries[id])
	}
	r.mu.RUnlock()
	out := make([]SourceStatus, 0, len(entries))
	for _, e := range entries {
		e.mu.Lock()
		out = append(out, SourceStatus{
			Info:       e.info,
			State:      e.state,
			LastErr:    e.lastErr,
			LastUsedAt: e.lastUsed,
		})
		e.mu.Unlock()
	}
	return out
}

func (r *registry) ActiveID() SourceID { return r.active.Get() }

func (r *registry) Active(ctx context.Context) (MusicSource, error) {
	return r.Lookup(ctx, r.ActiveID())
}

func (r *registry) SetActive(ctx context.Context, id SourceID) error {
	if err := ctx.Err(); err != nil {
		return &SourceError{Source: id, Op: "SetActive", Code: CodeCanceled, Err: err}
	}
	if r.entry(id) == nil {
		return &SourceError{
			Source: id,
			Op:     "SetActive",
			Code:   CodeNotFound,
			Err:    fmt.Errorf("source: %q is not registered", id),
		}
	}
	if err := r.active.Set(id); err != nil {
		return &SourceError{Source: id, Op: "SetActive", Code: CodeInternal, Err: err}
	}
	return nil
}

func (r *registry) Close(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	entries := make([]*registryEntry, 0, len(r.order))
	for _, id := range r.order {
		entries = append(entries, r.entries[id])
	}
	r.mu.Unlock()
	var errs []error
	for _, e := range entries {
		e.mu.Lock()
		if closer, ok := e.source.(io.Closer); ok && e.source != nil {
			if err := closer.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		e.source = nil
		e.state = SourceUnloaded
		e.lastErr = ""
		e.mu.Unlock()
	}
	return errors.Join(errs...)
}
