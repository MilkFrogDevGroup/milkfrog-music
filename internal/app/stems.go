//go:build !android && !ios

package app

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/player"
	"milkfrog-music/internal/stems"
)

// The stems of the song playing: htdemucs splits it into four tracks, or
// six, which the player mixes live. They are written to a scratch directory
// for the song playing and deleted when it changes or the app quits, so
// they take no room and separating is always fresh; the separation runs in
// a child process, which holds the model's memory and gives it back as it
// ends.

// stemsTask is the separation running: the song, how far it is, and how to
// stop it.
type stemsTask struct {
	ID    int64
	Mode  stems.Mode
	Phase string // what it is doing, as the pane says it
	Done  int64
	Total int64
	Err   string
	// cancel stops the download and the child process, and leaves nothing.
	cancel context.CancelFunc
	// proc is the worker child while it is running, so that stopping the
	// task kills it now instead of leaving it on the GPU after the app quits.
	mu   sync.Mutex
	proc *os.Process
}

// gpuFirstChunkTimeout is how long a GPU separation may go without finishing a
// chunk before it is treated as stuck in the graphics driver.
const gpuFirstChunkTimeout = 90 * time.Second

// stemsState is the pane's own: the separation running, the stems of the
// song, and the levels the listener set for them.
type stemsState struct {
	task   *stemsTask
	mix    *player.StemMix // the stems of the song, playing or not
	dir    string          // the scratch directory holding mix's files
	err    string          // what the last separation said, until dismissed
	gains  map[int64][]float32
	mode   stems.Mode
	scroll ui.ScrollState
}

// stemsMode is the mode the listener last chose, six stems unless the
// settings say otherwise.
func (a *app) stemsMode() stems.Mode {
	if a.settings.StemsMode == int(stems.Four) {
		return stems.Four
	}
	return stems.Six
}

func stemsRootDir() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "stems"), nil
}

// stemsTempDir makes the scratch directory a separation writes into.
func stemsTempDir() (string, error) { return os.MkdirTemp("", "milkfrog-stems-") }

// clearStaleStemsTemps deletes scratch directories a quit or a crash left.
func clearStaleStemsTemps() {
	dirs, _ := filepath.Glob(filepath.Join(os.TempDir(), "milkfrog-stems-*"))
	for _, dir := range dirs {
		os.RemoveAll(dir)
	}
}

// stemMeta is what a separated song is, beside its stems.
type stemMeta struct {
	Mode   int      `json:"mode"`
	Rate   int      `json:"rate"`
	Frames int64    `json:"frames"`
	Names  []string `json:"names"`
}

// stemsIn builds the stems of a song from the directory they are in, and
// reports whether they are there and whole.
func stemsIn(id int64, dir string) (*player.StemMix, bool) {
	b, err := os.ReadFile(filepath.Join(dir, "meta.json"))
	if err != nil {
		return nil, false
	}
	var meta stemMeta
	if json.Unmarshal(b, &meta) != nil || meta.Rate <= 0 || meta.Frames <= 0 || len(meta.Names) == 0 {
		return nil, false
	}
	names, paths := make([]string, len(meta.Names)), make([]string, len(meta.Names))
	for i, name := range meta.Names {
		path := filepath.Join(dir, name+".wav")
		if st, err := os.Stat(path); err != nil || st.Size() < 44 {
			return nil, false
		}
		names[i], paths[i] = name, path
	}
	mix := player.NewStemMix(id, meta.Rate, meta.Frames, stemNames(meta.Names), paths)
	return mix, true
}

// stemNames names the stems as the listener reads them.
func stemNames(names []string) []string {
	out := make([]string, len(names))
	for i, name := range names {
		switch name {
		case "drums":
			out[i] = "鼓"
		case "bass":
			out[i] = "贝斯"
		case "other":
			out[i] = "其他"
		case "vocals":
			out[i] = "人声"
		case "guitar":
			out[i] = "吉他"
		case "piano":
			out[i] = "钢琴"
		default:
			out[i] = name
		}
	}
	return out
}

// stemsGPU reports whether a separation should run on the GPU: the
// listener chose it, and it is the NVIDIA driver that makes CUDA possible.
func (a *app) stemsGPU() bool {
	return stems.GPUReady() && a.settings.StemsGPU
}

