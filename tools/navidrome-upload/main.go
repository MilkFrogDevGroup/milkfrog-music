//go:build linux

// Optional same-origin import endpoint for a Navidrome server. Mount only the
// dedicated import directory writable; use Navidrome's own account checks.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const maxBytes = 256 << 20
const folder = "/imports"

var slots = make(chan struct{}, 2)
var authClient = &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func authorized(r *http.Request) bool {
	raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "MilkFrog ")
	if !ok || len(raw) > 4096 {
		return false
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil {
		return false
	}
	fields, e := url.ParseQuery(string(b))
	if e != nil {
		return false
	}
	q := url.Values{"c": {"MilkFrog"}, "v": {"1.13.0"}, "f": {"json"}}
	user := fields.Get("u")
	op := "ping"
	if key := fields.Get("apiKey"); key != "" {
		op = "tokenInfo"
		q.Set("apiKey", key)
	} else {
		if user == "" || len(fields.Get("s")) != 24 || len(fields.Get("t")) != 32 {
			return false
		}
		q.Set("u", user)
		q.Set("s", fields.Get("s"))
		q.Set("t", fields.Get("t"))
	}
	req, e := http.NewRequestWithContext(r.Context(), "POST", os.Getenv("NAVIDROME_REST")+"/"+op+".view", strings.NewReader(q.Encode()))
	if e != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, e := authClient.Do(req)
	if e != nil {
		return false
	}
	defer resp.Body.Close()
	var env struct {
		Response struct {
			Status    string
			TokenInfo struct{ Username string }
		} `json:"subsonic-response"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&env) != nil || env.Response.Status != "ok" {
		return false
	}
	if op == "tokenInfo" {
		user = env.Response.TokenInfo.Username
	}
	return user != "" && slices.Contains(strings.Split(os.Getenv("UPLOAD_USERS"), ","), user)
}

func extension(ctx context.Context, path string) string {
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	out, e := exec.CommandContext(ctx, "/usr/bin/ffprobe", "-v", "error", "-protocol_whitelist", "file", "-format_whitelist", "mp3,flac,mov", "-select_streams", "a:0", "-show_entries", "stream=codec_name:format=format_name,duration", "-of", "json", path).Output()
	if e != nil {
		return ""
	}
	var probe struct {
		Streams []struct {
			Codec string `json:"codec_name"`
		}
		Format struct {
			Name     string  `json:"format_name"`
			Duration float64 `json:"duration,string"`
		}
	}
	if json.Unmarshal(out, &probe) != nil || len(probe.Streams) != 1 || probe.Format.Duration <= 0 {
		return ""
	}
	switch probe.Streams[0].Codec {
	case "mp3":
		if probe.Format.Name == "mp3" {
			return ".mp3"
		}
	case "flac":
		if probe.Format.Name == "flac" {
			return ".flac"
		}
	case "aac":
		if strings.HasPrefix(probe.Format.Name, "mov,") {
			return ".m4a"
		}
	}
	return ""
}

func upload(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Milkfrog-Upload", "1")
	if r.Method != "HEAD" && r.Method != "PUT" {
		w.WriteHeader(405)
		return
	}
	select {
	case slots <- struct{}{}:
		defer func() { <-slots }()
	default:
		w.WriteHeader(429)
		return
	}
	if !authorized(r) {
		w.WriteHeader(403)
		return
	}
	if r.Method == "HEAD" {
		w.WriteHeader(204)
		return
	}
	if r.ContentLength <= 0 || r.ContentLength > maxBytes {
		w.WriteHeader(413)
		return
	}
	var disk syscall.Statfs_t
	if syscall.Statfs(folder, &disk) != nil || disk.Bavail*uint64(disk.Bsize) < (2<<30)+2*maxBytes {
		w.WriteHeader(507)
		return
	}
	f, e := os.CreateTemp(folder, ".incoming-*")
	if e != nil {
		w.WriteHeader(500)
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	hash := sha256.New()
	n, e := io.Copy(io.MultiWriter(f, hash), http.MaxBytesReader(w, r.Body, maxBytes))
	sum := hex.EncodeToString(hash.Sum(nil))
	if e != nil || n != r.ContentLength || sum != r.Header.Get("X-Milkfrog-SHA256") {
		w.WriteHeader(422)
		return
	}
	ext := extension(r.Context(), f.Name())
	if ext == "" {
		w.WriteHeader(422)
		return
	}
	if f.Chmod(0644) != nil || f.Sync() != nil || r.Context().Err() != nil {
		w.WriteHeader(500)
		return
	}
	// Atomic, content-addressed publication: a retry cannot overwrite a track.
	if e = os.Link(f.Name(), filepath.Join(folder, sum+ext)); e != nil && !os.IsExist(e) {
		w.WriteHeader(500)
		return
	}
	w.Header().Set("X-Milkfrog-SHA256", sum)
	w.WriteHeader(204)
}

func main() {
	if os.Getenv("UPLOAD_USERS") == "" || os.Getenv("NAVIDROME_REST") == "" {
		log.Fatal("missing upload configuration")
	}
	files, _ := filepath.Glob(folder + "/.incoming-*")
	for _, path := range files {
		_ = os.Remove(path)
	}
	srv := &http.Server{Addr: ":4544", Handler: http.HandlerFunc(upload), MaxHeaderBytes: 8192, ReadHeaderTimeout: 8 * time.Second, ReadTimeout: 10 * time.Minute, IdleTimeout: 30 * time.Second}
	log.Fatal(srv.ListenAndServe())
}
