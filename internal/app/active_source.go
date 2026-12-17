package app

import (
	"errors"
	"log"

	"milkfrog-music/internal/source"
	sourcebuiltin "milkfrog-music/internal/source/builtin"
)

// newActiveSourceRegistry builds the process-wide source registry from the
// saved settings, so the source order, enabled set and active source survive a
// restart. A new source is enabled at the end; an active source that is gone
// or disabled falls back to the first enabled source. The caller installs the
// registry with source.SetDefaultRegistry.
func newActiveSourceRegistry(s *settings) (source.Registry, error) {
	known := source.NewRegistry(source.WithSourcePreferences(
		source.NewSourcePreferences(sourcePreferencesFromSettings(s.Sources), nil)))
	if err := sourcebuiltin.RegisterDefaultsInto(known); err != nil {
		return nil, err
	}

	for _, lib := range s.Private {
		if lib.ID.Private() {
			if err := known.Register(lib); err != nil {
				return nil, err
			}
		}
	}
	all := known.OrderedSources()
	// A customized playback order predates the single list. Keep it, including
	// the positions of the stream-only providers, when ordering catalogues.
	ordered := musicSourceOrder(all, s.SourceOrder)
	all = all[:0]
	for _, info := range ordered {
		if !streamOnly(info.ID) {
			all = append(all, info)
		}
	}
	if len(all) == 0 {
		return nil, errors.New("source: no sources registered")
	}
	enabled := make(map[source.SourceID]bool, len(all))
	for _, info := range known.EnabledSources() {
		enabled[info.ID] = true
	}
	legacyOff := s.BilibiliOff
	if legacyOff {
		delete(enabled, source.SourceBilibili)
	}
	// A settings file that turned every source off would leave the app with no
	// catalog, so keep the first one on.
	if len(enabled) == 0 {
		enabled[all[0].ID] = true
	}
	normalized := make([]sourceSetting, 0, len(all))
	for _, info := range all {
		normalized = append(normalized, sourceSetting{ID: string(info.ID), Enabled: enabled[info.ID]})
	}
	if legacyOff || !sameSourceSettings(s.Sources, normalized) {
		s.BilibiliOff = false
		previous := s.Sources
		s.Sources = normalized
		if err := s.save(); err != nil {
			s.Sources = previous
			s.BilibiliOff = legacyOff
			log.Printf("source: could not save source order: %v", err)
		}
	}

	id := normalizeActiveSource(s, all, enabled)
	if s.ActiveSource != string(id) {
		previous := s.ActiveSource
		s.ActiveSource = string(id)
		if err := s.save(); err != nil {
			s.ActiveSource = previous
			log.Printf("source: could not save active source: %v", err)
		}
	}

	prefs := source.NewSourcePreferences(sourcePreferencesFromSettings(normalized), func(items []source.SourcePreference) error {
		previous := s.Sources
		s.Sources = sourceSettingsFromPreferences(items)
		if err := s.save(); err != nil {
			s.Sources = previous
			return err
		}
		return nil
	})
	cfg := source.NewActiveSourceConfig(id, func(next source.SourceID) error {
		previous := s.ActiveSource
		s.ActiveSource = string(next)
		if err := s.save(); err != nil {
			s.ActiveSource = previous
			return err
		}
		return nil
	})
	reg := source.NewRegistry(source.WithActiveSourceConfig(cfg), source.WithSourcePreferences(prefs))
	if err := sourcebuiltin.RegisterDefaultsInto(reg); err != nil {
		return nil, err
	}
	for _, lib := range s.Private {
		if lib.ID.Private() {
			if err := reg.Register(lib); err != nil {
				return nil, err
			}
		}
	}
	return reg, nil
}

func normalizeActiveSource(s *settings, all []source.SourceInfo, enabled map[source.SourceID]bool) source.SourceID {
	saved := source.SourceID(s.ActiveSource)
	id := saved
	if id == "" {
		id = source.DefaultActiveSource
	}
	registered := false
	for _, info := range all {
		if info.ID == id {
			registered = true
			break
		}
	}
	if !registered {
		fallback := firstEnabledSource(all, enabled)
		log.Printf("source: saved active source %q is not registered; falling back to %q", id, fallback)
		return fallback
	}
	if !enabled[id] {
		fallback := firstEnabledSource(all, enabled)
		if saved == "" {
			log.Printf("source: default source %q is disabled; falling back to %q", id, fallback)
		} else {
			log.Printf("source: saved active source %q is disabled; falling back to %q", id, fallback)
		}
		return fallback
	}
	return id
}

func firstEnabledSource(all []source.SourceInfo, enabled map[source.SourceID]bool) source.SourceID {
	for _, info := range all {
		if enabled[info.ID] {
			return info.ID
		}
	}
	return source.DefaultActiveSource
}

func sourcePreferencesFromSettings(in []sourceSetting) []source.SourcePreference {
	out := make([]source.SourcePreference, len(in))
	for i, item := range in {
		out[i] = source.SourcePreference{ID: source.SourceID(item.ID), Enabled: item.Enabled}
	}
	return out
}

func sourceSettingsFromPreferences(in []source.SourcePreference) []sourceSetting {
	out := make([]sourceSetting, len(in))
	for i, item := range in {
		out[i] = sourceSetting{ID: string(item.ID), Enabled: item.Enabled}
	}
	return out
}

func sameSourceSettings(a, b []sourceSetting) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
