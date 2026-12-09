package netease

import (
	"net/url"
	"strconv"
	"strings"
	"time"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

var supportedQualities = []source.Quality{
	source.QualityLow,
	source.QualityMedium,
	source.QualityHigh,
	source.QualityLossless,
	source.QualityHiRes,
}

// levelForQuality is the only place the app's quality enum becomes NetEase's
// wire level.
func levelForQuality(q source.Quality) string {
	switch q {
	case source.QualityLow:
		return "standard"
	case source.QualityMedium:
		return "higher"
	case source.QualityHigh:
		return "exhigh"
	case source.QualityLossless:
		return "lossless"
	case source.QualityHiRes:
		return "hires"
	default:
		return "standard"
	}
}

func qualityFromLevel(level string) source.Quality {
	switch strings.ToLower(level) {
	case "standard":
		return source.QualityLow
	case "higher":
		return source.QualityMedium
	case "exhigh":
		return source.QualityHigh
	case "lossless":
		return source.QualityLossless
	case "hires":
		return source.QualityHiRes
	default:
		return source.QualityUnknown
	}
}

// qualityFromBitrate reads the best bit rate a listener is allowed to play
// from NetEase's privilege.pl. It is only used for Availability.MaxQuality;
// the actual stream quality comes from Stream.Level.
func qualityFromBitrate(bitrate int) source.Quality {
	switch {
	case bitrate <= 0:
		return source.QualityUnknown
	case bitrate < 160_000:
		return source.QualityLow
	case bitrate < 256_000:
		return source.QualityMedium
	case bitrate < 500_000:
		return source.QualityHigh
	case bitrate < 1_500_000:
		return source.QualityLossless
	default:
		return source.QualityHiRes
	}
}

func qualityBitrate(q source.Quality) int {
	switch q {
	case source.QualityLow:
		return 128_000
	case source.QualityMedium:
		return 192_000
	case source.QualityHigh:
		return 320_000
	default:
		// NetEase does not report a lossless bit rate in the stream answer;
		// leave it unknown rather than invent one from the level name.
		return 0
	}
}

// qualityCandidates is the degradation chain: the requested quality followed
// by every lower one. With fallback disabled it is exactly one attempt, so a
// lower stream is never accepted silently.
func qualityCandidates(requested source.Quality, fallback bool) []source.Quality {
	if requested <= source.QualityUnknown || requested > source.QualityHiRes {
		requested = source.QualityLow
	}
	if !fallback {
		return []source.Quality{requested}
	}
	out := make([]source.Quality, 0, int(requested))
	for q := requested; q >= source.QualityLow; q-- {
		out = append(out, q)
	}
	return out
}

// streamInfoFrom maps a NetEase stream to the unified stream. The boolean is
// false when the response is below the requested quality and fallback is off.
func streamInfoFrom(ref source.Ref, st *ncm.Stream, requested source.Quality, fallback bool) (*source.StreamInfo, bool) {
	if st == nil {
		return nil, false
	}
	actual := qualityFromLevel(st.Level)
	if actual == source.QualityUnknown {
		actual = requested
	}
	if !fallback && actual < requested {
		return nil, false
	}
	return &source.StreamInfo{
		Track:     ref,
		Source:    source.SourceNetEase,
		Delivery:  source.DeliveryURL,
		URL:       st.URL,
		Format:    audioFormat(st.Type),
		Quality:   actual,
		Bitrate:   qualityBitrate(actual),
		Gain:      st.Gain,
		Peak:      st.Peak,
		Size:      st.Size,
		ExpiresAt: streamExpiresAt(st.URL),
		Seekable:  true,
	}, true
}

// streamExpiresAt reads a signed-URL lifetime when the CDN puts one in the
// query. NetEase's usual links carry none, which stays the zero time and
// means the source does not know; when it is there, the cache and the memo
// renew before it lapses instead of handing playback a dead link.
func streamExpiresAt(raw string) time.Time {
	u, err := url.Parse(raw)
	if err != nil {
		return time.Time{}
	}
	q := u.Query()
	for _, key := range []string{"expires", "Expires", "expire", "Expire", "x-expires", "X-Expires"} {
		value := q.Get(key)
		if value == "" {
			continue
		}
		seconds, err := strconv.ParseInt(value, 10, 64)
		if err != nil || seconds <= 0 {
			continue
		}
		if seconds > 1e12 {
			seconds /= 1000
		}
		return time.Unix(seconds, 0)
	}
	return time.Time{}
}

func audioFormat(kind string) source.AudioFormat {
	switch strings.ToLower(kind) {
	case "mp3":
		return source.FormatMP3
	case "aac":
		return source.FormatAAC
	case "m4a":
		return source.FormatM4A
	case "flac":
		return source.FormatFLAC
	case "wav":
		return source.FormatWAV
	case "ogg":
		return source.FormatOGG
	case "opus":
		return source.FormatOpus
	default:
		return source.AudioFormat(strings.ToLower(kind))
	}
}
