package stems

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A download that stopped goes on from the part it left, asking the server
// only for the rest, and checks what it has when it is whole.
func TestFetchResumes(t *testing.T) {
	body := bytes.Repeat([]byte("stem"), 25000)
	var rangeHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rangeHeader = r.Header.Get("Range")
		start := 0
		if rangeHeader != "" {
			fmt.Sscanf(rangeHeader, "bytes=%d-", &start)
			w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, len(body)-1, len(body)))
			w.WriteHeader(http.StatusPartialContent)
		}
		w.Write(body[start:])
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "lib.gz")
	if err := os.WriteFile(path+".part", body[:1000], 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	var got int64
	err := fetch(context.Background(), srv.URL, path, int64(len(body)), hex.EncodeToString(sum[:]), func(n int64) {
		if n < got {
			t.Fatalf("progress went back, from %d to %d", got, n)
		}
		got = n
	})
	if err != nil {
		t.Fatal(err)
	}
	if rangeHeader != "bytes=1000-" {
		t.Fatalf("asked for %q", rangeHeader)
	}
	if got != int64(len(body)) {
		t.Fatalf("progress ended at %d of %d", got, len(body))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, body) {
		t.Fatalf("the download is not the file: %d bytes", len(data))
	}
}

// A download whose digest is wrong is thrown away, not kept, so that the next
// try starts over rather than going on from bad bytes.
func TestFetchRejectsBadDigest(t *testing.T) {
	body := []byte("a file that came in wrong, twice over")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := bytes.Clone(body)
		if r.Header.Get("Range") != "" {
			return // a server with nothing to range over: it sends it all
		}
		b[0] ^= 0xff
		w.Write(b)
	}))
	defer srv.Close()

	path := filepath.Join(t.TempDir(), "model")
	sum := sha256.Sum256(body)
	err := fetch(context.Background(), srv.URL, path, int64(len(body)), hex.EncodeToString(sum[:]), nil)
	if err != errDigest {
		t.Fatalf("got %v, want %v", err, errDigest)
	}
	if _, err := os.Stat(path + ".part"); !os.IsNotExist(err) {
		t.Fatalf("the part is still there: %v", err)
	}
}

// matches tells a whole file from one of the right size but wrong bytes.
func TestMatches(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("stems"), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("stems"))
	if !matches(path, 5, hex.EncodeToString(sum[:])) {
		t.Fatal("a whole file did not match")
	}
	if matches(path, 4, hex.EncodeToString(sum[:])) || matches(path, 5, "") {
		t.Fatal("a file that is not the one matched")
	}
}

// archiveOf packs one entry of the official archives, so that what unpacks
// them is tested without the network.
func archiveOf(t *testing.T, name, entry string, body []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.HasSuffix(name, ".zip") {
		zw := zip.NewWriter(f)
		w, err := zw.Create(entry)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(body)
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
	} else {
		zw := gzip.NewWriter(f)
		tw := tar.NewWriter(zw)
		if err := tw.WriteHeader(&tar.Header{Name: entry, Mode: 0o755, Size: int64(len(body))}); err != nil {
			t.Fatal(err)
		}
		tw.Write(body)
		tw.Close()
		zw.Close()
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// archiveMulti packs several entries, so that a runtime of more than one
// library unpacks as it comes.
func archiveMulti(t *testing.T, name string, entries map[string][]byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for entry, body := range entries {
		w, err := zw.Create(entry)
		if err != nil {
			t.Fatal(err)
		}
		w.Write(body)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// unpackLib takes the runtime out of either archive the release comes in,
// and keeps nothing when what came out is not the library.
func TestUnpackLib(t *testing.T) {
	body := bytes.Repeat([]byte("onnx"), 5000)
	sum := sha256.Sum256(body)
	for _, name := range []string{"runtime.tgz", "runtime.zip"} {
		t.Run(name, func(t *testing.T) {
			f := nativeFile{
				archive: name,
				parts: []nativePart{{
					name: "libonnxruntime.so", entry: "runtime/lib/libonnxruntime.so",
					size: int64(len(body)), sha256: hex.EncodeToString(sum[:]),
				}},
			}
			archive := archiveOf(t, name, f.parts[0].entry, body)
			libDir := t.TempDir()
			lib := filepath.Join(libDir, "libonnxruntime.so")
			if err := unpackLib(archive, f, libDir); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(lib)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, body) {
				t.Fatalf("unpacked %d bytes, want %d", len(got), len(body))
			}

			f.parts[0].sha256 = "00"
			if err := unpackLib(archive, f, libDir); err != errDigest {
				t.Fatalf("got %v, want %v", err, errDigest)
			}
			if _, err := os.Stat(lib + ".tmp"); !os.IsNotExist(err) {
				t.Fatalf("the wrong library was kept: %v", err)
			}
		})
	}
}

// A runtime comes as more than one library: a CUDA build is the library
// and the provider beside it, and both come out of the one archive.
func TestUnpackLibParts(t *testing.T) {
	body := bytes.Repeat([]byte("cuda"), 1000)
	sum := sha256.Sum256(body)
	archive := archiveMulti(t, "runtime.zip", map[string][]byte{
		"runtime/lib/libonnxruntime.so":                body,
		"runtime/lib/libonnxruntime_providers_cuda.so": body,
	})
	f := nativeFile{
		archive: "runtime.zip",
		parts: []nativePart{
			{name: "libonnxruntime.so", entry: "runtime/lib/libonnxruntime.so", size: int64(len(body)), sha256: hex.EncodeToString(sum[:])},
			{name: "libonnxruntime_providers_cuda.so", entry: "runtime/lib/libonnxruntime_providers_cuda.so", size: int64(len(body)), sha256: hex.EncodeToString(sum[:])},
		},
	}
	dir := t.TempDir()
	if err := unpackLib(archive, f, dir); err != nil {
		t.Fatal(err)
	}
	for _, p := range f.parts {
		if got, err := os.ReadFile(filepath.Join(dir, p.name)); err != nil || !bytes.Equal(got, body) {
			t.Fatalf("%s: %d bytes, %v", p.name, len(got), err)
		}
	}
}
