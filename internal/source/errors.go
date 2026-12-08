package source

import (
	"context"
	"errors"
	"net"
)

// UnavailableKind is the finer reason behind CodeUnavailable. CodeUnavailable
// stays the coarse class every caller already handles; a caller that wants to
// tell no copyright from a region block reads this instead of a string.
type UnavailableKind string

const (
	UnavailableNoCopyright      UnavailableKind = "no_copyright"
	UnavailableRegionRestricted UnavailableKind = "region_restricted"
	UnavailableNeedsPayment     UnavailableKind = "needs_payment"
	UnavailableTakenDown        UnavailableKind = "taken_down"
	UnavailableOther            UnavailableKind = "other"
)

// ErrNoPlayableSource says every source playback could ask answered that it
// cannot play this track. It is the only signal that lets the queue skip the
// song; a failed connection or a rate limit never wraps it.
var ErrNoPlayableSource = errors.New("source: no source can play this track")

// StreamVerdict is the one answer playback needs about a failed stream
// lookup. The zero value means "do nothing yet".
type StreamVerdict struct {
	// Permanent says the track itself cannot play from the source that
	// answered, rather than the request having failed.
	Permanent bool
	// Retry says waiting and asking the same source again may work.
	Retry bool
	// ChangeSource says another source may have the track. A permanent track
	// failure or an unsupported source sets it; a network error, timeout or
	// rate limit never does.
	ChangeSource bool
	// Skip says every enabled source was tried and none can play the track.
	Skip bool
	// Kind is the finer reason when the source named one.
	Kind UnavailableKind
}

// ClassifyStreamError turns any lookup failure into the single decision
// playback uses. A connection failure must never send the listener through
// the queue, so only ErrNoPlayableSource sets Skip.
func ClassifyStreamError(err error) StreamVerdict {
	if err == nil {
		return StreamVerdict{}
	}
	var se *SourceError
	errors.As(err, &se)
	kind := UnavailableKind("")
	if se != nil {
		kind = se.UnavailableKind
	}
	if errors.Is(err, ErrNoPlayableSource) {
		return StreamVerdict{Permanent: true, Skip: true, Kind: kind}
	}
	if errors.Is(err, context.Canceled) {
		return StreamVerdict{}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return StreamVerdict{Retry: true}
	}
	if se != nil {
		switch se.Code {
		case CodeUnavailable:
			if se.Retryable {
				return StreamVerdict{Retry: true, Kind: kind}
			}
			return StreamVerdict{Permanent: true, ChangeSource: true, Kind: kind}
		case CodeNotFound:
			return StreamVerdict{Permanent: true, ChangeSource: true}
		case CodeUnsupported:
			return StreamVerdict{ChangeSource: true}
		case CodeRateLimited, CodeTemporary, CodeDecode, CodeInternal:
			return StreamVerdict{Retry: true}
		}
		return StreamVerdict{}
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return StreamVerdict{Retry: true}
	}
	// An unrecognised failure is not evidence that the song is unplayable.
	return StreamVerdict{Retry: true}
}
