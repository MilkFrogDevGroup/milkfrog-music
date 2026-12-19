//go:build android || ios

package app

import "github.com/egoist/mygo/ui"

// Mobile builds leave the stems pages, downloader and player mix out. These
// empty pieces keep the shared views compiling without pulling any of it in.
type stemsState struct{ err string }

func (a *app) stemsAvailable() bool                          { return false }
func (a *app) stemsGPUReady() bool                           { return false }
func (a *app) stemsPane(*ui.Context, *catalogTrack, float32) {}
func (a *app) stemsSync()                                    {}
func (a *app) cancelStems()                                  {}
func (a *app) dropStems()                                    {}
func clearStaleStemsTemps()                                  {}
