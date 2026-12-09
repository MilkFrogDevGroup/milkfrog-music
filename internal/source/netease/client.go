package netease

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// apiBase is the public web API host. The adapter uses it for catalogue
// reads; stream URLs and lyrics go through internal/netease, which owns the
// desktop client's encryption and session.
const apiBase = "https://music.163.com"

const userAgent = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Safari/605.1.15"

type apiClient struct {
	baseURL string
	http    *http.Client
	// session returns the Cookie header of the restored NetEase session, or
	// "" when signed out. It is a snapshot, so one request cannot change
	// another request's identity.
	session func() string
}

func newAPIClient(baseURL string, hc *http.Client) *apiClient {
	if hc == nil {
		hc = &http.Client{Timeout: 20 * time.Second}
	}
	return &apiClient{baseURL: strings.TrimRight(baseURL, "/"), http: hc}
}

func (c *apiClient) get(ctx context.Context, path string, query url.Values, out any) error {
	u := c.baseURL + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	return c.do(req, path, out)
}

func (c *apiClient) post(ctx context.Context, path string, form url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.do(req, path, out)
}

func (c *apiClient) do(req *http.Request, path string, out any) error {
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Referer", c.baseURL+"/")
	if c.session != nil {
		if cookie := c.session(); cookie != "" {
			req.Header.Set("Cookie", cookie)
		}
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusOK {
		return &httpStatusError{Path: path, Status: res.StatusCode}
	}
	var envelope apiEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return &decodeError{Path: path, Err: err}
	}
	if envelope.Code != 0 && envelope.Code != http.StatusOK {
		message := envelope.Message
		if message == "" {
			message = envelope.Msg
		}
		return &apiCodeError{Path: path, Code: envelope.Code, Message: message}
	}
	if err := json.Unmarshal(body, out); err != nil {
		return &decodeError{Path: path, Err: err}
	}
	return nil
}

type apiEnvelope struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Msg     string `json:"msg"`
}
