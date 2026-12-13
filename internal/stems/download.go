package stems

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// modelSources are where a mode's model downloads from: a mirror first,
// which listeners in China reach, then Hugging Face. Tests replace them.
var modelSources = []func(Mode) string{
	func(m Mode) string { return "https://hf-mirror.com/" + modelRepo(m) + "/resolve/main/" + m.ModelFile() },
	func(m Mode) string {
		return "https://huggingface.co/" + modelRepo(m) + "/resolve/main/" + m.ModelFile()
	},
}

// modelRepo is the mode's repository on Hugging Face.
func modelRepo(m Mode) string {
	if m == Six {
		return "StemSplitio/htdemucs-6s-onnx"
	}
	return "StemSplitio/htdemucs-onnx"
}

// ortVersion is the ONNX Runtime this package's C API calls are for, and
// ortBase is where Microsoft publishes its archives: the runtime comes in
// one of those, unpacked for this platform. Tests replace ortBase.
const ortVersion = "1.28.2"

var ortBase = "https://github.com/microsoft/onnxruntime/releases/download/v" + ortVersion + "/"

// A nativePart is one library of a runtime: what the store keeps it as, and
// where it sits in the official archive, which is what downloads.
type nativePart struct {
	name   string
	size   int64
	sha256 string
	entry  string
}

// A nativeFile is the runtime of a platform: the official archive it is
// unpacked from, and the libraries it holds.
type nativeFile struct {
	archive     string
	archiveSize int64
	archiveSHA  string
	parts       []nativePart
}

// libFiles are the runtime of each platform that has one. There is no
// osx-x86_64 archive of this version, so an Intel Mac cannot separate.
var libFiles = map[string]nativeFile{
	"darwin-arm64": {
		archive: "onnxruntime-osx-arm64-1.28.2.tgz", archiveSize: 32093967,
		archiveSHA: "c4fceacfc53765d0869dc9180c31ec91054d149017a99d1e80ffe28dc79596de",
		parts: []nativePart{{
			name: "libonnxruntime.dylib", size: 39332040,
			sha256: "c986ef16fd63406bc2cee8cc7cc056189b07c587beb9b79d29e31c3cca129e98",
			entry:  "onnxruntime-osx-arm64-1.28.2/lib/libonnxruntime.dylib",
		}},
	},
	"linux-amd64": {
		archive: "onnxruntime-linux-x64-1.28.2.tgz", archiveSize: 9128991,
		archiveSHA: "d7209b8751b27b862b0c76332c2e20e203396edb5dab700ecf4bb485cf147415",
		parts: []nativePart{{
			name: "libonnxruntime.so", size: 24277040,
			sha256: "088f24b1fc56714d3efaaeb3ac2ee486a5d7b50ccfbb3dd26fd1a612534a05fb",
			entry:  "onnxruntime-linux-x64-1.28.2/lib/libonnxruntime.so",
		}},
	},
	"linux-arm64": {
		archive: "onnxruntime-linux-aarch64-1.28.2.tgz", archiveSize: 8119456,
		archiveSHA: "f020b3d31106cc7db03889b4a5c21e7c38ce4a09ad26119c11d1ad6d3fa0ec04",
		parts: []nativePart{{
			name: "libonnxruntime.so", size: 20591712,
			sha256: "01fc142511bd585db60446eb7531e07cc4160e90fb4664fe04a988457d62305f",
			entry:  "onnxruntime-linux-aarch64-1.28.2/lib/libonnxruntime.so",
		}},
	},
	"windows-amd64": {
		archive: "onnxruntime-win-x64-1.28.2.zip", archiveSize: 78620837,
		archiveSHA: "c4eedd29489d5feca21866d054638416f3655bf6b18851b3b6b85c8313e95c35",
		parts: []nativePart{{
			name: "onnxruntime.dll", size: 15818040,
			sha256: "1becbd71adbf49609d33195e29c9214969db3c3de69c81425bebe5a4b69aef97",
			entry:  "onnxruntime-win-x64-1.28.2/lib/onnxruntime.dll",
		}},
	},
	"windows-arm64": {
		archive: "onnxruntime-win-arm64-1.28.2.zip", archiveSize: 79713523,
		archiveSHA: "a3ab2265e52d157ef1c4f4f82f66fc582ce12a780510aac240690ce194b58510",
		parts: []nativePart{{
			name: "onnxruntime.dll", size: 15905632,
			sha256: "0eedf83108fd7786b50e7080de713026c0b08d53f6eace8b49c60f890ac95264",
			entry:  "onnxruntime-win-arm64-1.28.2/lib/onnxruntime.dll",
		}},
	},
}