// stemsAvailable reports whether this build and platform can separate songs.
func (a *app) stemsAvailable() bool { return stems.Available() }

// stemsGPUProbe reports whether this machine can separate on the GPU; tests
// swap it out to stand in for an NVIDIA driver.
var stemsGPUProbe = stems.GPUReady

// stemsGPUReady reports whether this machine can separate on the GPU.
func (a *app) stemsGPUReady() bool { return stemsGPUProbe() }

// stemsModelReady reports whether the model and the runtime that runs it
// are installed, looking without reading the model.
func (a *app) stemsModelReady() bool {
	root, err := stemsRootDir()
	if err != nil {
		return false
	}
	return stems.Store{Root: root}.Present(a.stemsMode(), a.stemsGPU())
}

// stemsDownloadSize is what a first separation of a mode downloads: the
// model and the selected runtime's archives.
func (a *app) stemsDownloadSize(m stems.Mode) int64 {
	root, err := stemsRootDir()
	if err != nil {
		return 0
	}
	return stems.Store{Root: root}.DownloadSizeFor(m, a.stemsGPU())
}

// stemsSync hears that the song changed: the stems of another song are
// put away, and a separation of it, which the listener left, stops.
func (a *app) stemsSync() {
	cur := a.pl.Current()
	id := int64(0)
	if cur != nil {
		id = cur.ID
	}
	if a.stems.mix != nil && a.stems.mix.TrackID != id {
		a.dropStems()
	}
	if a.stems.task != nil && a.stems.task.ID != id {
		a.cancelStems()
	}
}

// cancelStems stops the separation running, if one is.
func (a *app) cancelStems() {
	if t := a.stems.task; t != nil {
		if t.cancel != nil {
			t.cancel()
		}
		t.kill()
		a.stems.task = nil
		a.stems.err = "已取消"
	}
}

// setProc remembers the running worker, or forgets it when it has exited.
func (t *stemsTask) setProc(p *os.Process) {
	t.mu.Lock()
	t.proc = p
	t.mu.Unlock()
}

// kill ends the running worker without waiting for its progress to stop.
// Windows does not end a child process when its parent goes away, so a GPU
// worker left behind would keep the card busy for the next separation.
func (t *stemsTask) kill() {
	t.mu.Lock()
	p := t.proc
	t.mu.Unlock()
	if p != nil {
		_ = p.Kill()
	}
}

// startStems separates the song into stems, downloading the model first if
// it is not here, and plays them as they are done.
func (a *app) startStems(tr netease.Track, m stems.Mode) {
	if a.stems.task != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := &stemsTask{ID: tr.ID, Mode: m, Phase: "准备中", cancel: cancel}
	a.stems.task, a.stems.err = task, ""
	go a.separateStems(ctx, task, tr, m)
}

// onMain runs fn on the main thread and waits for it, or runs it here when
// there is no window, as in tests.
func (a *app) onMain(fn func()) {
	if a.win == nil {
		fn()
		return
	}
	done := make(chan struct{})
	a.win.Update(func() {
		fn()
		a.redraw()
		close(done)
	})
	<-done
}

