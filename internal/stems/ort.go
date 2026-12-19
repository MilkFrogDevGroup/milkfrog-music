//go:build !android && !ios

package stems

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

// The functions of OrtApi this package calls, from their offsets in
// onnxruntime_c_api.h of the runtime it ships (1.28): the table holds 424
// pointers, at index = offset/8. GetDimensionsCount and GetTensorElementType
// are not among them: they return garbage on this build.
const (
	idxGetErrorMessage        = 2
	idxCreateEnv              = 3
	idxCreateSession          = 7
	idxRun                    = 9
	idxCreateSessionOptions   = 10
	idxSetGraphOptimization   = 23
	idxSetIntraOpNumThreads   = 24
	idxCreateTensorWithData   = 49
	idxGetTensorMutableData   = 51
	idxCreateCpuMemoryInfo    = 69
	idxReleaseEnv             = 92
	idxReleaseStatus          = 93
	idxReleaseMemoryInfo      = 94
	idxReleaseSession         = 95
	idxReleaseValue           = 96
	idxReleaseSessionOptions  = 100
	idxAppendCUDAV2           = 204
	idxCreateCUDAOptions      = 205
	idxUpdateCUDAOptions      = 206
	idxReleaseCUDAOptions     = 208
	ortAPIVersion             = 28
	ortLoggingLevelError      = 3
	ortEnableAll              = 99 // OrtGraphOptimizationLevel
	ortTensorElementTypeFloat = 1
	ortArenaAllocator         = 1 // OrtAllocatorType
	ortMemTypeDefault         = 0 // OrtMemType
)

// The C API's functions, registered once at the slots above.
var ort struct {
	createEnv            func(int32, *byte, *uintptr) uintptr
	createSessionOptions func(*uintptr) uintptr
	setGraphOptimization func(uintptr, int32) uintptr
	setIntraOpNumThreads func(uintptr, int32) uintptr
	createSession        func(uintptr, *ortChar, uintptr, *uintptr) uintptr
	createCpuMemoryInfo  func(int32, int32, *uintptr) uintptr
	createTensorWithData func(uintptr, unsafe.Pointer, uintptr, *int64, uintptr, int32, *uintptr) uintptr
	run                  func(uintptr, uintptr, **byte, *uintptr, uintptr, **byte, uintptr, *uintptr) uintptr
	getTensorMutableData func(uintptr, *unsafe.Pointer) uintptr
	releaseValue         func(uintptr)
	releaseMemoryInfo    func(uintptr)
	releaseSession       func(uintptr)
	releaseSessionOption func(uintptr)
	releaseEnv           func(uintptr)
	getErrorMessage      func(uintptr) *byte
	releaseStatus        func(uintptr)
	appendCUDAV2         func(uintptr, uintptr) uintptr
	createCUDAOptions    func(*uintptr) uintptr
	updateCUDAOptions    func(uintptr, **byte, **byte, uintptr) uintptr
	releaseCUDAOptions   func(uintptr)
}

var (
	ortMu  sync.Mutex
	ortAt  string
	ortErr error
)

// errCUDA says the CUDA provider could not be set up: the runtime, or the
// driver and its libraries, is not what it wants. A separation goes on
// with the CPU runtime when it meets one.
var errCUDA = errors.New("stems: CUDA")

// loadORT loads ONNX Runtime at path, once per path: the library stays for
// the process, as a session and the environment it makes use it. Loading
// another path, as a fallback from CUDA to the CPU runtime, makes the
// slots the new library's.
func loadORT(path string) error {
	ortMu.Lock()
	defer ortMu.Unlock()
	if path == ortAt {
		return ortErr
	}
	ortAt, ortErr = path, loadORTSlots(path)
	return ortErr
}

// resetORT makes the next loadORT read the library at its path anew, for a
// runtime that changed beneath it.
func resetORT() {
	ortMu.Lock()
	ortAt = ""
	ortMu.Unlock()
}

