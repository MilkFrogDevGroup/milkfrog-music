package app

import (
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
	neteasesource "milkfrog-music/internal/source/netease"
)

// The app still carries NetEase's compatibility model (netease.Track) in its
// queue, likes, comments and podcast pages. These helpers are the only
// production readers of ProgramID: business code asks for the semantics
// instead of the field.
//
// trackKindOf maps the compatibility model to the unified track kind.
func trackKindOf(tr *netease.Track) source.TrackKind {
	if tr != nil && tr.ProgramID != 0 {
		return source.TrackPodcastEpisode
	}
	return source.TrackMusic
}

// availabilityOf maps the compatibility track to the unified availability.
// It is the only app bridge to NetEase's fee/privilege fields.
func availabilityOf(tr *netease.Track) source.Availability {
	if tr == nil {
		return source.Availability{}
	}
	return neteasesource.AvailabilityFromLegacy(*tr)
}

// isEpisode reports whether tr is a podcast episode rather than a song.
func isEpisode(tr *netease.Track) bool {
	return trackKindOf(tr) == source.TrackPodcastEpisode
}

// programIDOf returns the NetEase id that identifies an episode, or 0 for a
// song and a local file. It is for the NetEase-only likes and captions still
// keyed by that id.
func programIDOf(tr *netease.Track) int64 {
	if tr == nil {
		return 0
	}
	return tr.ProgramID
}

// podcastIDOf returns the NetEase podcast an episode belongs to, or 0.
func podcastIDOf(tr *netease.Track) int64 {
	if tr == nil {
		return 0
	}
	return tr.PodcastID
}
