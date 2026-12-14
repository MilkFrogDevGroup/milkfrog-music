package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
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

// restore puts the choice back without saving it, after a save that failed
// halfway through a change that also touched another setting.
func (c *ActiveSourceConfig) restore(id SourceID) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.id = id
	c.mu.Unlock()
}

// SourcePreference is one source in the listener's order, with whether it is
// enabled. The order of a slice of them is the order the listener chose.
type SourcePreference struct {
	ID      SourceID
	Enabled bool
}

// SourcePreferences is the single read/write point for the listener's source
// order and enabled set. save is optional; when set, it persists the list
// before the registry adopts it.
type SourcePreferences struct {
	mu    sync.RWMutex
	items []SourcePreference
	save  func([]SourcePreference) error
}

// NewSourcePreferences returns preferences holding items. A nil list means
// every registered source is enabled in registration order.
func NewSourcePreferences(items []SourcePreference, save func([]SourcePreference) error) *SourcePreferences {
	return &SourcePreferences{items: cloneSourcePreferences(items), save: save}
}

func cloneSourcePreferences(in []SourcePreference) []SourcePreference {
	if len(in) == 0 {
		return nil
	}
	return append([]SourcePreference(nil), in...)
}

// Get returns a copy of the current preferences.
func (p *SourcePreferences) Get() []SourcePreference {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	return cloneSourcePreferences(p.items)
}