func loadORTSlots(path string) error {
	prepareLibraryDir(filepath.Dir(path))
	h, err := openLibrary(path)
	if err != nil {
		return fmt.Errorf("stems: loading %s: %w", filepath.Base(path), err)
	}
	sym, err := librarySymbol(h, "OrtGetApiBase")
	if err != nil || sym == 0 {
		return fmt.Errorf("stems: %s has no OrtGetApiBase", filepath.Base(path))
	}
	var getBase func() unsafe.Pointer
	purego.RegisterFunc(&getBase, sym)
	base := getBase()
	if base == nil {
		return fmt.Errorf("stems: %s has no API", filepath.Base(path))
	}
	// OrtApiBase is GetApi, then GetVersionString.
	ptrs := (*[2]uintptr)(base)
	var getAPI func(uint32) unsafe.Pointer
	purego.RegisterFunc(&getAPI, ptrs[0])
	api := getAPI(ortAPIVersion)
	if api == nil {
		return fmt.Errorf("stems: %s has no API version %d", filepath.Base(path), ortAPIVersion)
	}
	at := func(i int) uintptr {
		return *(*uintptr)(unsafe.Add(api, uintptr(i)*unsafe.Sizeof(uintptr(0))))
	}
	for i, fn := range map[int]any{
		idxCreateEnv:             &ort.createEnv,
		idxCreateSessionOptions:  &ort.createSessionOptions,
		idxSetGraphOptimization:  &ort.setGraphOptimization,
		idxSetIntraOpNumThreads:  &ort.setIntraOpNumThreads,
		idxCreateSession:         &ort.createSession,
		idxCreateCpuMemoryInfo:   &ort.createCpuMemoryInfo,
		idxCreateTensorWithData:  &ort.createTensorWithData,
		idxRun:                   &ort.run,
		idxGetTensorMutableData:  &ort.getTensorMutableData,
		idxReleaseValue:          &ort.releaseValue,
		idxReleaseMemoryInfo:     &ort.releaseMemoryInfo,
		idxReleaseSession:        &ort.releaseSession,
		idxReleaseSessionOptions: &ort.releaseSessionOption,
		idxReleaseEnv:            &ort.releaseEnv,
		idxGetErrorMessage:       &ort.getErrorMessage,
		idxReleaseStatus:         &ort.releaseStatus,
		idxAppendCUDAV2:          &ort.appendCUDAV2,
		idxCreateCUDAOptions:     &ort.createCUDAOptions,
		idxUpdateCUDAOptions:     &ort.updateCUDAOptions,
		idxReleaseCUDAOptions:    &ort.releaseCUDAOptions,
	} {
		if p := at(i); p != 0 {
			purego.RegisterFunc(fn, p)
		}
	}
	return nil
}

// A session separates chunks with one model, until release.
type session struct {
	env, options, sess, info uintptr
	in, out                  []byte // the tensor names, NUL-terminated
	cuda                     bool
}

