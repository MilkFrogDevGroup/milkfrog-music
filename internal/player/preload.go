package player

import (
	"context"
	"runtime"
	"time"

	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

// A slot is owned by the main thread. Workers carry the source pointer, never
// an index back into a queue which the listener may have replaced meanwhile.
type preparationKey struct {
	ref                        sourcepkg.Ref
	id, program, duration      int64
	name, artists, quality     string
	order                      string
	unlock, youtube, normalize bool
	localOnly                  bool
}
type nextPreparation struct {
	key    preparationKey
	source *preparedSource
}

func (p *Player) preparationKey(t netease.Track) preparationKey {
	level := "exhigh"
	if p.Quality != nil {
		level = p.Quality()
	}
	order := ""
	if p.SourceOrder != nil {
		order = p.SourceOrder()
	}
	return preparationKey{ref: trackRef(t), id: t.ID, program: t.ProgramID, duration: t.Duration, name: t.Name, artists: t.ArtistNames(), quality: level, order: order, localOnly: p.localOnly,
		unlock: p.Unlock != nil && p.Unlock(), youtube: p.YouTube != nil && p.YouTube(), normalize: p.Normalize != nil && p.Normalize()}
}
func (p *Player) dropPreparation() {
	if slot := p.prepared; slot != nil {
		p.prepared = nil
		slot.source.abandon()
	}
}
func (p *Player) following() (netease.Track, bool) {
	if p.track == nil || p.repeat == RepeatOne || p.at < 0 || len(p.order) == 0 {
		return netease.Track{}, false
	}
	at := p.at + 1
	if at >= len(p.order) {
		if p.repeat != RepeatAll || p.feed != nil {
			return netease.Track{}, false
		}
		at = 0
	}
	return p.queue[p.order[at]], true
}

// RefreshPreparation rechecks the actual successor after settings/queue changes.
// The active song's normalization policy is deliberately left untouched.
func (p *Player) RefreshPreparation() {
	p.refreshPreparation(runtime.GOOS == "android")
}

func (p *Player) refreshPreparation(android bool) {
	t, ok := p.following()
	enabled := p.Normalize != nil && p.Normalize() || p.AutoMix != nil && p.AutoMix()
	// Android video providers need a complete audio file before decoding.
	// Prefetch independently of loudness or mixing, using the same single slot.
	if android && ok && t.ProgramID == 0 && !p.localOnly {
		biliEnabled := p.PlaybackEnabled == nil || p.PlaybackEnabled(sourcepkg.SourceBilibili)
		videoFallback := p.Unlock != nil && p.Unlock() &&
			(p.YouTube != nil && p.YouTube() || biliEnabled && p.PlaybackCredential != nil && p.PlaybackCredential(sourcepkg.SourceBilibili))
		enabled = enabled || biliEnabled && t.Ref.Source == sourcepkg.SourceBilibili || videoFallback
	}
	if !ok || !enabled || p.stream == nil {
		p.dropPreparation()
		return
	}
	key := p.preparationKey(t)
	if p.prepared != nil && p.prepared.key == key {
		return
	}
	p.dropPreparation()
	dl, _ := p.stream.source()
	// Snapshot all stream options on the main thread, rather than reading mutable
	// settings from a worker while the settings window changes them.
	src := p.prepareSource(t, key, dl)
	p.prepared = &nextPreparation{key, src}
	loudLog("preload queued track=%d quality=%s (after current download)", t.ID, key.quality)
}

func (p *Player) prepareSource(t netease.Track, key preparationKey, gate *download) *preparedSource {
	lookup := snapshotSourceLookup(p)
	lookup.order = func() string { return key.order }
	return newPreparedSource(gate, t.Duration, key.normalize, p.Loudness, func(ctx context.Context, report func(string)) (*netease.Stream, stream, error) {
		loudLog("opening track=%d quality=%s", t.ID, key.quality)
		return p.openForPlayback(ctx, t, key, lookup, report)
	})
}

// sourceForMix borrows the exact same prepared download as normal playback and
// loudness analysis. Background callers retain a failed slot instead of
// repeatedly reopening it; a manual selection explicitly retries in loadWith.
// Tests with no playing stream may prepare directly.
func (p *Player) sourceForMix(t netease.Track) *preparedSource {
	p.RefreshPreparation()
	key := p.preparationKey(t)
	if p.prepared == nil || p.prepared.key != key {
		p.dropPreparation()
		var gate *download
		if p.stream != nil {
			gate, _ = p.stream.source()
		}
		p.prepared = &nextPreparation{key, p.prepareSource(t, key, gate)}
	}
	src := p.prepared.source
	src.retain()
	return src
}

// loadBudget never waits on automatic transitions (except the first load in a
// process). A manual selection without a ready result gets at most three seconds.
func (p *Player) loadBudget(manual bool) time.Duration {
	first := !p.gainStarted
	p.gainStarted = true
	if manual || first {
		return 3 * time.Second
	}
	return 0
}

// gainContext cancels only this load and its calibration decision, not a source
// already leased by an outgoing transition.
func (p *Player) gainContext() context.Context {
	if p.loadCancel != nil {
		p.loadCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.loadCancel = cancel
	return ctx
}

// PlaybackSettingsChanged invalidates only future playback, never changes the
// fixed normalization already in effect on the audible song.
func (p *Player) PlaybackSettingsChanged() {
	p.dropPreparation()
	p.disarmMix()
	p.RefreshPreparation()
	p.HearAhead()
	p.armMix()
}
