package netease

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// A refused eapi call answers HTML, which used to surface as a decoder error
// with nothing to place it: the error names the path and the status.
func TestEapiBodyErrNamesPath(t *testing.T) {
	const path = "/api/song/enhance/player/url/v1"
	for _, tc := range []struct {
		status  int
		body    string
		wantErr bool
	}{
		{http.StatusBadGateway, "<html><body>502 Bad Gateway</body></html>", true},
		{http.StatusForbidden, "<html>forbidden</html>", true},
		{http.StatusOK, "<html>not json at all</html>", false},
	} {
		rec := httptest.NewRecorder()
		rec.WriteHeader(tc.status)
		rec.WriteString(tc.body)
		body, err := eapiBody(path, rec.Result())
		if !tc.wantErr {
			if err != nil || string(body) != tc.body {
				t.Errorf("%d: %q %v", tc.status, body, err)
			}
			continue
		}
		if err == nil {
			t.Fatalf("%d: no error", tc.status)
		}
		msg := err.Error()
		if !strings.Contains(msg, path) || !strings.Contains(msg, strconv.Itoa(tc.status)) {
			t.Errorf("%d: %v", tc.status, err)
		}
	}
}
