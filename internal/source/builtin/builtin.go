// Package builtin registers the sources that ship with the app.
//
// It lives beside internal/source rather than inside it because the NetEase
// adapter imports internal/source; putting the factory here keeps that
// dependency one-way.
package builtin

import (
	"milkfrog-music/internal/source"
	netease "milkfrog-music/internal/source/netease"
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
	for _, info := range r.List() {
		if info.ID == source.SourceNetEase {
			return nil
		}
	}
	return r.Register(netease.NewFactory())
}
