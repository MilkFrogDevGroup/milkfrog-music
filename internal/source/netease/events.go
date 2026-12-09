package netease

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// GetArtistEvents returns a page of an account's posts, newest first unless
// the request carries a before-time cursor. It uses the signed-in catalogue
// client so the answer reflects the listener's session.
func (s *Source) GetArtistEvents(ctx context.Context, req source.ArtistEventsRequest) (source.EventPage, error) {
	const op = "GetArtistEvents"
	if err := ctx.Err(); err != nil {
		return source.EventPage{}, mapError(op, err)
	}
	id, err := trackID(req.Account, op)
	if err != nil {
		return source.EventPage{}, err
	}
	limit := req.Page.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 1000 {
		limit = 1000
	}
	before := int64(-1)
	if req.Page.Cursor != "" {
		before, err = strconv.ParseInt(req.Page.Cursor, 10, 64)
		if err != nil {
			return source.EventPage{}, sourceErr(op, source.CodeConfig, false, fmt.Errorf("event cursor %q is not a Unix millisecond time", req.Page.Cursor))
		}
	}
	var res struct {
		Events []struct {
			ncm.Event
			JSON string `json:"json"`
		} `json:"events"`
		LastTime int64 `json:"lasttime"`
		More     bool  `json:"more"`
	}
	q := url.Values{
		"time":      {strconv.FormatInt(before, 10)},
		"limit":     {strconv.Itoa(limit)},
		"getcounts": {"true"},
		"total":     {"false"},
	}
	if err := s.client.get(ctx, "/api/event/get/"+strconv.FormatInt(id, 10), q, &res); err != nil {
		return source.EventPage{}, mapError(op, err)
	}
	events := make([]source.Event, 0, len(res.Events))
	for _, event := range res.Events {
		event.Content = ncm.DecodeEventContent(event.JSON)
		events = append(events, mapEvent(event.Event))
	}
	return source.EventPage{
		Items: events,
		Page: source.PageInfo{
			Limit:      limit,
			Total:      -1,
			NextCursor: strconv.FormatInt(res.LastTime, 10),
			HasMore:    res.More,
		},
	}, nil
}