// newSession loads the model at model with ONNX Runtime at lib, with
// threads of its own for the operators the runtime runs. With cuda, the
// session runs on the GPU through the runtime's CUDA provider, and an
// error it cannot do so wraps errCUDA.
func newSession(lib, model string, threads int32, cuda bool) (*session, error) {
	if err := loadORT(lib); err != nil {
		if cuda {
			return nil, fmt.Errorf("%w: %v", errCUDA, err)
		}
		return nil, err
	}
	s := &session{
		in:   append([]byte("mix"), 0),
		out:  append([]byte("stems"), 0),
		cuda: cuda,
	}
	if err := s.check("creating the environment", ort.createEnv(ortLoggingLevelError, cstring("milkfrog-music"), &s.env)); err != nil {
		s.release()
		return nil, s.wrapCUDA(err)
	}
	ok := false
	defer func() {
		if !ok {
			s.release()
		}
	}()
	if err := s.check("creating the session options", ort.createSessionOptions(&s.options)); err != nil {
		return nil, s.wrapCUDA(err)
	}
	if err := s.check("setting graph optimization", ort.setGraphOptimization(s.options, ortEnableAll)); err != nil {
		return nil, s.wrapCUDA(err)
	}
	if err := s.check("setting threads", ort.setIntraOpNumThreads(s.options, threads)); err != nil {
		return nil, s.wrapCUDA(err)
	}
	if cuda {
		if err := s.addCUDA(); err != nil {
			return nil, err
		}
	}
	modelPath := ortPath(model)
	if modelPath == nil {
		return nil, s.wrapCUDA(errors.New("stems: the model path cannot be passed to ONNX Runtime"))
	}
	err := s.check("loading the model", ort.createSession(s.env, modelPath, s.options, &s.sess))
	runtime.KeepAlive(modelPath)
	if err != nil {
		return nil, s.wrapCUDA(err)
	}
	// CreateTensorWithDataAsOrtValue describes where the caller's buffer
	// lives through an OrtMemoryInfo, not an OrtAllocator. Passing the
	// allocator there fails at the first chunk on Windows ("bad allocation").
	if err := s.check("creating the CPU memory info", ort.createCpuMemoryInfo(ortArenaAllocator, ortMemTypeDefault, &s.info)); err != nil {
		return nil, s.wrapCUDA(err)
	}
	ok = true
	return s, nil
}

// addCUDA puts the CUDA provider first in the session's list, on the first
// device.
func (s *session) addCUDA() error {
	if ort.createCUDAOptions == nil || ort.updateCUDAOptions == nil || ort.appendCUDAV2 == nil {
		return fmt.Errorf("%w: the runtime has no CUDA provider", errCUDA)
	}
	wrap := func(what string, st uintptr) error {
		if err := s.check(what, st); err != nil {
			return fmt.Errorf("%w: %v", errCUDA, err)
		}
		return nil
	}
	var opts uintptr
	if err := wrap("creating the CUDA options", ort.createCUDAOptions(&opts)); err != nil {
		return err
	}
	if ort.releaseCUDAOptions != nil {
		defer ort.releaseCUDAOptions(opts)
	}
	// The default EXHAUSTIVE cuDNN search benchmarks every convolution
	// algorithm on the first chunk of every new session, which can make the
	// first run look much slower on the GPU than on the CPU. HEURISTIC picks
	// an algorithm by cost model instead and leaves the benchmark out.
	//
	// In NCHW, HEURISTIC picks a zero-workspace DGRAD engine for the inverse
	// STFT's transposed convolution that kept an RTX 3060 at 100% for minutes
	// on the first chunk. NHWC makes cuDNN pick a tensor-core engine for it
	// instead. Those engines want large workspaces: grow the arena only by
	// what is asked for, and keep it within 5 GiB, rather than doubling it
	// past a 6 GB card. With TF32 off they also run about four times faster
	// than the default options, and keep all of float32's precision.
	keys := []*byte{
		cstring("device_id"),
		cstring("cudnn_conv_algo_search"),
		cstring("prefer_nhwc"),
		cstring("arena_extend_strategy"),
		cstring("gpu_mem_limit"),
		cstring("use_tf32"),
	}
	values := []*byte{
		cstring("0"),
		cstring("HEURISTIC"),
		cstring("1"),
		cstring("kSameAsRequested"),
		cstring("5368709120"),
		cstring("0"),
	}
	if err := wrap("setting the CUDA options", ort.updateCUDAOptions(opts, &keys[0], &values[0], uintptr(len(keys)))); err != nil {
		return err
	}
	return wrap("adding the CUDA provider", ort.appendCUDAV2(s.options, opts))
}

// check turns a status the runtime returned into an error, if it is one.
func (s *session) check(what string, status uintptr) error {
	if status == 0 {
		return nil
	}
	msg := goString(ort.getErrorMessage(status))
	if msg == "" {
		msg = "unknown error"
	}
	ort.releaseStatus(status)
	return fmt.Errorf("stems: %s: %s", what, msg)
}

