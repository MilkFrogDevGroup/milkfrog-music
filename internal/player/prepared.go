package player

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log"
	"os"
	"sync"
	"time"

	"milkfrog-music/internal/loudness"
	"milkfrog-music/internal/netease"
)

// preparedSource owns exactly one download. Its root is never handed to audio;
// playback, transition and analysis each lease an independent decoder instead.
// Only the last lease may close the root and cancel the shared download.
type preparedSource struct {
	statusMu      sync.Mutex
	status        string
	statusChanged func()

	background       context.Context
	cancelBackground context.CancelFunc
	mu               sync.Mutex
	refs             int
	ctx              context.Context
	cancel           context.CancelFunc
	promoted         chan struct{}
	promoteOnce      sync.Once
	ready            chan struct{}
	root             stream
	info             *netease.Stream
	err              error
	duration         int64
	measured         chan struct{}
	measureCancel    context.CancelFunc
	result           loudness.Result
	measureErr       error
}

func newPreparedSource(gate *download, duration int64, normalize bool, store *loudness.Store, open func(context.Context, func(string)) (*netease.Stream, stream, error)) *preparedSource {
	ctx, cancel := context.WithCancel(context.Background())
	measureCtx, measureCancel := context.WithCancel(ctx)
	background, cancelBackground := context.WithCancel(ctx)
	s := &preparedSource{refs: 1, ctx: ctx, cancel: cancel, background: background, cancelBackground: cancelBackground, promoted: make(chan struct{}), ready: make(chan struct{}), measured: make(chan struct{}), duration: duration, measureCancel: measureCancel}
	go func() {
		if gate != nil {
			// A manual skip promotes this slot and no longer waits for the old song.
			waitCtx, stop := context.WithCancel(ctx)
			done := make(chan struct{})
			go func() { _ = gate.complete(waitCtx); close(done) }()
			select {
			case <-done:
			case <-s.promoted:
			case <-ctx.Done():
			}
			stop()
		}
		var info *netease.Stream
		var root stream
		err := ctx.Err()
		if err == nil {
			info, root, err = open(ctx, s.report)
		}
		s.mu.Lock()
		if s.refs == 0 {
			if root != nil {
				root.Close()
				root = nil
			}
			err = context.Canceled
		}
		s.info, s.root, s.err = info, root, err
		close(s.ready)
		s.mu.Unlock()
		if normalize {
			if s.retain() {
				jobCtx, stop := context.WithTimeout(measureCtx, hearFor)
				r, e := s.measure(jobCtx, store)
				stop()
				s.result, s.measureErr = r, e
				close(s.measured)
				s.release()
			} else {
				s.measureErr = context.Canceled
				close(s.measured)
			}
		} else {
			s.measureErr = errors.New("normalization disabled")
			close(s.measured)
		}
	}()
	return s
}

// A preload remembers its phase even before it has a foreground listener.
func (s *preparedSource) report(status string) {
	s.statusMu.Lock()
	if s.status == status {
		s.statusMu.Unlock()
		return
	}
	s.status = status
	changed := s.statusChanged
	s.statusMu.Unlock()
	if changed != nil {
		changed()
	}
}

func (s *preparedSource) watchStatus(changed func()) {
	s.statusMu.Lock()
	s.statusChanged = changed
	s.statusMu.Unlock()
}

func (s *preparedSource) currentStatus() string {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	return s.status
}

// A failed preload is not a reusable source: selecting it gets a fresh attempt.
func (s *preparedSource) failed() bool {
	select {
	case <-s.ready:
		return s.err != nil
	default:
		return false
	}
}

func (s *preparedSource) promote() { s.promoteOnce.Do(func() { close(s.promoted) }) }
func (s *preparedSource) retain() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.refs == 0 {
		return false
	}
	s.refs++
	return true
}
func (s *preparedSource) release() {
	s.mu.Lock()
	s.refs--
	if s.refs == 0 {
		s.cancel()
		s.measureCancel()
		if s.root != nil {
			s.root.Close()
		}
	}
	s.mu.Unlock()
}
func (s *preparedSource) abandon() { s.cancelBackground(); s.measureCancel(); s.release() }
func (s *preparedSource) wait(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-s.ready:
		return s.err
	}
}

// lease transfers one retained source reference to the returned decoder.
func (s *preparedSource) lease(ctx context.Context) (*netease.Stream, stream, error) {
	if !s.retain() {
		return nil, nil, context.Canceled
	}
	if err := s.wait(ctx); err != nil {
		s.release()
		return nil, nil, err
	}
	dl, _ := s.root.source()
	decoder, err := openShared(dl, s.duration)
	if err != nil {
		s.release()
		return nil, nil, &playbackStageError{"decoder-lease", err}
	}
	switch d := decoder.(type) {
	case *mp3Stream:
		d.spec = newSpectrum(d.rate, d.frames)
	case *flacStream:
		d.spec = newSpectrum(d.SampleRate(), d.Len())
	case interface{ enableSpectrum() }:
		d.enableSpectrum()
	}
	return s.info, &sourceStream{stream: decoder, owner: s}, nil
}

