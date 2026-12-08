package player

import (
	"slices"
	"strings"

	sourcepkg "milkfrog-music/internal/source"
)

// levelForQuality maps the app's unified quality intent onto the level names
// NetEase accepts. It is the one place the two vocabularies meet.
func levelForQuality(q sourcepkg.Quality) string {
	switch q {
	case sourcepkg.QualityLow:
		return "standard"
	case sourcepkg.QualityMedium:
		return "higher"
	case sourcepkg.QualityHigh:
		return "exhigh"
	case sourcepkg.QualityLossless:
		return "lossless"
	case sourcepkg.QualityHiRes:
		return "hires"
	default:
		return ""
	}
}

// qualityForLevel maps a NetEase level back to the unified quality. An
// unknown level stays unknown rather than being guessed.
func qualityForLevel(level string) sourcepkg.Quality {
	switch level {
	case "standard":
		return sourcepkg.QualityLow
	case "higher":
		return sourcepkg.QualityMedium
	case "exhigh":
		return sourcepkg.QualityHigh
	case "lossless":
		return sourcepkg.QualityLossless
	case "hires":
		return sourcepkg.QualityHiRes
	default:
		return sourcepkg.QualityUnknown
	}
}

// qualityForStreamLevel prefers the level the source actually served. If it
// is unknown, the requested quality remains the best available answer.
func qualityForStreamLevel(level string, requested sourcepkg.Quality) sourcepkg.Quality {
	if q := qualityForLevel(level); q != sourcepkg.QualityUnknown {
		return q
	}
	return requested
}

// qualityFallbackChain is the single quality degradation policy: ask for the
// requested quality, then each lower one, down to QualityLow. A source that
// negotiates server-side (NetEase) accepts a lower level in one request; an
// adapter that cannot must walk this list. No caller writes its own chain.
func qualityFallbackChain(q sourcepkg.Quality, allow bool) []sourcepkg.Quality {
	if q < sourcepkg.QualityLow || q > sourcepkg.QualityHiRes {
		return nil
	}
	if !allow {
		return []sourcepkg.Quality{q}
	}
	chain := make([]sourcepkg.Quality, 0, int(q-sourcepkg.QualityLow)+1)
	for level := q; level >= sourcepkg.QualityLow; level-- {
		chain = append(chain, level)
	}
	return chain
}

// negotiatedQuality checks a source's answer against the one fallback policy.
// A better quality is always acceptable; a lower one only when it appears in
// the chain. NetEase negotiates inside one request, while an adapter that
// cannot must issue qualityFallbackChain's requests in order.
func negotiatedQuality(requested, served sourcepkg.Quality, allow bool) (sourcepkg.Quality, bool) {
	if requested < sourcepkg.QualityLow || requested > sourcepkg.QualityHiRes ||
		served < sourcepkg.QualityLow || served > sourcepkg.QualityHiRes {
		return served, true
	}
	if served >= requested {
		return served, true
	}
	if slices.Contains(qualityFallbackChain(requested, allow), served) {
		return served, true
	}
	return served, false
}

// qualitiesAtLeast are the cache candidates for a requested quality: the
// cache may hold a better version than the listener asked for. This replaces
// the old netease.Levels slice at the one call site that consumed it.
func qualitiesAtLeast(q sourcepkg.Quality) []sourcepkg.Quality {
	if q < sourcepkg.QualityLow || q > sourcepkg.QualityHiRes {
		return []sourcepkg.Quality{
			sourcepkg.QualityLow, sourcepkg.QualityMedium, sourcepkg.QualityHigh,
			sourcepkg.QualityLossless, sourcepkg.QualityHiRes,
		}
	}
	levels := make([]sourcepkg.Quality, 0, int(sourcepkg.QualityHiRes-q)+1)
	for level := q; level <= sourcepkg.QualityHiRes; level++ {
		levels = append(levels, level)
	}
	return levels
}

// formatForType maps the legacy stream type onto a unified audio format.
func formatForType(typ string) sourcepkg.AudioFormat {
	switch strings.ToLower(typ) {
	case "mp3":
		return sourcepkg.FormatMP3
	case "flac":
		return sourcepkg.FormatFLAC
	case "m4a":
		return sourcepkg.FormatM4A
	case "aac":
		return sourcepkg.FormatAAC
	case "wav":
		return sourcepkg.FormatWAV
	case "ogg":
		return sourcepkg.FormatOGG
	case "opus":
		return sourcepkg.FormatOpus
	default:
		return ""
	}
}

// legacyType projects a unified format back onto the legacy Stream.Type. The
// player's decoder treats M4A and AAC as the same container.
func legacyType(format sourcepkg.AudioFormat) string {
	switch format {
	case sourcepkg.FormatMP3, sourcepkg.FormatFLAC, sourcepkg.FormatM4A:
		return string(format)
	case sourcepkg.FormatAAC:
		return "m4a"
	case sourcepkg.FormatWAV, sourcepkg.FormatOGG, sourcepkg.FormatOpus:
		return string(format)
	default:
		return ""
	}
}

// cacheFormat keeps the old cache's default: a stream that did not name its
// type was kept as an MP3. Unknown modern formats remain unknown.
func cacheFormat(typ string) sourcepkg.AudioFormat {
	if format := formatForType(typ); format != "" {
		return format
	}
	if typ == "" {
		return sourcepkg.FormatMP3
	}
	return sourcepkg.AudioFormat(strings.ToLower(typ))
}