// wrapCUDA marks a session error as a CUDA failure, so that a separation
// falls back to the CPU runtime when the GPU cannot run the model.
func (s *session) wrapCUDA(err error) error {
	if err != nil && s.cuda {
		return fmt.Errorf("%w: %v", errCUDA, err)
	}
	return err
}

// run separates one chunk: mix is channel-major stereo, SegmentFrames of
// the left then of the right, and out gets the stems the same way, the
// model's own order.
func (s *session) run(out, mix []float32) error {
	shape := [3]int64{1, 2, SegmentFrames}
	var in uintptr
	st := ort.createTensorWithData(s.info, unsafe.Pointer(&mix[0]), uintptr(len(mix))*4,
		&shape[0], 3, ortTensorElementTypeFloat, &in)
	if err := s.check("creating the input", st); err != nil {
		return s.wrapCUDA(err)
	}
	defer ort.releaseValue(in)

	inName := [1]*byte{&s.in[0]}
	outName := [1]*byte{&s.out[0]}
	var val uintptr
	st = ort.run(s.sess, 0, &inName[0], &in, 1, &outName[0], 1, &val)
	if err := s.check("separating", st); err != nil {
		return s.wrapCUDA(err)
	}
	defer ort.releaseValue(val)

	var data unsafe.Pointer
	if err := s.check("reading the output", ort.getTensorMutableData(val, &data)); err != nil {
		return s.wrapCUDA(err)
	}
	copy(out, unsafe.Slice((*float32)(data), len(out)))
	return nil
}

// release frees what the session holds, in the order the runtime wants.
func (s *session) release() {
	if s.sess != 0 {
		ort.releaseSession(s.sess)
		s.sess = 0
	}
	if s.options != 0 {
		ort.releaseSessionOption(s.options)
		s.options = 0
	}
	if s.info != 0 {
		ort.releaseMemoryInfo(s.info)
		s.info = 0
	}
	if s.env != 0 {
		ort.releaseEnv(s.env)
		s.env = 0
	}
}

// A cstring is a C string of a Go string, alive while the call reads it.
func cstring(s string) (p *byte) {
	b := append([]byte(s), 0)
	return &b[0]
}

// goString copies the C string at p.
func goString(p *byte) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// Available reports whether there is ONNX Runtime for this platform, to
// download.
func Available() bool {
	_, ok := nativeLib()
	return ok
}

// useGPU says the GPU runtime is the one to download and run, where the
// platform has one.
var useGPU atomic.Bool

// fellBack says a separation asked for the GPU and had to use the CPU.
var fellBack atomic.Bool

// FellBack reports whether a separation in this process fell back to the
// CPU from the GPU.
func FellBack() bool { return fellBack.Load() }

// UseGPU chooses the GPU runtime for this process, or the CPU one.
func UseGPU(on bool) { useGPU.Store(on) }

// GPUAvailable reports whether this platform has a CUDA build of the
// runtime.
func GPUAvailable() bool {
	_, ok := gpuLibFiles[platform()]
	return ok
}

// GPUReady reports whether this machine can run the CUDA build: the
// platform has one, and an NVIDIA driver is installed. The driver is what
// supplies nvcuda and libcuda; the CUDA libraries come with the runtime.
func GPUReady() bool {
	return GPUAvailable() && nvidiaDriver()
}

// nativeLib is this platform's runtime, from the manifest: the CUDA build
// when one is asked for and there is one, else the CPU one.
func nativeLib() (nativeFile, bool) { return nativeLibFor(useGPU.Load()) }

// nativeLibFor is nativeLib for the CPU runtime, or the GPU one.
func nativeLibFor(gpu bool) (nativeFile, bool) {
	if gpu {
		if f, ok := gpuLibFiles[platform()]; ok {
			return f, true
		}
	}
	f, ok := libFiles[platform()]
	return f, ok
}

// threads is how many threads the runtime runs with: up to eight, since the
// rest of the cores stay for the app, and it gains little past that.
func threads() int32 { return int32(min(8, runtime.NumCPU())) }
