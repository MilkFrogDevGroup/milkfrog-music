package app

import (
	"log"

	"milkfrog-music/internal/source"
	sourcebuiltin "milkfrog-music/internal/source/builtin"
)

// newActiveSourceRegistry builds the process-wide source registry from the
// saved settings, so the active source survives a restart. A choice that is
// no longer registered falls back to NetEase and says so; the caller installs
// the registry with source.SetDefaultRegistry.
func newActiveSourceRegistry(s *settings) (source.Registry, error) {
	known := source.NewRegistry()
	if err := sourcebuiltin.RegisterDefaultsInto(known); err != nil {
		return nil, err
	}
	id := source.SourceID(s.ActiveSource)
	switch {
	case id == "":
		id = source.DefaultActiveSource
	case !hasSourceID(known, id):
		log.Printf("source: saved active source %q is not registered; falling back to %q", id, source.DefaultActiveSource)
		id = source.DefaultActiveSource
	}
	cfg := source.NewActiveSourceConfig(id, func(next source.SourceID) error {
		previous := s.ActiveSource
		s.ActiveSource = string(next)
		if err := s.save(); err != nil {
			s.ActiveSource = previous
			return err
		}
		return nil
	})
	reg := source.NewRegistry(source.WithActiveSourceConfig(cfg))
	if err := sourcebuiltin.RegisterDefaultsInto(reg); err != nil {
		return nil, err
	}
	return reg, nil
}

func hasSourceID(reg source.Registry, id source.SourceID) bool {
	for _, info := range reg.List() {
		if info.ID == id {
			return true
		}
	}
	return false
}
