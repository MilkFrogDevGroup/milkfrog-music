package netease

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// ReportStatusError is a play report NetEase refused with a body code. Code
// 301 means the session is missing or expired; 403 means the account may not
// report that track. Keeping the code lets the adapter return an explicit
// error kind instead of dropping the failure.
type ReportStatusError struct {
	Code    int
	Message string
}

func (e *ReportStatusError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("netease: play report: code %d %s", e.Code, e.Message)
	}
	return fmt.Sprintf("netease: play report: code %d", e.Code)
}

// ReportPlayContext tells NetEase that the listener played track id for
// played, and whether it finished. NetEase's scrobble endpoint needs the
// signed-in session; without one it answers 301, which the adapter maps to
// CodeUnauthorized.
func ReportPlayContext(ctx context.Context, id int64, played time.Duration, completed bool) error {
	if id <= 0 {
		return fmt.Errorf("netease: play report: invalid track id %d", id)
	}
	logs, err := json.Marshal([]map[string]any{playReportLog(id, played, completed)})
	if err != nil {
		return fmt.Errorf("netease: play report: %w", err)
	}
	data := map[string]any{"logs": string(logs)}
	body, err := weapiPostContext(ctx, "/weapi/feedback/weblog", data)
	if err != nil {
		return err
	}
	var res apiError
	if err := json.Unmarshal(body, &res); err != nil {
		return fmt.Errorf("netease: play report: %w", err)
	}
	if res.Code != 200 {
		msg := res.Message
		if msg == "" {
			msg = res.Msg
		}
		return &ReportStatusError{Code: res.Code, Message: msg}
	}
	return nil
}

// playReportLog is the one log entry the scrobble endpoint expects. time is
// whole seconds, as NetEase ignores fractional durations.
func playReportLog(id int64, played time.Duration, completed bool) map[string]any {
	seconds := int64(played / time.Second)
	if seconds < 0 {
		seconds = 0
	}
	end := ""
	if completed {
		end = "playend"
	}
	return map[string]any{
		"action": "play",
		"json": map[string]any{
			"download": 0,
			"end":      end,
			"id":       id,
			"sourceId": "",
			"time":     seconds,
			"type":     "song",
			"wifi":     0,
		},
	}
}