func (s *preparedSource) completedLease(ctx context.Context) (stream, error) {
	if !s.retain() {
		return nil, context.Canceled
	}
	defer s.release()
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	dl, _ := s.root.source()
	if err := dl.complete(ctx); err != nil {
		return nil, err
	}
	if !s.retain() {
		return nil, context.Canceled
	}
	dec, err := openShared(dl, s.duration)
	if err != nil {
		s.release()
		return nil, err
	}
	return &sourceStream{stream: dec, owner: s}, nil
}

type sourceStream struct {
	stream
	owner *preparedSource
	once  sync.Once
}

func (s *sourceStream) Close() error {
	var err error
	s.once.Do(func() { err = s.stream.Close(); s.owner.release() })
	return err
}
func streamOwner(s stream) *preparedSource {
	if s, ok := s.(*sourceStream); ok {
		return s.owner
	}
	return nil
}

// complete waits only for download completion. Cancellation wakes this waiter,
// not the download or any other reader. No analyzer reads a partial download.
func (d *download) complete(ctx context.Context) error {
	wake := context.AfterFunc(ctx, func() { d.mu.Lock(); d.cond.Broadcast(); d.mu.Unlock() })
	defer wake()
	d.mu.Lock()
	defer d.mu.Unlock()
	for !d.done && ctx.Err() == nil {
		d.cond.Wait()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if d.err != nil {
		return d.err
	}
	if d.n == 0 || d.size > 0 && d.n != d.size {
		return io.ErrUnexpectedEOF
	}
	return nil
}
func (d *download) digest(ctx context.Context) (string, error) {
	if err := d.complete(ctx); err != nil {
		return "", err
	}
	hash := sha256.New()
	buf := make([]byte, 64<<10)
	for off := int64(0); ; {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		d.mu.Lock()
		n, err := d.readAt(buf, off)
		d.mu.Unlock()
		if n > 0 {
			_, _ = hash.Write(buf[:n])
			off += int64(n)
		}
		if err != nil && err != io.EOF {
			return "", err
		}
		if n == 0 {
			break
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

var errLoudnessFragment = errors.New("loudness: source is shorter than complete track")

func (s *preparedSource) measure(ctx context.Context, store *loudness.Store) (loudness.Result, error) {
	if s.err != nil {
		return loudness.Result{}, s.err
	}
	dl, _ := s.root.source()
	digest, err := dl.digest(ctx)
	if err != nil {
		return loudness.Result{}, err
	}
	// A clean EOF of a preview/short fragment is not a whole song. Allow
	// small metadata/encoder-padding differences, but otherwise fall back.
	frames, err := encodedFrames(ctx, s.root)
	if err != nil {
		return loudness.Result{}, err
	}
	actual := float64(frames) / float64(s.root.SampleRate())
	expected := float64(s.duration) / 1000
	if expected > 0 && actual+max(2, expected*.02) < expected {
		return loudness.Result{}, errLoudnessFragment
	}
	if r, ok := store.Get(digest); ok {
		loudLog("cache hit content=%s", digest[:12])
		return r, nil
	}
	// Fully downloaded bytes cannot block on the network; cancellation checks
	// between chunks stop only this decoder, never close the root download.
	decoder, err := openShared(dl, s.duration)
	if err != nil {
		return loudness.Result{}, err
	}
	defer decoder.Close()
	r, err := measureWhole(ctx, decoder)
	if err != nil {
		return loudness.Result{}, err
	}
	if err = ctx.Err(); err != nil {
		return loudness.Result{}, err
	}
	if err = store.Put(digest, r); err != nil {
		loudLog("cache write failed")
	}
	loudLog("measured content=%s integrated=%.2f LUFS true_peak=%.2f dBTP silent=%v", digest[:12], r.Integrated, r.TruePeak, r.Silent)
	return r, nil
}

func measureWhole(ctx context.Context, s stream) (loudness.Result, error) {
	m, err := loudness.New(s.SampleRate(), s.Channels())
	if err != nil {
		return loudness.Result{}, err
	}
	// Decoder EOF alone isn't sufficient: the playback decoders tolerate an
	// incomplete last frame. Validate encoded boundaries/declared sample count.
	expected, err := encodedFrames(ctx, s)
	if err != nil {
		return loudness.Result{}, err
	}
	buf := make([]float32, 8192/s.Channels()*s.Channels())
	var frames int64
	for {
		if err = ctx.Err(); err != nil {
			return loudness.Result{}, err
		}
		n, readErr := s.Read(buf)
		if n > 0 {
			if err = m.Write(buf[:n]); err != nil {
				return loudness.Result{}, err
			}
			frames += int64(n / s.Channels())
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return loudness.Result{}, readErr
		}
		if n == 0 {
			return loudness.Result{}, io.ErrNoProgress
		}
	}
	if frames != expected {
		return loudness.Result{}, io.ErrUnexpectedEOF
	}
	if err = ctx.Err(); err != nil {
		return loudness.Result{}, err
	}
	return m.Finish()
}

// frameCounter is a stream whose container says how many frames it presents:
// a whole file decodes exactly that many, so a short decode is a cut one. It is
// how an m4a can be verified without counting its frames: the decoder stops at
// the declared window, priming and padding trimmed (m4a_android, m4a_desktop).
type frameCounter interface{ declaredFrames() int64 }

func encodedFrames(ctx context.Context, s stream) (int64, error) {
	if c, ok := s.(frameCounter); ok {
		if n := c.declaredFrames(); n > 0 {
			return n, nil
		}
	}
	switch s := s.(type) {
	case *mp3Stream:
		return mp3Frames(ctx, s.dl)
	case *flacStream:
		if s.info.NSamples > 0 {
			return int64(s.info.NSamples), nil
		}
	}
	return 0, errors.New("loudness: unsupported complete-stream verification")
}

// mp3Frames rejects partial/truncated frames, allowing only an ID3v1 tail.
// Metadata duration is not used: it may describe a different replacement source.
func mp3Frames(ctx context.Context, dl *download) (int64, error) {
	off := id3Size(dl)
	var frames int64
	dl.mu.Lock()
	end := dl.n
	dl.mu.Unlock()
	w := window{dl: dl}
	for off < end {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		b := w.at(off, 4)
		if end-off == 128 && len(b) >= 3 && string(b[:3]) == "TAG" {
			break
		}
		size := frameSize(b)
		if size == 0 || off+int64(size) > end {
			return 0, io.ErrUnexpectedEOF
		}
		samples := int64(576)
		if b[1]>>3&3 == 3 {
			samples = 1152
		}
		frames += samples
		off += int64(size)
	}
	if frames == 0 {
		return 0, io.ErrUnexpectedEOF
	}
	return frames, nil
}

// calibrationTimer is injectable so tests drive timeout decisions with barriers
// and a fake clock instead of waiting for real seconds.
type calibrationTimer func(time.Duration) (<-chan time.Time, func())

func realCalibrationTimer(d time.Duration) (<-chan time.Time, func()) {
	t := time.NewTimer(d)
	return t.C, func() { t.Stop() }
}

func freezeGain(ctx context.Context, s *preparedSource, info *netease.Stream, enabled bool, budget time.Duration, timer calibrationTimer) float64 {
	if s != nil {
		defer s.measureCancel()
	}
	if !enabled {
		return 1
	}
	fallback := normGain(info)
	if s == nil {
		loudLog("fallback: no prepared source")
		return fallback
	}
	select {
	case <-s.measured:
	default:
		if budget > 0 {
			if timer == nil {
				timer = realCalibrationTimer
			}
			timeout, stop := timer(budget)
			defer stop()
			select {
			case <-s.measured:
			case <-timeout:
				loudLog("fallback: calibration timeout (%v)", budget)
				return fallback
			case <-ctx.Done():
				return fallback
			}
		} else {
			loudLog("fallback: not ready at automatic transition")
			return fallback
		}
	}
	if ctx.Err() != nil || s.measureErr != nil || !s.result.Valid() {
		loudLog("fallback: %s", calibrationReason(ctx, s.measureErr))
		return fallback
	}
	loudLog("selected local gain=%.2f dB", s.result.GainDB())
	return s.result.Gain()
}

// Never log arbitrary source errors: HTTP errors may contain signed URLs.
func calibrationReason(ctx context.Context, err error) string {
	switch {
	case ctx.Err() != nil || errors.Is(err, context.Canceled):
		return "calibration canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "background calibration deadline"
	case errors.Is(err, io.ErrUnexpectedEOF):
		return "incomplete download or decoded programme"
	case errors.Is(err, errLoudnessFragment):
		return "source shorter than complete track"
	default:
		return "source, decoder or measurement validation failed"
	}
}

func loudLog(format string, args ...any) {
	if os.Getenv("NM_LOUDNESS") == "1" {
		log.Printf("loudness: "+format, args...)
	}
}
