package netease

import (
	"context"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// Next returns the personal FM's next songs. The FM is account-scoped, so a
// missing session is reported as unauthorized instead of an empty page.
//
// Heart radio is left unsupported: its request needs the liked-songs
// playlist id, which RadioRequest does not carry.
func (s *Source) Next(ctx context.Context, req source.RadioRequest) (source.TrackPage, error) {
	const op = "Next"
	if err := ctx.Err(); err != nil {
		return source.TrackPage{}, mapError(op, err)
	}
	if !s.signedIn() {
		return source.TrackPage{}, noSessionErr(op)
	}
	switch req.Kind {
	case "", source.RadioPersonal:
		if s.personalFM == nil {
			return source.TrackPage{}, unsupportedErr(op, "personal FM")
		}
		tracks, err := s.personalFM(ctx, ncm.FMDefault)
		if err != nil {
			return source.TrackPage{}, mapError(op, err)
		}
		if req.Count > 0 && len(tracks) > req.Count {
			tracks = tracks[:req.Count]
		}
		items := mapTracks(tracks)
		return source.TrackPage{
			Items: items,
			Page:  source.PageInfo{Limit: len(items), Total: -1, HasMore: len(items) > 0},
		}, nil
	case source.RadioHeart:
		return source.TrackPage{}, unsupportedErr(op, "heart radio")
	default:
		return source.TrackPage{}, unsupportedErr(op, "radio kind "+string(req.Kind))
	}
}

// Trash removes a song from the personal FM's recommendations.
func (s *Source) Trash(ctx context.Context, track source.Ref) error {
	const op = "Trash"
	if err := ctx.Err(); err != nil {
		return mapError(op, err)
	}
	if !s.signedIn() {
		return noSessionErr(op)
	}
	id, err := trackID(track, op)
	if err != nil {
		return err
	}
	if s.fmTrash == nil {
		return unsupportedErr(op, "FM trash")
	}
	return mapError(op, s.fmTrash(ctx, id))
}

var _ source.RadioService = (*Source)(nil)