// separateStems makes the stems of one song in the background.
func (a *app) separateStems(ctx context.Context, task *stemsTask, tr netease.Track, m stems.Mode) {
	fail := func(err error) {
		a.onMain(func() {
			if a.stems.task == task {
				a.stems.task = nil
			}
			if ctx.Err() == nil {
				a.stems.err = err.Error()
			}
			a.redraw()
		})
	}
	root, err := stemsRootDir()
	if err != nil {
		fail(err)
		return
	}
	// The GPU runtime is a different download, and the worker a different
	// process: both need the choice before anything is checked or fetched.
	var gpu bool
	a.onMain(func() { gpu = a.stemsGPU() })
	stems.UseGPU(gpu)
	store := stems.Store{Root: root}
	if !store.Installed(m) {
		a.onMain(func() { task.Phase = "下载运行时" })
		err := store.DownloadWithProgress(ctx, m, func(p stems.DownloadProgress) {
			phase := "下载模型"
			switch p.Stage {
			case stems.DownloadRuntime:
				phase = "下载运行时"
			case stems.DownloadGPU:
				phase = "下载显卡组件"
			}
			a.onMain(func() {
				task.Phase, task.Done, task.Total = phase, p.Done, p.Total
			})
		})
		if err != nil {
			fail(err)
			return
		}
	}
	dir, err := stemsTempDir()
	if err != nil {
		fail(err)
		return
	}
	// The song is decoded here, in the app: what comes out is the mix the
	// child separates, at the rate the model takes.
	input := filepath.Join(dir, "mix.f32")
	var src stems.Source
	var closeSrc func()
	a.onMain(func() {
		src, closeSrc, err = a.stemSource(tr)
	})
	if err != nil {
		removeStems(dir)
		fail(err)
		return
	}
	defer closeSrc()
	a.onMain(func() { task.Phase, task.Done, task.Total = "解码", 0, 0 })
	frames, err := stems.WriteMix(input, src, func(got int64) {
		a.onMain(func() { task.Done, task.Total = got, 0 })
	})
	if err != nil {
		removeStems(dir)
		fail(err)
		return
	}
	if err := a.runStemsWorker(ctx, task, root, dir, input, frames, m, gpu); err != nil {
		removeStems(dir)
		fail(err)
		return
	}
	os.Remove(input)
	if err := writeStemMeta(dir, m, frames); err != nil {
		removeStems(dir)
		fail(err)
		return
	}
	mix, ok := stemsIn(tr.ID, dir)
	if !ok {
		removeStems(dir)
		fail(errors.New("分轨没有写出完整的文件"))
		return
	}
	a.onMain(func() {
		if a.stems.task == task {
			a.stems.task = nil
		}
		a.stems.mix, a.stems.dir = mix, dir
		a.applyStemGains(mix)
		a.pl.SetStemMix(mix)
		a.redraw()
	})
}

// stemSource opens what the song is, to decode apart from what plays.
func (a *app) stemSource(tr netease.Track) (stems.Source, func(), error) {
	if cur := a.pl.Current(); cur == nil || cur.ID != tr.ID {
		return nil, nil, errors.New("这首歌已经不在播放")
	}
	if tr.ID < 0 && a.pl.LocalAudio != nil {
		f, _, err := a.pl.LocalAudio(context.Background(), tr.ID)
		if err != nil {
			return nil, nil, errors.New("打不开这首歌的文件")
		}
		dec, _, err := audio.NewDecoder(f)
		if err != nil {
			f.Close()
			return nil, nil, errors.New("这首歌的文件解不开")
		}
		return dec, func() { f.Close() }, nil
	}
	au, err := a.pl.OpenAudio()
	if err != nil {
		return nil, nil, errors.New("先播放一下这首歌，再分轨")
	}
	return au, func() { au.Close() }, nil
}

// stemsWorkerMessage is what the child says as it works.
type stemsWorkerMessage struct {
	Chunk    int  `json:"chunk"`
	Chunks   int  `json:"chunks"`
	Done     bool `json:"done"`
	Fallback bool `json:"fallback"`
}