// gpuLibFiles are the CUDA builds of the runtime, for the platforms that
// have one: same version, the provider alongside the library. The provider
// wants CUDA 12 and cuDNN 9 where it runs.
var gpuLibFiles = map[string]nativeFile{
	"linux-amd64": {
		archive: "onnxruntime-linux-x64-gpu_cuda12-1.28.2.tgz", archiveSize: 423730083,
		archiveSHA: "e172d4d52bc4399ca36553bd9705389adae900b1f1e08ade50078db1c84b6c1f",
		parts: []nativePart{
			{
				// The archive holds the versioned file behind a symlink.
				name: "libonnxruntime.so", size: 27668560,
				sha256: "c439a1812a3b0c703f9a31f926a73d538cc49828d33dc70cc9e307d4bbd99247",
				entry:  "onnxruntime-linux-x64-gpu_cuda12-1.28.2/lib/libonnxruntime.so.1.28.2",
			},
			{
				name: "libonnxruntime_providers_cuda.so", size: 621463336,
				sha256: "435b0190ede487b400432fa161227e287bd8e973b54c21ef788e7a30ce5966f2",
				entry:  "onnxruntime-linux-x64-gpu_cuda12-1.28.2/lib/libonnxruntime_providers_cuda.so",
			},
			{
				name: "libonnxruntime_providers_shared.so", size: 14632,
				sha256: "c6a12593396095f5670160e284c35d1700b7708cf3037b7042e2a5200ccae772",
				entry:  "onnxruntime-linux-x64-gpu_cuda12-1.28.2/lib/libonnxruntime_providers_shared.so",
			},
		},
	},
	"windows-amd64": {
		archive: "onnxruntime-win-x64-gpu_cuda12-1.28.2.zip", archiveSize: 454306028,
		archiveSHA: "5b5ceb06e90405c7de9acdaf5aa06d288768e6a1e5dc54337281e09c03fc60f9",
		parts: []nativePart{
			{
				name: "onnxruntime.dll", size: 16283448,
				sha256: "f202b5c9b0025993996d60f5b528cdb92ad12aa9b709b12a8089bb3403da30bd",
				entry:  "onnxruntime-win-x64-gpu_cuda12-1.28.2/lib/onnxruntime.dll",
			},
			{
				name: "onnxruntime_providers_cuda.dll", size: 496742712,
				sha256: "0204055e745b092b0d946558b914b61aa395a9fa41fc6e082904c1441de3ef4d",
				entry:  "onnxruntime-win-x64-gpu_cuda12-1.28.2/lib/onnxruntime_providers_cuda.dll",
			},
			{
				name: "onnxruntime_providers_shared.dll", size: 21816,
				sha256: "f55a8a6216a63c5678f0ccca531403fd34e7325e0b43c771e134a3898c3e5120",
				entry:  "onnxruntime-win-x64-gpu_cuda12-1.28.2/lib/onnxruntime_providers_shared.dll",
			},
		},
	},
}

// Download downloads a mode's model and the runtime that runs it into the
// store, telling progress how many of their bytes are in, until ctx ends.
// What came in of a file before goes on from where it stopped; each file is
// checked against its digest.
func (s Store) Download(ctx context.Context, m Mode, progress func(done, total int64)) error {
	md, ok := models[m]
	if !ok {
		return fmt.Errorf("stems: no model for %d stems", m)
	}
	lib, ok := nativeLib()
	if !ok {
		return ErrUnavailable
	}
	total := s.DownloadSize(m)
	var done int64
	report := func() {
		if progress != nil {
			progress(done, total)
		}
	}
	libDir := filepath.Join(s.Root, "lib")
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		return err
	}
	// The runtime first: it is smaller, and the model is no use without it.
	missing := false
	for _, p := range lib.parts {
		if !matches(filepath.Join(libDir, p.name), p.size, p.sha256) {
			missing = true
			break
		}
	}
	if missing {
		archive := filepath.Join(libDir, ".archive")
		err := fetch(ctx, ortBase+lib.archive, archive, lib.archiveSize, lib.archiveSHA, func(n int64) {
			if progress != nil {
				progress(done+n, total)
			}
		})
		if err == nil {
			err = unpackLib(archive, lib, libDir)
		}
		os.Remove(archive)
		if err != nil {
			return err
		}
	}
	// Drop what another runtime left behind: a CUDA build's provider, or
	// the CPU library it replaced.
	if entries, err := os.ReadDir(libDir); err == nil {
		keep := map[string]bool{}
		for _, p := range lib.parts {
			keep[p.name] = true
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || keep[name] || name == ".archive" || strings.HasSuffix(name, ".part") {
				continue
			}
			os.Remove(filepath.Join(libDir, name))
		}
	}
	done += lib.archiveSize
	report()

	path := s.ModelPath(m)
	if !matches(path, md.size, md.sha256) {
		var err error
		for _, src := range modelSources {
			err = fetch(ctx, src(m), path, md.size, md.sha256, func(n int64) {
				if progress != nil {
					progress(done+n, total)
				}
			})
			if err == nil || ctx.Err() != nil {
				break
			}
		}
		if err != nil {
			return err
		}
	}
	done += md.size
	report()
	return nil
}

