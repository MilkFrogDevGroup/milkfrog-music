package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Downloads reject corrupted bytes and cancellation before exposing any usable tool.
func TestToolDownloadIntegrity(t *testing.T) {
	content := []byte("verified tool data")
	sum := sha256.Sum256(content)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(content) }))
	defer server.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "tool.aar")
	if err := downloadTool(context.Background(), server.Client(), server.URL, path, hex.EncodeToString(sum[:]), int64(len(content)), nil); err != nil {
		t.Fatal(err)
	}
	os.Remove(path)
	if err := downloadTool(context.Background(), server.Client(), server.URL, path, "invalid", int64(len(content)), nil); err == nil {
		t.Fatal("corrupt digest accepted")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unverified download retained")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := downloadTool(ctx, server.Client(), server.URL, path, hex.EncodeToString(sum[:]), int64(len(content)), nil); err == nil {
		t.Fatal("canceled download succeeded")
	}
}

type zipEntry struct {
	name, body string
	mode       os.FileMode
}

func testToolZip(t *testing.T, entries []zipEntry) *zip.Reader {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		f, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write([]byte(e.body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// Tool ZIPs preserve safe library links and reject traversal or writes through archive links.
func TestToolExtractionPaths(t *testing.T) {
	for _, entries := range [][]zipEntry{
		{{"../escape", "bad", 0600}}, {{"/absolute", "bad", 0600}}, {{"usr/lib/escape", "../../../outside", os.ModeSymlink | 0777}},
		{{"usr/lib/link", "target", os.ModeSymlink | 0777}, {"usr/lib/link/child", "bad", 0600}},
	} {
		root := filepath.Join(t.TempDir(), "stage")
		if err := extractToolZip(context.Background(), testToolZip(t, entries), root); err == nil {
			t.Fatalf("unsafe archive accepted: %v", entries)
		}
	}
	root := filepath.Join(t.TempDir(), "stage")
	entries := []zipEntry{{"usr/lib/libdemo.so.1", "library", 0600}, {"usr/lib/libdemo.so", "libdemo.so.1", os.ModeSymlink | 0777}}
	if err := extractToolZip(context.Background(), testToolZip(t, entries), root); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "usr/lib/libdemo.so"))
	if err != nil || string(b) != "library" {
		t.Fatalf("valid link failed: %q %v", b, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := extractToolZip(ctx, testToolZip(t, entries), filepath.Join(t.TempDir(), "stage")); err == nil {
		t.Fatal("canceled extraction succeeded")
	}
}

// Interrupted directory promotion restores the previous working installation on the next launch.
func TestToolRecovery(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "previous")
	os.Mkdir(old, 0700)
	os.WriteFile(filepath.Join(old, "installed.json"), []byte("previous"), 0600)
	if err := recoverTools(root); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(root, "current", "installed.json"))
	if err != nil || string(b) != "previous" {
		t.Fatal("previous install lost")
	}
}

// Failed installation never replaces an existing working tool directory.
func TestToolInstallPreservesPrevious(t *testing.T) {
	root := t.TempDir()
	current := filepath.Join(root, "current")
	os.Mkdir(current, 0700)
	os.WriteFile(filepath.Join(current, "installed.json"), []byte("keep"), 0600)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := installTools(ctx, toolEnvironment{ABI: "arm64-v8a", Root: root}, true, func(toolState) {})
	if err == nil {
		t.Fatal("canceled install succeeded")
	}
	b, err := os.ReadFile(filepath.Join(current, "installed.json"))
	if err != nil || string(b) != "keep" {
		t.Fatal("failed install damaged previous tools")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatal("staging leaked after failed install")
	}
}
