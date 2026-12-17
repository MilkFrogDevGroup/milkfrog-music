// Package builtin registers the sources that ship with the app.
//
// It lives beside internal/source rather than inside it because the NetEase
// adapter imports internal/source; putting the factory here keeps that
// dependency one-way.
package builtin

import (
	"milkfrog-music/internal/source"
	"milkfrog-music/internal/source/bilibili"
	"milkfrog-music/internal/source/local"
	netease "milkfrog-music/internal/source/netease"
	"milkfrog-music/internal/source/qqmusic"
)

// RegisterDefaults registers every built-in source into the process-wide
// registry. It is idempotent, so a test that runs the startup path twice does
// not fail on the second registration.
func RegisterDefaults() error {
	return RegisterDefaultsInto(source.DefaultRegistry())
}

// RegisterDefaultsInto registers every built-in source into r.
func RegisterDefaultsInto(r source.Registry) error {
	if r == nil {
		r = source.DefaultRegistry()
	}
	registered := make(map[source.SourceID]bool)
	for _, info := range r.List() {
		registered[info.ID] = true
	}
	for _, factory := range []source.SourceFactory{netease.NewFactory(), local.NewFactory(""), qqmusic.Factory{}, bilibili.Factory{}} {
		info := factory.Info()
		if registered[info.ID] {
			continue
		}
		if err := r.Register(factory); err != nil {
			return err
		}
	}
	return nil
}