// errDigest says a file came in other than the one expected.
var errDigest = errors.New("stems: the download does not match its digest")

// matches reports whether the file at path has size bytes and sha256 digest.
func matches(path string, size int64, sha string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() == size && digest(path) == sha
}

// fetch downloads url to path, through path.part, which it goes on from
// where it stopped, calling got with how much of the file is in.
func fetch(ctx context.Context, url, path string, size int64, sha string, got func(int64)) error {
	part := path + ".part"
	out, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	h := sha256.New()
	// What is in already counts toward the digest.
	have, err := io.Copy(h, out)
	if err != nil {
		return err
	}
	if have > size {
		have, h = 0, sha256.New()
		out.Truncate(0)
		out.Seek(0, io.SeekStart)
	}
	if have < size {
		if err := get(ctx, url, out, h, have, size, got); err != nil {
			return err
		}
	}
	if hex.EncodeToString(h.Sum(nil)) != sha {
		// It is no good to go on from: the next try starts over.
		out.Close()
		os.Remove(part)
		return errDigest
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(part, path)
}

// get appends what url has from have on to out, which has have bytes of its
// size, and adds it to h.
func get(ctx context.Context, url string, out *os.File, h hash.Hash, have, size int64, got func(int64)) error {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	if have > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusPartialContent && have > 0:
	case res.StatusCode == http.StatusOK:
		// The whole file, from its start.
		if have > 0 {
			have = 0
			h.Reset()
			if err := out.Truncate(0); err != nil {
				return err
			}
		}
		if _, err := out.Seek(0, io.SeekStart); err != nil {
			return err
		}
	default:
		return fmt.Errorf("stems: %s: %s", url, res.Status)
	}
	buf := make([]byte, 256<<10)
	for have < size {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return err
			}
			h.Write(buf[:n])
			have += int64(n)
			if got != nil {
				got(have)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// unpackLib writes the libraries out of the official archive at path into
// dir, checking each one, and leaves the archive alone.
func unpackLib(path string, f nativeFile, dir string) error {
	byEntry := map[string]nativePart{}
	for _, p := range f.parts {
		byEntry[p.entry] = p
	}
	written := map[string]bool{}
	keep := func(entry string, r io.Reader) error {
		p, ok := byEntry[entry]
		if !ok || written[entry] {
			return nil
		}
		tmp := filepath.Join(dir, p.name+".tmp")
		out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return err
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(out, h), r)
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err == nil && (n != p.size || hex.EncodeToString(h.Sum(nil)) != p.sha256) {
			err = errDigest
		}
		if err != nil {
			os.Remove(tmp)
			return err
		}
		if err := os.Rename(tmp, filepath.Join(dir, p.name)); err != nil {
			return err
		}
		written[entry] = true
		return nil
	}
	src, err := os.Open(path)
	if err != nil {
		return err
	}
	defer src.Close()
	if strings.HasSuffix(f.archive, ".zip") {
		info, err := src.Stat()
		if err != nil {
			return err
		}
		z, err := zip.NewReader(src, info.Size())
		if err != nil {
			return err
		}
		for _, zf := range z.File {
			if _, ok := byEntry[zf.Name]; !ok {
				continue
			}
			rc, err := zf.Open()
			if err != nil {
				return err
			}
			err = keep(zf.Name, rc)
			rc.Close()
			if err != nil {
				return err
			}
		}
	} else {
		gz, err := gzip.NewReader(src)
		if err != nil {
			return err
		}
		defer gz.Close()
		t := tar.NewReader(gz)
		for {
			h, err := t.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return err
			}
			if err := keep(h.Name, t); err != nil {
				return err
			}
		}
	}
	for _, p := range f.parts {
		if !written[p.entry] {
			return fmt.Errorf("stems: %s has no %s", f.archive, p.entry)
		}
	}
	return nil
}

// digest returns the SHA-256 of the file at path, or "".
func digest(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