// runStemsWorker runs the separation in a child process, which holds the
// model's memory rather than the app, and reads how far it is.
func (a *app) runStemsWorker(ctx context.Context, task *stemsTask, root, dir, input string, frames int64, m stems.Mode, gpu bool) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, exe, "stems-worker",
		"-root", root, "-mode", strconv.Itoa(int(m)),
		"-input", input, "-frames", strconv.FormatInt(frames, 10), "-out", dir,
		// A bool flag takes its value in the same argument: "-gpu", "false"
		// would turn the GPU on, since "-gpu" alone means true.
		"-gpu="+strconv.FormatBool(gpu))
	// The CUDA provider and the driver's libraries are found beside the
	// runtime, or on the library path. Both runtime variants are put on
	// it, since a CUDA failure may fall back to the CPU one.
	libs := filepath.Join(root, "lib") + string(os.PathListSeparator) + filepath.Join(root, "lib", "gpu")
	switch runtime.GOOS {
	case "windows":
		cmd.Env = append(os.Environ(), "PATH="+libs+string(os.PathListSeparator)+os.Getenv("PATH"))
	case "linux":
		cmd.Env = append(os.Environ(), "LD_LIBRARY_PATH="+libs+string(os.PathListSeparator)+os.Getenv("LD_LIBRARY_PATH"))
	default:
		cmd.Env = os.Environ()
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	a.onMain(func() { task.Phase, task.Done, task.Total = "加载模型", 0, 0 })
	if err := cmd.Start(); err != nil {
		return err
	}
	task.setProc(cmd.Process)
	defer task.setProc(nil)
	if ctx.Err() != nil {
		_ = cmd.Process.Kill()
	}
	// A CUDA call that hangs cannot be interrupted from inside the worker.
	// If no chunk finishes in time the parent stops the worker, so turning
	// the GPU switch off can always bring the CPU path back.
	var stalled atomic.Bool
	var watchdog *time.Timer
	if gpu {
		watchdog = time.AfterFunc(gpuFirstChunkTimeout, func() {
			stalled.Store(true)
			_ = cmd.Process.Kill()
		})
		defer watchdog.Stop()
	}
	sc := bufio.NewScanner(out)
	for sc.Scan() {
		var msg stemsWorkerMessage
		if json.Unmarshal(sc.Bytes(), &msg) != nil {
			continue
		}
		if msg.Fallback {
			// CUDA is not there, or cannot run: the next song should not
			// fetch it again.
			a.onMain(func() {
				a.settings.StemsGPU = false
				a.settings.save()
				a.toast = "CUDA 用不了，已改用 CPU"
			})
			continue
		}
		if msg.Chunks <= 0 {
			continue
		}
		if msg.Chunk > 0 && watchdog != nil {
			watchdog.Stop()
		}
		done, total := int64(msg.Chunk), int64(msg.Chunks)
		a.onMain(func() { task.Phase, task.Done, task.Total = "分离", done, total })
	}
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if stalled.Load() {
		return errors.New("GPU 加速长时间没有结果，已停止：请更新 NVIDIA 显卡驱动，或关闭 GPU 加速改用 CPU")
	}
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("分离失败：%s", firstLine(msg))
		}
		return fmt.Errorf("分离失败：%v", err)
	}
	return nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func writeStemMeta(dir string, m stems.Mode, frames int64) error {
	meta := stemMeta{Mode: int(m), Rate: stems.SampleRate, Frames: frames, Names: m.Names()}
	b, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "meta.json"), b, 0o644)
}

// removeStems deletes a song's stems, all of the ones it failed to make.
func removeStems(dir string) { os.RemoveAll(dir) }

// dropStems puts away the stems of the song that was playing: it stops
// playing them and deletes their scratch directory, so nothing is kept
// for a next time.
func (a *app) dropStems() {
	if a.pl != nil {
		a.pl.SetStemMix(nil)
	}
	a.stems.mix = nil
	if dir := a.stems.dir; dir != "" {
		removeStems(dir)
		a.stems.dir = ""
	}
}

// stemsOn reports whether what plays is the song's stems.
func (a *app) stemsOn() bool { return a.pl != nil && a.pl.StemsPlaying() }

// setStemsOn plays the stems of the song, or the song itself again.
func (a *app) setStemsOn(on bool) {
	if a.pl == nil {
		return
	}
	if !on {
		a.pl.SetStemMix(nil)
		return
	}
	if mix := a.stems.mix; mix != nil {
		a.applyStemGains(mix)
		a.pl.SetStemMix(mix)
	}
}

// applyStemGains sets the levels the listener left this song's stems at.
func (a *app) applyStemGains(mix *player.StemMix) {
	for i, g := range a.stems.gains[mix.TrackID] {
		mix.SetGain(i, float64(g))
	}
}

// rememberStemGain keeps the levels of a song's stems across separations.
func (a *app) rememberStemGain(mix *player.StemMix, i int, g float32) {
	if a.stems.gains == nil {
		a.stems.gains = map[int64][]float32{}
	}
	gains := a.stems.gains[mix.TrackID]
	if gains == nil {
		gains = make([]float32, len(mix.Paths))
		for j := range gains {
			gains[j] = 1
		}
	}
	if i < len(gains) {
		gains[i] = g
	}
	a.stems.gains[mix.TrackID] = gains
}