func (p *SourcePreferences) set(items []SourcePreference) error {
	if p == nil {
		return errors.New("source: no source preferences")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.save != nil {
		if err := p.save(cloneSourcePreferences(items)); err != nil {
			return err
		}
	}
	p.items = cloneSourcePreferences(items)
	return nil
}

// RegistryOption configures NewRegistry.
type RegistryOption func(*registry)

// WithActiveSourceConfig injects the active-source setting.
func WithActiveSourceConfig(cfg *ActiveSourceConfig) RegistryOption {
	return func(r *registry) { r.active = cfg }
}

// WithSourcePreferences injects the source order and enabled set.
func WithSourcePreferences(prefs *SourcePreferences) RegistryOption {
	return func(r *registry) { r.prefs = prefs }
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
	prefs   *SourcePreferences
}

// NewRegistry returns a concurrency-safe registry. Factories are registered
// but not opened; Lookup opens one once and shares the instance.
func NewRegistry(opts ...RegistryOption) Registry {
	r := &registry{
		entries: make(map[SourceID]*registryEntry),
		active:  NewActiveSourceConfig(DefaultActiveSource, nil),
		prefs:   NewSourcePreferences(nil, nil),
	}
	for _, opt := range opts {
		opt(r)
	}
	if r.active == nil {
		r.active = NewActiveSourceConfig(DefaultActiveSource, nil)
	}
	if r.prefs == nil {
		r.prefs = NewSourcePreferences(nil, nil)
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
	if id.Private() && !slices.ContainsFunc(r.EnabledSources(), func(info SourceInfo) bool { return info.ID == id }) {
		return nil, &SourceError{Source: id, Op: "Lookup", Code: CodeUnavailable, Err: errors.New("私人音乐库已停用或移除")}
	}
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

type orderedSource struct {
	entry   *registryEntry
	enabled bool
}

// orderedLocked lists every registered source in the listener's order, with
// sources new to the settings enabled at the end. r.mu must be held.
func (r *registry) orderedLocked() []orderedSource {
	prefs := r.prefs.Get()
	seen := make(map[SourceID]bool, len(r.order))
	out := make([]orderedSource, 0, len(r.order))
	for _, pref := range prefs {
		e := r.entries[pref.ID]
		if e == nil || seen[pref.ID] {
			continue
		}
		seen[pref.ID] = true
		out = append(out, orderedSource{entry: e, enabled: pref.Enabled})
	}
	for _, id := range r.order {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, orderedSource{entry: r.entries[id], enabled: true})
	}
	return out
}

func (r *registry) OrderedSources() []SourceInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ordered := r.orderedLocked()
	out := make([]SourceInfo, 0, len(ordered))
	for _, o := range ordered {
		out = append(out, o.entry.info)
	}
	return out
}

func (r *registry) EnabledSources() []SourceInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ordered := r.orderedLocked()
	out := make([]SourceInfo, 0, len(ordered))
	for _, o := range ordered {
		if o.enabled {
			out = append(out, o.entry.info)
		}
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
	r.mu.RLock()
	defer r.mu.RUnlock()
	ordered := r.orderedLocked()
	found, enabled := false, false
	for _, o := range ordered {
		if o.entry.info.ID == id {
			found, enabled = true, o.enabled
			break
		}
	}
	if !found {
		return &SourceError{
			Source: id,
			Op:     "SetActive",
			Code:   CodeNotFound,
			Err:    fmt.Errorf("source: %q is not registered", id),
		}
	}
	if !enabled {
		return &SourceError{
			Source: id,
			Op:     "SetActive",
			Code:   CodeConfig,
			Err:    fmt.Errorf("source: %q is disabled", id),
		}
	}
	if err := r.active.Set(id); err != nil {
		return &SourceError{Source: id, Op: "SetActive", Code: CodeInternal, Err: err}
	}
	return nil
}

func (r *registry) SetSourceEnabled(ctx context.Context, id SourceID, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return &SourceError{Source: id, Op: "SetSourceEnabled", Code: CodeCanceled, Err: err}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	ordered := r.orderedLocked()
	index, enabledCount := -1, 0
	for i, o := range ordered {
		if o.enabled {
			enabledCount++
		}
		if o.entry.info.ID == id {
			index = i
		}
	}
	if index < 0 {
		return &SourceError{
			Source: id,
			Op:     "SetSourceEnabled",
			Code:   CodeNotFound,
			Err:    fmt.Errorf("source: %q is not registered", id),
		}
	}
	if ordered[index].enabled == enabled {
		return nil
	}
	if !enabled && enabledCount <= 1 {
		return &SourceError{
			Source: id,
			Op:     "SetSourceEnabled",
			Code:   CodeConfig,
			Err:    errors.New("source: at least one source must stay enabled"),
		}
	}
	items := make([]SourcePreference, len(ordered))
	for i, o := range ordered {
		items[i] = SourcePreference{ID: o.entry.info.ID, Enabled: o.enabled}
	}
	items[index].Enabled = enabled

	if !enabled && r.active.Get() == id {
		next := SourceID("")
		for _, o := range ordered {
			if o.entry.info.ID != id && o.enabled {
				next = o.entry.info.ID
				break
			}
		}
		if next == "" {
			return &SourceError{
				Source: id,
				Op:     "SetSourceEnabled",
				Code:   CodeConfig,
				Err:    errors.New("source: no source left to activate"),
			}
		}
		previous := r.active.Get()
		if err := r.active.Set(next); err != nil {
			return &SourceError{Source: id, Op: "SetSourceEnabled", Code: CodeInternal, Err: err}
		}
		if err := r.prefs.set(items); err != nil {
			if rollback := r.active.Set(previous); rollback != nil {
				r.active.restore(previous)
			}
			return &SourceError{Source: id, Op: "SetSourceEnabled", Code: CodeInternal, Err: err}
		}
		return nil
	}
	if err := r.prefs.set(items); err != nil {
		return &SourceError{Source: id, Op: "SetSourceEnabled", Code: CodeInternal, Err: err}
	}
	return nil
}

func (r *registry) MoveSource(ctx context.Context, from, to int) error {
	if err := ctx.Err(); err != nil {
		return &SourceError{Op: "MoveSource", Code: CodeCanceled, Err: err}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	ordered := r.orderedLocked()
	if from < 0 || from >= len(ordered) || to < 0 || to >= len(ordered) {
		return &SourceError{
			Op:   "MoveSource",
			Code: CodeConfig,
			Err:  fmt.Errorf("source: move %d to %d out of range", from, to),
		}
	}
	if from == to {
		return nil
	}
	moved := ordered[from]
	if from < to {
		copy(ordered[from:to], ordered[from+1:to+1])
	} else {
		copy(ordered[to+1:from+1], ordered[to:from])
	}
	ordered[to] = moved
	items := make([]SourcePreference, len(ordered))
	for i, o := range ordered {
		items[i] = SourcePreference{ID: o.entry.info.ID, Enabled: o.enabled}
	}
	if err := r.prefs.set(items); err != nil {
		return &SourceError{Op: "MoveSource", Code: CodeInternal, Err: err}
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

// ReplacePrivate swaps an instance without invalidating other loaded sources.
func ReplacePrivate(reg Registry, id SourceID, f SourceFactory) error {
	r, ok := reg.(*registry)
	if !ok || !id.Private() || f != nil && f.Info().ID != id {
		return errors.New("invalid private source")
	}
	r.mu.Lock()
	old := r.entries[id]
	if f == nil {
		if r.active.Get() == id {
			r.mu.Unlock()
			return errors.New("请先切换到其他音源")
		}
		delete(r.entries, id)
		r.order = slices.DeleteFunc(r.order, func(k SourceID) bool { return k == id })
	} else {
		if old == nil {
			r.order = append(r.order, id)
		}
		r.entries[id] = &registryEntry{factory: f, info: f.Info(), state: SourceUnloaded}
	}
	r.mu.Unlock()
	if old != nil {
		old.mu.Lock()
		defer old.mu.Unlock()
		if cl, ok := old.source.(io.Closer); ok {
			return cl.Close()
		}
	}
	return nil
}
