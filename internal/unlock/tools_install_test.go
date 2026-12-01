package unlock

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type toolTestTransport func(*http.Request) (*http.Response, error)

func (f toolTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Local HTTPS fixtures keep live GitHub and tool execution out of default tests.
func fixtureToolInstaller(t *testing.T, handler http.HandlerFunc) toolInstaller {
	t.Helper()
	srv := httptest.NewTLSServer(handler)
	t.Cleanup(srv.Close)
	base, _ := url.Parse(srv.URL)
	client := srv.Client()
	transport := client.Transport
	client.Transport = toolTestTransport(func(req *http.Request) (*http.Response, error) {
		clone := req.Clone(req.Context())
		u := *req.URL
		u.Scheme, u.Host = base.Scheme, base.Host
		clone.URL = &u
		return transport.RoundTrip(clone)
	})
	return toolInstaller{client: client}
}

func onlyMissingYt() ToolPaths {
	return ToolPaths{FFmpeg: "system-ffmpeg", FFprobe: "system-ffprobe", Runtime: "system-node", RuntimeName: "node"}
}

// A successful verified installation becomes visible without touching system tools.
func TestInstallToolsPublishesVerifiedSet(t *testing.T) {
	body := []byte("fixture yt executable")
	digest := sha256.Sum256(body)
	var calls atomic.Int32
	in := fixtureToolInstaller(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if strings.HasPrefix(r.URL.Path, "/repos/") {
			json.NewEncoder(w).Encode(toolRelease{Tag: "test", Assets: []toolAsset{{Name: "yt-dlp.exe", URL: "https://github.com/yt-dlp/yt-dlp/releases/download/test/yt-dlp.exe", Digest: "sha256:" + hex.EncodeToString(digest[:]), Size: int64(len(body))}}})
		} else {
			w.Write(body)
		}
	})
	root := t.TempDir()
	os.WriteFile(filepath.Join(root, "installed.json"), []byte(`{"deno":"old/deno.exe"}`), 0600)
	old := managedToolDir
	t.Cleanup(func() { SetManagedToolDir(old) })
	var done int64
	if err := in.install(context.Background(), root, onlyMissingYt(), "amd64", func(p ToolProgress) { done = p.Done }); err != nil {
		t.Fatal(err)
	}
	path := managedToolPath(root, "yt-dlp")
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, body) || done != int64(len(body)) {
		t.Fatalf("installed %q, progress %d: %v", got, done, err)
	}
	paths := detectTools(func(name, _ string) string {
		if name == "ffmpeg" {
			return "system-ffmpeg"
		}
		return ""
	}, "", root)
	if paths.YtDlp != path || paths.FFmpeg != "system-ffmpeg" {
		t.Fatalf("selected %+v", paths)
	}
	if readToolManifest(root)["deno"] != "old/deno.exe" {
		t.Fatal("existing manifest entries lost")
	}
	if calls.Load() != 2 {
		t.Fatalf("unneeded downloads: %d", calls.Load())
	}
}

// Missing hashes, incorrect content and cancellation never replace a working manifest.
func TestInstallToolsFailurePreservesExisting(t *testing.T) {
	for _, mode := range []string{"digest", "no-hash", "oversize", "cancel", "missing-asset", "wrong-host", "http-error"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			original := []byte(`{"deno":"old/deno.exe"}`)
			os.WriteFile(filepath.Join(root, "installed.json"), original, 0600)
			body := []byte("new executable")
			sum := sha256.Sum256(body)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			in := fixtureToolInstaller(t, func(w http.ResponseWriter, r *http.Request) {
				if mode == "http-error" {
					w.WriteHeader(503)
					return
				}
				if strings.HasPrefix(r.URL.Path, "/repos/") {
					asset := toolAsset{Name: "yt-dlp.exe", URL: "https://github.com/yt-dlp/yt-dlp/releases/download/test/yt-dlp.exe", Digest: "sha256:" + hex.EncodeToString(sum[:]), Size: int64(len(body))}
					switch mode {
					case "no-hash":
						asset.Digest = ""
					case "oversize":
						asset.Size = maxToolDownload + 1
					case "missing-asset":
						asset.Name = "other.exe"
					case "wrong-host":
						asset.URL = "https://evil.example/binary"
					}
					json.NewEncoder(w).Encode(toolRelease{Assets: []toolAsset{asset}})
				} else {
					if mode == "digest" {
						w.Write(bytes.Repeat([]byte("x"), len(body)))
					} else {
						w.Write(body)
					}
				}
			})
			err := in.install(ctx, root, onlyMissingYt(), "amd64", func(p ToolProgress) {
				if mode == "cancel" && p.Done > 0 {
					cancel()
				}
			})
			if err == nil {
				t.Fatal("failed download published")
			}
			if mode == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("cancel: %v", err)
			}
			got, _ := os.ReadFile(filepath.Join(root, "installed.json"))
			if !bytes.Equal(got, original) {
				t.Fatalf("old manifest replaced: %s", got)
			}
			entries, _ := os.ReadDir(root)
			if len(entries) != 1 {
				t.Fatalf("partial files left: %v", entries)
			}
		})
	}
}

