//go:build !android && !ios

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
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// modelSources are where a mode's model downloads from. The hf-mirror host
// answers these repositories with a redirect to huggingface.co, so it is
// only a fallback for networks where that redirect helps. Tests replace them.
var modelSources = []func(Mode) string{
	func(m Mode) string {
		return "https://huggingface.co/" + modelRepo(m) + "/resolve/main/" + m.ModelFile()
	},
	func(m Mode) string { return "https://hf-mirror.com/" + modelRepo(m) + "/resolve/main/" + m.ModelFile() },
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

// githubMirrors serve a GitHub release asset when github.com itself is slow
// or unreachable from where the listener is. Every archive is checked
// against its sha256, so a mirror cannot change what gets unpacked.
var githubMirrors = []string{
	"https://gh-proxy.com/",
	"https://ghproxy.net/",
}

// A nativePart is one library of a runtime: what the store keeps it as, and
// where it sits in the official archive, which is what downloads.
type nativePart struct {
	name   string
	size   int64
	sha256 string
	entry  string
}

// nativeArchive is one archive a runtime comes in: the official ONNX
// Runtime download, or a package of CUDA and cuDNN libraries. Its parts
// are unpacked into the runtime's directory.
type nativeArchive struct {
	archive string // file name, whose suffix tells the format
	url     string // the full URL, when it is not a wheel on wheelBases
	path    string // the path after a wheelBases URL
	size    int64
	sha256  string
	parts   []nativePart
}

// wheelBases are where the CUDA and cuDNN wheels download from: mirrors
// that listeners in China reach, then PyPI's files. Every archive is
// checked against its digest, so any of them serves.
var wheelBases = []string{
	"https://mirrors.aliyun.com/pypi/",
	"https://pypi.tuna.tsinghua.edu.cn/",
	"https://files.pythonhosted.org/",
}

// wheel is a CUDA or cuDNN archive of parts packed as a Python wheel.
func wheel(archive, path string, size int64, sha256 string, parts ...nativePart) nativeArchive {
	return nativeArchive{archive: archive, path: path, size: size, sha256: sha256, parts: parts}
}

// A nativeFile is the runtime of a platform: the official archive it is
// unpacked from, the libraries it holds, and what the runtime needs
// beside it to run on the GPU.
type nativeFile struct {
	archive     string
	archiveSize int64
	archiveSHA  string
	parts       []nativePart
	deps        []nativeArchive
}

// archives are the files a runtime is unpacked from: its own, then any
// libraries it cannot run without.
func (f nativeFile) archives() []nativeArchive {
	out := make([]nativeArchive, 0, 1+len(f.deps))
	out = append(out, nativeArchive{archive: f.archive, url: ortBase + f.archive, size: f.archiveSize, sha256: f.archiveSHA, parts: f.parts})
	return append(out, f.deps...)
}

// allParts is every library the runtime keeps in its directory.
func (f nativeFile) allParts() map[string]bool {
	keep := map[string]bool{}
	for _, a := range f.archives() {
		for _, p := range a.parts {
			keep[p.name] = true
		}
	}
	return keep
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
		deps: []nativeArchive{
			wheel("nvidia_cuda_runtime_cu12-12.8.90-py3-none-manylinux2014_x86_64.manylinux_2_17_x86_64.whl",
				"packages/0d/9b/a997b638fcd068ad6e4d53b8551a7d30fe8b404d6f1804abf1df69838932/nvidia_cuda_runtime_cu12-12.8.90-py3-none-manylinux2014_x86_64.manylinux_2_17_x86_64.whl",
				954765, "adade8dcbd0edf427b7204d480d6066d33902cab2a4707dcfc48a2d0fd44ab90",
				nativePart{name: "libcudart.so.12", size: 728800, entry: "nvidia/cuda_runtime/lib/libcudart.so.12"},
			),
			wheel("nvidia_cublas_cu12-12.8.5.5-py3-none-manylinux_2_27_x86_64.whl",
				"packages/8f/b0/343560086301700f0009f8155413771e775e6e2af5bb8d73e2b895c08159/nvidia_cublas_cu12-12.8.5.5-py3-none-manylinux_2_27_x86_64.whl",
				594346061, "9dfc0b26e565683cb15b7e273a0757ea4237948291036710a41e42207eba3e0b",
				nativePart{name: "libcublas.so.12", size: 116388640, entry: "nvidia/cublas/lib/libcublas.so.12"},
				nativePart{name: "libcublasLt.so.12", size: 751775824, entry: "nvidia/cublas/lib/libcublasLt.so.12"},
			),
			wheel("nvidia_cuda_nvrtc_cu12-12.8.93-py3-none-manylinux2010_x86_64.manylinux_2_12_x86_64.whl",
				"packages/05/6b/32f747947df2da6994e999492ab306a903659555dddc0fbdeb9d71f75e52/nvidia_cuda_nvrtc_cu12-12.8.93-py3-none-manylinux2010_x86_64.manylinux_2_12_x86_64.whl",
				88040029, "a7756528852ef889772a84c6cd89d41dfa74667e24cca16bb31f8f061e3e9994",
				nativePart{name: "libnvrtc.so.12", size: 104487248, entry: "nvidia/cuda_nvrtc/lib/libnvrtc.so.12"},
				nativePart{name: "libnvrtc-builtins.so.12.8", size: 6338504, entry: "nvidia/cuda_nvrtc/lib/libnvrtc-builtins.so.12.8"},
			),
			wheel("nvidia_curand_cu12-10.3.9.90-py3-none-manylinux_2_27_x86_64.whl",
				"packages/fb/aa/6584b56dc84ebe9cf93226a5cde4d99080c8e90ab40f0c27bda7a0f29aa1/nvidia_curand_cu12-10.3.9.90-py3-none-manylinux_2_27_x86_64.whl",
				63619976, "b32331d4f4df5d6eefa0554c565b626c7216f87a06a4f56fab27c3b68a830ec9",
				nativePart{name: "libcurand.so.10", size: 136749240, entry: "nvidia/curand/lib/libcurand.so.10"},
			),
			wheel("nvidia_cudnn_cu12-9.10.2.21-py3-none-manylinux_2_27_x86_64.whl",
				"packages/ba/51/e123d997aa098c61d029f76663dedbfb9bc8dcf8c60cbd6adbe42f76d049/nvidia_cudnn_cu12-9.10.2.21-py3-none-manylinux_2_27_x86_64.whl",
				706758467, "949452be657fa16687d0930933f032835951ef0892b37d2d53824d1a84dc97a8",
				nativePart{name: "libcudnn.so.9", size: 125136, entry: "nvidia/cudnn/lib/libcudnn.so.9"},
				nativePart{name: "libcudnn_adv.so.9", size: 285226600, entry: "nvidia/cudnn/lib/libcudnn_adv.so.9"},
				nativePart{name: "libcudnn_cnn.so.9", size: 6301096, entry: "nvidia/cudnn/lib/libcudnn_cnn.so.9"},
				nativePart{name: "libcudnn_engines_precompiled.so.9", size: 547383096, entry: "nvidia/cudnn/lib/libcudnn_engines_precompiled.so.9"},
				nativePart{name: "libcudnn_engines_runtime_compiled.so.9", size: 23094328, entry: "nvidia/cudnn/lib/libcudnn_engines_runtime_compiled.so.9"},
				nativePart{name: "libcudnn_graph.so.9", size: 4439912, entry: "nvidia/cudnn/lib/libcudnn_graph.so.9"},
				nativePart{name: "libcudnn_heuristic.so.9", size: 58726712, entry: "nvidia/cudnn/lib/libcudnn_heuristic.so.9"},
				nativePart{name: "libcudnn_ops.so.9", size: 127936080, entry: "nvidia/cudnn/lib/libcudnn_ops.so.9"},
			),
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
		deps: []nativeArchive{
			wheel("nvidia_cuda_runtime_cu12-12.8.90-py3-none-win_amd64.whl",
				"packages/30/a5/a515b7600ad361ea14bfa13fb4d6687abf500adc270f19e89849c0590492/nvidia_cuda_runtime_cu12-12.8.90-py3-none-win_amd64.whl",
				944318, "c0c6027f01505bfed6c3b21ec546f69c687689aad5f1a377554bc6ca4aa993a8",
				nativePart{name: "cudart64_12.dll", size: 573952, entry: "nvidia/cuda_runtime/bin/cudart64_12.dll"},
			),
			wheel("nvidia_cublas_cu12-12.8.5.5-py3-none-win_amd64.whl",
				"packages/74/65/d9db5b0754559f6ed279c4a6cf1192dbf581f7d01e5d3d2882f577936049/nvidia_cublas_cu12-12.8.5.5-py3-none-win_amd64.whl",
				567543364, "1e272895b82946b4db6f592d9080291fb60f78c9fe253a5c71ba5ebb74864c3e",
				nativePart{name: "cublas64_12.dll", size: 113716224, entry: "nvidia/cublas/bin/cublas64_12.dll"},
				nativePart{name: "cublasLt64_12.dll", size: 674670592, entry: "nvidia/cublas/bin/cublasLt64_12.dll"},
			),
			wheel("nvidia_cuda_nvrtc_cu12-12.8.93-py3-none-win_amd64.whl",
				"packages/45/51/52a3d84baa2136cc8df15500ad731d74d3a1114d4c123e043cb608d4a32b/nvidia_cuda_nvrtc_cu12-12.8.93-py3-none-win_amd64.whl",
				73586838, "7a4b6b2904850fe78e0bd179c4b655c404d4bb799ef03ddc60804247099ae909",
				nativePart{name: "nvrtc64_120_0.dll", size: 86728192, entry: "nvidia/cuda_nvrtc/bin/nvrtc64_120_0.dll"},
				nativePart{name: "nvrtc-builtins64_128.dll", size: 6356480, entry: "nvidia/cuda_nvrtc/bin/nvrtc-builtins64_128.dll"},
			),
			wheel("nvidia_curand_cu12-10.3.9.90-py3-none-win_amd64.whl",
				"packages/b9/75/70c05b2f3ed5be3bb30b7102b6eb78e100da4bbf6944fd6725c012831cab/nvidia_curand_cu12-10.3.9.90-py3-none-win_amd64.whl",
				62765309, "f149a8ca457277da854f89cf282d6ef43176861926c7ac85b2a0fbd237c587ec",
				nativePart{name: "curand64_10.dll", size: 71955968, entry: "nvidia/curand/bin/curand64_10.dll"},
			),
			wheel("nvidia_cudnn_cu12-9.10.2.21-py3-none-win_amd64.whl",
				"packages/3d/90/0bd6e586701b3a890fd38aa71c387dab4883d619d6e5ad912ccbd05bfd67/nvidia_cudnn_cu12-9.10.2.21-py3-none-win_amd64.whl",
				692992268, "c6288de7d63e6cf62988f0923f96dc339cea362decb1bf5b3141883392a7d65e",
				nativePart{name: "cudnn64_9.dll", size: 266288, entry: "nvidia/cudnn/bin/cudnn64_9.dll"},
				nativePart{name: "cudnn_adv64_9.dll", size: 282445872, entry: "nvidia/cudnn/bin/cudnn_adv64_9.dll"},
				nativePart{name: "cudnn_cnn64_9.dll", size: 4618272, entry: "nvidia/cudnn/bin/cudnn_cnn64_9.dll"},
				nativePart{name: "cudnn_engines_precompiled64_9.dll", size: 513926688, entry: "nvidia/cudnn/bin/cudnn_engines_precompiled64_9.dll"},
				nativePart{name: "cudnn_engines_runtime_compiled64_9.dll", size: 20201008, entry: "nvidia/cudnn/bin/cudnn_engines_runtime_compiled64_9.dll"},
				nativePart{name: "cudnn_graph64_9.dll", size: 2420256, entry: "nvidia/cudnn/bin/cudnn_graph64_9.dll"},
				nativePart{name: "cudnn_heuristic64_9.dll", size: 56823328, entry: "nvidia/cudnn/bin/cudnn_heuristic64_9.dll"},
				nativePart{name: "cudnn_ops64_9.dll", size: 126508576, entry: "nvidia/cudnn/bin/cudnn_ops64_9.dll"},
			),
			{
				// cuDNN uses zlib on Windows, which the cuDNN wheel does
				// not carry.
				archive: "zlib123dllx64.zip",
				url:     "https://www.winimage.com/zLibDll/zlib123dllx64.zip",
				size:    145513, sha256: "fd324c6923aa4f45a60413665e0b68bb34a7779d0861849e02d2711ff8efb9a4",
				parts: []nativePart{{
					name: "zlibwapi.dll", size: 89088,
					sha256: "1f047faec08d9a35c304fb4a7cf13853589359a8f7cbfdd48c5d5807712dcf05",
					entry:  "dll_x64/zlibwapi.dll",
				}},
			},
		},
	},
}

// Download stages, in the order their bytes arrive.
const (
	DownloadRuntime = "runtime"
	DownloadGPU     = "gpu"
	DownloadModel   = "model"
)

// DownloadProgress is one update while a download is running: which stage
// it is in and how many bytes of the whole download are in.
type DownloadProgress struct {
	Stage       string
	Done, Total int64
}

// Download downloads a mode's model and the runtime that runs it into the
// store, telling progress how many of their bytes are in, until ctx ends.
// What came in of a file before goes on from where it stopped; each file is
// checked against its digest.
func (s Store) Download(ctx context.Context, m Mode, progress func(done, total int64)) error {
	if progress == nil {
		return s.DownloadWithProgress(ctx, m, nil)
	}
	return s.DownloadWithProgress(ctx, m, func(p DownloadProgress) {
		progress(p.Done, p.Total)
	})
}

// DownloadWithProgress is Download, telling which stage each update is for:
// the CPU runtime, the GPU runtime and its CUDA libraries, or the model.
func (s Store) DownloadWithProgress(ctx context.Context, m Mode, progress func(DownloadProgress)) error {
	md, ok := models[m]
	if !ok {
		return fmt.Errorf("stems: no model for %d stems", m)
	}
	gpu := useGPU.Load()
	lib, ok := nativeLibFor(gpu)
	if !ok {
		return ErrUnavailable
	}
	total := s.DownloadSizeFor(m, gpu)
	var done int64
	stage := DownloadRuntime
	if gpu {
		stage = DownloadGPU
	}
	report := func() {
		if progress != nil {
			progress(DownloadProgress{Stage: stage, Done: done, Total: total})
		}
	}
	reportFile := func(n int64) {
		if progress != nil {
			progress(DownloadProgress{Stage: stage, Done: done + n, Total: total})
		}
	}
	libDir := s.libDir(gpu)
	if err := os.MkdirAll(libDir, 0o755); err != nil {
		return err
	}
	// The runtime first: it is smaller, and the model is no use without it.
	for _, a := range lib.archives() {
		missing := false
		for _, p := range a.parts {
			if !partMatches(filepath.Join(libDir, p.name), p) {
				missing = true
				break
			}
		}
		if missing {
			archive := filepath.Join(libDir, ".archive")
			var err error
			for _, src := range archiveSources(a) {
				err = fetch(ctx, src, archive, a.size, a.sha256, reportFile)
				if err == nil || ctx.Err() != nil {
					break
				}
			}
			if err == nil {
				err = unpackArchive(archive, a, libDir)
			}
			os.Remove(archive)
			if err != nil {
				return err
			}
		}
		done += a.size
		report()
	}
	// Drop what another runtime left behind in this directory, while the
	// GPU runtime in its own directory stays for the next separation.
	if entries, err := os.ReadDir(libDir); err == nil {
		keep := lib.allParts()
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || keep[name] || name == ".archive" || strings.HasSuffix(name, ".part") {
				continue
			}
			os.Remove(filepath.Join(libDir, name))
		}
	}

	stage = DownloadModel
	report()
	path := s.ModelPath(m)
	if !matches(path, md.size, md.sha256) {
		var err error
		for _, src := range modelSources {
			err = fetch(ctx, src(m), path, md.size, md.sha256, reportFile)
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

var (
	// errDigest says a file came in other than the one expected.
	errDigest = errors.New("stems: the download does not match its digest")
	// errStalled says a transfer went quiet for too long.
	errStalled = errors.New("stems: the download stalled")
	// errNoRange says the server would not send part of the file.
	errNoRange = errors.New("stems: the server does not support range downloads")
)

// Tunables, which tests replace. A big file is fetched in several ranged
// requests at once, because one connection here often gets a fraction of
// the listener's bandwidth; a transfer that goes quiet for this long is
// dropped and resumed.
var (
	downloadParts   = 6
	downloadStall   = 30 * time.Second
	minParallelSize = int64(16 << 20)
	downloadClient  = newDownloadClient()
)

const maxDownloadParts = 16

func newDownloadClient() *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.DialContext = (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	tr.TLSHandshakeTimeout = 15 * time.Second
	tr.ResponseHeaderTimeout = 20 * time.Second
	tr.ExpectContinueTimeout = time.Second
	tr.MaxIdleConnsPerHost = maxDownloadParts
	return &http.Client{Transport: tr}
}

// deadline cancels a request whose body stops making progress.
type deadline struct {
	parent context.Context
	ctx    context.Context
	cancel context.CancelFunc
	timer  *time.Timer
}

func newDeadline(parent context.Context) (context.Context, *deadline) {
	ctx, cancel := context.WithCancel(parent)
	return ctx, &deadline{parent: parent, ctx: ctx, cancel: cancel, timer: time.AfterFunc(downloadStall, cancel)}
}

func (d *deadline) stop()  { d.timer.Stop(); d.cancel() }
func (d *deadline) reset() { d.timer.Reset(downloadStall) }

// stalled explains err: if the caller is still there but the request was
// canceled, it was the watchdog that gave up on a quiet transfer.
func (d *deadline) stalled(err error) error {
	if d.parent.Err() == nil && d.ctx.Err() != nil {
		return errStalled
	}
	return err
}

// matches reports whether the file at path has size bytes and sha256 digest.
func matches(path string, size int64, sha string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() == size && digest(path) == sha
}

// partMatches reports whether a runtime's library is in place. An archive
// verified against its digest does not need each of its libraries hashed
// again; those parts carry no digest of their own.
func partMatches(path string, p nativePart) bool {
	if p.sha256 != "" {
		return matches(path, p.size, p.sha256)
	}
	info, err := os.Stat(path)
	return err == nil && info.Size() == p.size
}

// archiveSources are the URLs an archive can come from, in order.
func archiveSources(a nativeArchive) []string {
	if a.url != "" {
		out := []string{a.url}
		if strings.HasPrefix(a.url, "https://github.com/") {
			for _, mirror := range githubMirrors {
				out = append(out, mirror+a.url)
			}
		}
		return out
	}
	out := make([]string, 0, len(wheelBases))
	for _, base := range wheelBases {
		out = append(out, base+a.path)
	}
	return out
}

// fetch downloads url to path, going on from what came in before when it
// can, calling got with how much of the file is in.
func fetch(ctx context.Context, url, path string, size int64, sha string, got func(int64)) error {
	if size >= minParallelSize && fileSize(path+".part") == 0 {
		err := fetchParallel(ctx, url, path, size, sha, got)
		if !errors.Is(err, errNoRange) {
			return err
		}
		removeParts(path)
	}
	return fetchSingle(ctx, url, path, size, sha, got)
}

func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return 0
	}
	return info.Size()
}

// fetchSingle downloads url through path.part in one stream, going on from
// where it stopped.
func fetchSingle(ctx context.Context, url, path string, size int64, sha string, got func(int64)) error {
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

// partSpan is a byte range of the file, end included.
type partSpan struct{ start, end int64 }

func (s partSpan) length() int64 { return s.end - s.start + 1 }

// fetchParallel fetches a big file as ranged pieces at once, each resumable
// on its own, then puts them together and checks the whole against its
// digest. If the server ignores ranges it says errNoRange before anything
// is written, and the caller falls back to one stream.
func fetchParallel(ctx context.Context, url, path string, size int64, sha string, got func(int64)) error {
	n := downloadParts
	if n > maxDownloadParts {
		n = maxDownloadParts
	}
	if n < 2 || size < 2 {
		return errNoRange
	}
	if int64(n) > size {
		n = int(size)
	}
	spans := make([]partSpan, n)
	parts := make([]string, n)
	have := make([]int64, n)
	base, rem := size/int64(n), size%int64(n)
	var off int64
	for i := range spans {
		l := base
		if int64(i) < rem {
			l++
		}
		spans[i] = partSpan{off, off + l - 1}
		off += l
		parts[i] = path + ".part" + strconv.Itoa(i)
	}

	// A piece that came in whole or part before is counted and gone on from.
	var mu sync.Mutex
	var sum int64
	for i := range parts {
		if h := fileSize(parts[i]); h > 0 && h <= spans[i].length() {
			have[i] = h
			sum += h
		} else if h > spans[i].length() {
			os.Remove(parts[i])
		}
	}
	report := func(delta int64) {
		if got == nil || delta == 0 {
			return
		}
		mu.Lock()
		sum += delta
		got(sum)
		mu.Unlock()
	}
	if got != nil && sum > 0 {
		got(sum)
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var once sync.Once
	var firstErr error
	for i := range spans {
		if have[i] == spans[i].length() {
			continue
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			part, span, start := parts[i], spans[i], have[i]
			err := fetchPart(runCtx, url, part, span, start, func(now int64) {
				delta := now - have[i]
				have[i] = now
				report(delta)
			})
			if err != nil {
				once.Do(func() { firstErr = err; cancel() })
			}
		}(i)
	}
	wg.Wait()
	if firstErr != nil {
		return firstErr
	}

	tmp := path + ".assembled"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	h := sha256.New()
	var werr error
	for _, part := range parts {
		f, err := os.Open(part)
		if err != nil {
			werr = err
			break
		}
		_, err = io.Copy(io.MultiWriter(out, h), f)
		f.Close()
		if err != nil {
			werr = err
			break
		}
	}
	if err := out.Close(); werr == nil {
		werr = err
	}
	if werr != nil {
		os.Remove(tmp)
		return werr
	}
	if hex.EncodeToString(h.Sum(nil)) != sha {
		// The pieces cannot be trusted to go on from; the next try starts over.
		os.Remove(tmp)
		removeParts(path)
		os.Remove(path + ".part")
		return errDigest
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	removeParts(path)
	os.Remove(path + ".part")
	return nil
}

// removeParts drops every piece of a parallel fetch.
func removeParts(path string) {
	for i := 0; i < maxDownloadParts; i++ {
		os.Remove(path + ".part" + strconv.Itoa(i))
	}
}

// fetchPart brings one piece up to its full length, by range, from where
// it has got, calling got with the piece's length so far.
func fetchPart(ctx context.Context, url, part string, span partSpan, have int64, got func(int64)) error {
	out, err := os.OpenFile(part, os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	if have >= span.length() {
		return nil
	}
	if _, err := out.Seek(have, io.SeekStart); err != nil {
		return err
	}
	return getRange(ctx, url, out, span.start+have, span.end, have, got)
}

// getRange appends the bytes first..end, both included, of url to out,
// which has have bytes of the piece, and reports the piece's length so far.
func getRange(ctx context.Context, url string, out io.Writer, first, end, have int64, got func(int64)) error {
	reqCtx, dl := newDeadline(ctx)
	defer dl.stop()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Range", "bytes="+strconv.FormatInt(first, 10)+"-"+strconv.FormatInt(end, 10))
	req.Header.Set("Accept-Encoding", "identity")
	res, err := downloadClient.Do(req)
	if err != nil {
		return dl.stalled(err)
	}
	defer res.Body.Close()
	dl.reset()
	if res.StatusCode == http.StatusOK {
		return errNoRange
	}
	if res.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("stems: %s: %s", url, res.Status)
	}
	if cr := res.Header.Get("Content-Range"); !strings.HasPrefix(cr, "bytes "+strconv.FormatInt(first, 10)+"-") {
		return fmt.Errorf("stems: %s: unexpected Content-Range %q", url, cr)
	}
	want := end - first + 1
	buf := make([]byte, 256<<10)
	var in int64
	for in < want {
		dl.reset()
		n, err := res.Body.Read(buf)
		if n > 0 {
			dl.reset()
			if _, werr := out.Write(buf[:n]); werr != nil {
				return werr
			}
			in += int64(n)
			have += int64(n)
			if got != nil {
				got(have)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return dl.stalled(err)
		}
	}
	if in < want {
		return io.ErrUnexpectedEOF
	}
	return nil
}

// get appends what url has from have on to out, which has have bytes of its
// size, and adds it to h.
func get(ctx context.Context, url string, out *os.File, h hash.Hash, have, size int64, got func(int64)) error {
	reqCtx, dl := newDeadline(ctx)
	defer dl.stop()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept-Encoding", "identity")
	if have > 0 {
		req.Header.Set("Range", "bytes="+strconv.FormatInt(have, 10)+"-")
	}
	res, err := downloadClient.Do(req)
	if err != nil {
		return dl.stalled(err)
	}
	defer res.Body.Close()
	dl.reset()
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
	if got != nil && have > 0 {
		got(have)
	}
	buf := make([]byte, 256<<10)
	for have < size {
		dl.reset()
		n, err := res.Body.Read(buf)
		if n > 0 {
			dl.reset()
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
			return dl.stalled(err)
		}
	}
	return nil
}

// unpackLib writes the libraries out of one archive at path into dir,
// checking each one, and leaves the archive alone.
func unpackLib(path string, f nativeFile, dir string) error {
	return unpackArchive(path, nativeArchive{archive: f.archive, size: f.archiveSize, sha256: f.archiveSHA, parts: f.parts}, dir)
}

// unpackArchive writes an archive's parts into dir, checking each one.
func unpackArchive(path string, a nativeArchive, dir string) error {
	byEntry := map[string]nativePart{}
	for _, p := range a.parts {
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
		if err == nil && (n != p.size || (p.sha256 != "" && hex.EncodeToString(h.Sum(nil)) != p.sha256)) {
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
	if strings.HasSuffix(a.archive, ".zip") || strings.HasSuffix(a.archive, ".whl") {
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
	for _, p := range a.parts {
		if !written[p.entry] {
			return fmt.Errorf("stems: %s has no %s", a.archive, p.entry)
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
