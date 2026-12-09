package netease

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func decodeFixture[T any](t *testing.T, name string) T {
	t.Helper()
	var out T
	decodeFixtureInto(t, name, &out)
	return out
}

func decodeFixtureInto(t *testing.T, name string, out any) {
	t.Helper()
	if err := json.Unmarshal(readFixture(t, name), out); err != nil {
		t.Fatalf("decode %s: %v", name, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func mockHTTP(t *testing.T, f roundTripFunc) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = f
	t.Cleanup(func() { http.DefaultTransport = old })
}

func jsonResponse(status int, body []byte) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(string(body))),
	}
}

func newFakeSource(t *testing.T, f roundTripFunc) *Source {
	t.Helper()
	return newSource("http://netease.test", &http.Client{Transport: f})
}