// No package metadata is requested when the system/configuration already supplies all tools.
func TestInstallToolsReadyDoesNotUseNetwork(t *testing.T) {
	in := toolInstaller{client: &http.Client{Transport: toolTestTransport(func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network request"); return nil, nil })}}
	paths := onlyMissingYt()
	paths.YtDlp = "system-yt"
	root := filepath.Join(t.TempDir(), "not-created")
	if err := in.install(context.Background(), root, paths, "amd64", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("ready tools created installation directory")
	}
}

func toolZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tools.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, body := range files {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		io.WriteString(w, body)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	return path
}

// Archive paths cannot escape staging, duplicate tools and missing executables fail closed.
func TestExtractToolZip(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		ok    bool
	}{
		{"nested", map[string]string{"ffmpeg/bin/ffmpeg.exe": "ffmpeg", "ffmpeg/bin/ffprobe.exe": "ffprobe", "../../outside.txt": "bad"}, true},
		{"duplicate", map[string]string{"one/ffmpeg.exe": "one", "two/ffmpeg.exe": "two", "ffprobe.exe": "probe"}, false},
		{"missing", map[string]string{"ffmpeg.exe": "one"}, false},
		{"empty", map[string]string{"ffmpeg.exe": "", "ffprobe.exe": "probe"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			stage := filepath.Join(root, "stage")
			os.Mkdir(stage, 0700)
			err := extractToolZip(context.Background(), toolZip(t, tc.files), stage, []string{"ffmpeg.exe", "ffprobe.exe"})
			if (err == nil) != tc.ok {
				t.Fatalf("error %v", err)
			}
			if _, err := os.Stat(filepath.Join(root, "outside.txt")); !os.IsNotExist(err) {
				t.Fatal("archive escaped")
			}
		})
	}
}

// Private tool paths are considered only after system and configured tools, and cannot traverse outside their root.
func TestManagedToolDiscoveryAndPrecedence(t *testing.T) {
	root, config := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(root, "yt-dlp.exe"), []byte("private"), 0600)
	os.WriteFile(filepath.Join(config, "yt-dlp.exe"), []byte("config"), 0600)
	os.WriteFile(filepath.Join(root, "installed.json"), []byte(`{"yt-dlp":"yt-dlp.exe","ffmpeg":"../outside.exe"}`), 0600)
	system := func(string, string) string { return "system" }
	if got := detectTools(system, config, root); got.YtDlp != "system" {
		t.Fatalf("system lost: %+v", got)
	}
	none := func(string, string) string { return "" }
	if got := detectTools(none, config, root); got.YtDlp != filepath.Join(config, "yt-dlp.exe") {
		t.Fatalf("config lost: %+v", got)
	}
	if got := detectTools(none, "", root); got.YtDlp != filepath.Join(root, "yt-dlp.exe") || got.FFmpeg != "" {
		t.Fatalf("managed lookup: %+v", got)
	}
}

// Upstream URLs must remain HTTPS on an explicit download host allowlist.
func TestTrustedToolURL(t *testing.T) {
	for _, raw := range []string{"http://github.com/file", "https://github.com.evil.com/file", "https://user@github.com/file", "https://github.com:8080/file"} {
		u, _ := url.Parse(raw)
		if trustedToolURL(u) {
			t.Fatalf("trusted %s", raw)
		}
	}
}

// Source subprocesses receive the runtime explicitly rather than relying on yt-dlp's Deno-only default.
func TestYouTubeCommandUsesRuntime(t *testing.T) {
	toolMu.Lock()
	old, oldCached := cachedTools, toolsCached
	cachedTools, toolsCached = ToolPaths{Runtime: "C:/tools/node.exe", RuntimeName: "node"}, true
	toolMu.Unlock()
	defer func() { toolMu.Lock(); cachedTools, toolsCached = old, oldCached; toolMu.Unlock() }()
	cmd := youtubeCommand(context.Background(), "yt-dlp.exe", "", "--version")
	joined := strings.Join(cmd.Args, "|")
	if !strings.Contains(joined, "--js-runtimes|node:C:/tools/node.exe") || !strings.Contains(joined, "--ignore-config") {
		t.Fatalf("args: %v", cmd.Args)
	}
}

// Explicit online smoke test verifies upstream release metadata and a real yt-dlp download, without modifying the user's installation.
func TestLiveSourceToolsInstall(t *testing.T) {
	if os.Getenv("LIVE") != "1" {
		t.Skip("set LIVE=1 for upstream HTTPS/download smoke test")
	}
	if !ManagedToolsSupported() {
		t.Skip("Windows online installer")
	}
	old := managedToolDir
	defer SetManagedToolDir(old)
	root := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	in := toolInstaller{client: toolHTTPClient()}
	in.client.Timeout = 60 * time.Second
	defer in.client.CloseIdleConnections()
	paths := onlyMissingYt()
	if err := in.install(ctx, root, paths, "amd64", func(p ToolProgress) {
		if p.Done == p.Total {
			t.Logf("%s %d/%d", p.Name, p.Done, p.Total)
		}
	}); err != nil {
		t.Fatal(err)
	}
	cmd := youtubeCommand(ctx, managedToolPath(root, "yt-dlp"), FfmpegPath(), "--version")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("yt-dlp --version: %s %v", output, err)
	} else {
		t.Logf("yt-dlp version: %s", output)
	}
}

