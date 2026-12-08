package app

import (
	"testing"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// The app's kind helpers tell episodes apart from online songs and local files
// without callers reading ProgramID.
func TestTrackKindHelpers(t *testing.T) {
	tests := []struct {
		name      string
		track     *netease.Track
		kind      source.TrackKind
		episode   bool
		programID int64
		podcastID int64
	}{
		{"online song", &netease.Track{ID: 7}, source.TrackMusic, false, 0, 0},
		{"podcast episode", &netease.Track{ID: 13, ProgramID: 3, PodcastID: 5}, source.TrackPodcastEpisode, true, 3, 5},
		{"local file", &netease.Track{ID: -9}, source.TrackMusic, false, 0, 0},
		{"nil", nil, source.TrackMusic, false, 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := trackKindOf(tt.track); got != tt.kind {
				t.Errorf("trackKindOf() = %q, want %q", got, tt.kind)
			}
			if got := isEpisode(tt.track); got != tt.episode {
				t.Errorf("isEpisode() = %v, want %v", got, tt.episode)
			}
			if got := programIDOf(tt.track); got != tt.programID {
				t.Errorf("programIDOf() = %d, want %d", got, tt.programID)
			}
			if got := podcastIDOf(tt.track); got != tt.podcastID {
				t.Errorf("podcastIDOf() = %d, want %d", got, tt.podcastID)
			}
		})
	}
}
