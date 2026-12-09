package netease

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	ncm "milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

// Without a session the reporter says so explicitly instead of dropping the
// report or pretending it was sent.
func TestReportPlaybackRequiresSession(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("report was sent without a session")
		return nil, nil
	})
	err := s.Reporter().ReportPlayback(context.Background(), source.PlaybackReport{
		Track:  source.Ref{Source: source.SourceNetEase, ID: "42"},
		Played: 3 * time.Minute,
	})
	var se *source.SourceError
	if !errors.As(err, &se) || se.Code != source.CodeUnauthorized {
		t.Fatalf("error = %v, want unauthorized", err)
	}
}

// A signed-in report reaches the old package with the track, played time and
// completion flag, and its refusal keeps the unified error kind.
func TestReportPlaybackMapsUpstreamErrors(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		return nil, errors.New("not used")
	})
	s.client.session = func() string { return "MUSIC_U=session" }
	var gotID int64
	var gotPlayed time.Duration
	var gotCompleted bool
	s.reportPlay = func(_ context.Context, id int64, played time.Duration, completed bool) error {
		gotID, gotPlayed, gotCompleted = id, played, completed
		return nil
	}

	report := source.PlaybackReport{
		Track:     source.Ref{Source: source.SourceNetEase, ID: "42"},
		Played:    181 * time.Second,
		Completed: true,
	}
	if err := s.Reporter().ReportPlayback(context.Background(), report); err != nil {
		t.Fatal(err)
	}
	if gotID != 42 || gotPlayed != 181*time.Second || !gotCompleted {
		t.Fatalf("report = (%d, %v, %t)", gotID, gotPlayed, gotCompleted)
	}

	for _, tc := range []struct {
		name string
		err  error
		code source.ErrorCode
	}{
		{"signed out", &ncm.ReportStatusError{Code: 301}, source.CodeUnauthorized},
		{"forbidden", &ncm.ReportStatusError{Code: 403}, source.CodeForbidden},
		{"rate limited", &ncm.ReportStatusError{Code: -460}, source.CodeRateLimited},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s.reportPlay = func(context.Context, int64, time.Duration, bool) error { return tc.err }
			err := s.Reporter().ReportPlayback(context.Background(), report)
			var se *source.SourceError
			if !errors.As(err, &se) || se.Code != tc.code {
				t.Fatalf("error = %v, want %s", err, tc.code)
			}
		})
	}
}

// A report for another source's track is a configuration error, not a NetEase
// scrobble.
func TestReportPlaybackRejectsOtherSources(t *testing.T) {
	s := newFakeSource(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("report was sent for another source")
		return nil, nil
	})
	s.client.session = func() string { return "MUSIC_U=session" }
	err := s.Reporter().ReportPlayback(context.Background(), source.PlaybackReport{
		Track: source.Ref{Source: source.SourceLocal, ID: "42"},
	})
	var se *source.SourceError
	if !errors.As(err, &se) || se.Code != source.CodeUnsupported {
		t.Fatalf("error = %v, want unsupported", err)
	}
}