// Static Windows proxy lists are protocol-specific; SOCKS-only and PAC settings
// must not accidentally be interpreted as an HTTP proxy.
func TestToolProxyServers(t *testing.T) {
	for _, tc := range []struct{ input, http, https string }{
		{"127.0.0.1:20122", "127.0.0.1:20122", "127.0.0.1:20122"},
		{"http=proxy:80;https=secure:81;socks=socks:1080", "proxy:80", "secure:81"},
		{"https=secure:81", "", "secure:81"},
		{"socks=socks:1080", "", ""},
		{"", "", ""},
	} {
		h, s := toolProxyServers(tc.input)
		if h != tc.http || s != tc.https {
			t.Fatalf("%q => %q/%q", tc.input, h, s)
		}
	}
}

// A downloader must honor explicit HTTPS_PROXY and reject untrusted redirects
// even when Windows itself has a different static proxy configured.
func TestToolHTTPClientEnvironmentAndRedirects(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://environment-proxy:8080")
	t.Setenv("HTTP_PROXY", "")
	t.Setenv("NO_PROXY", "github.com")
	client := toolHTTPClient()
	defer client.CloseIdleConnections()
	transport := client.Transport.(*http.Transport)
	for _, tc := range []struct{ target, want string }{
		{"https://example.com/test", "http://environment-proxy:8080"},
		{"https://github.com/test", ""},
	} {
		req, _ := http.NewRequest(http.MethodGet, tc.target, nil)
		got, err := transport.Proxy(req)
		if err != nil || (tc.want == "" && got != nil) || (tc.want != "" && (got == nil || got.String() != tc.want)) {
			t.Fatalf("proxy %s = %v, %v", tc.target, got, err)
		}
	}
	for _, target := range []string{"http://github.com/file", "https://evil.example/file"} {
		req, _ := http.NewRequest(http.MethodGet, target, nil)
		if client.CheckRedirect(req, nil) == nil {
			t.Fatalf("allowed %s", target)
		}
	}
}

// Changing either fallback directory invalidates discovery, including a cached
// missing-tool result after an external installer has added the executable.
func TestToolDirectoriesInvalidateDiscovery(t *testing.T) {
	toolMu.Lock()
	oldConfig, oldManaged, oldCache, oldCached := toolDir, managedToolDir, cachedTools, toolsCached
	toolMu.Unlock()
	defer func() {
		toolMu.Lock()
		toolDir, managedToolDir, cachedTools, toolsCached = oldConfig, oldManaged, oldCache, oldCached
		toolMu.Unlock()
	}()
	for _, set := range []func(string){SetToolDir, SetManagedToolDir} {
		toolMu.Lock()
		cachedTools, toolsCached = ToolPaths{YtDlp: "stale"}, true
		toolMu.Unlock()
		set(t.TempDir())
		toolMu.Lock()
		cached := toolsCached
		toolMu.Unlock()
		if cached {
			t.Fatal("directory change kept stale discovery")
		}
	}
}
