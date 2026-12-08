package player

import (
	"milkfrog-music/internal/netease"
	sourcepkg "milkfrog-music/internal/source"
)

// infoFromLegacy gives tests the adapter's StreamInfo without spelling out
// every field; production never converts back from a legacy stream.
func infoFromLegacy(st *netease.Stream) *sourcepkg.StreamInfo {
	if st == nil {
		return nil
	}
	delivery := sourcepkg.DeliveryURL
	if st.Path != "" {
		delivery = sourcepkg.DeliveryLocalFile
	}
	return &sourcepkg.StreamInfo{
		Source:    sourcepkg.SourceNetEase,
		Delivery:  delivery,
		URL:       st.URL,
		LocalPath: st.Path,
		Format:    formatForType(st.Type),
		Quality:   qualityForLevel(st.Level),
		Size:      st.Size,
		Gain:      st.Gain,
		Peak:      st.Peak,
		Seekable:  true,
	}
}
