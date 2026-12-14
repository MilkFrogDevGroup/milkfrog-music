package player

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"math/cmplx"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	algofft "github.com/cwbudde/algo-fft"
	"github.com/egoist/mygo/audio"
	gomp3 "github.com/hajimehoshi/go-mp3"

	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source/subsonic"
)

// A download fetches a song as it plays: readers wait for the bytes they
// need, so playback starts with the first ones. The song comes into a file
// of the cache, which keeps it once it has all come in, and is read from
// there: the system holds what of it was read lately, rather than the
// app's memory, as much again as the song. Songs the cache would not keep
// come into memory.
type download struct {
	remote      *privateRead
	imported    bool  // read-only system Music file
	savedFrames int64 // an indexed download; never owned by a cache

	traceOp  uint64 // immutable diagnostic identity; no URL or credentials
	mu       sync.Mutex
	cond     sync.Cond
	file     *os.File // where the song is, or nil: then data
	data     []byte
	localM4A bool  // only complete, file-backed AAC from the YouTube fallback
	n        int64 // the bytes in so far
	size     int64 // expected, or 0 if unknown
	done     bool
	err      error
	cancel   context.CancelFunc
	// part is the file's path until the cache keeps it, which keep does
	// once the song has all come in: the path it is at then.
	part string
	keep func(part string, n int64) (string, bool)
	// users counts what reads or writes the song: the stream decoding it,
	// until it closes, and the goroutine fetching it. The last to go
	// closes the file, and removes it unless the cache kept it.
	users  int
	closed bool
}

// startDownload fetches url, of size bytes if known, into part, a file
// that keep keeps once it has all come in: or into memory, without one.
func startDownload(url string, size int64, part *os.File, keep func(string, int64) (string, bool)) *download {
	ctx, cancel := context.WithCancel(context.Background())
	d := &download{size: size, cancel: cancel, users: 2, traceOp: playbackOperation.Add(1)}
	d.cond.L = &d.mu
	switch {
	case part != nil:
		d.file, d.part, d.keep = part, part.Name(), keep
	case size > 0:
		d.data = make([]byte, 0, prealloc(size))
	}
	go d.run(ctx, url)
	return d
}

// maxPrealloc is the most memory set aside for a song before its bytes
// come in: the size it is said to be is the API's word, which a song that
// turns out longer only outgrows.
const maxPrealloc = 32 << 20

func prealloc(size int64) int64 { return min(size, maxPrealloc) }

// downloaded returns a download that has all of b in already.
func downloaded(b []byte) *download {
	d := &download{data: b, n: int64(len(b)), size: int64(len(b)), done: true, cancel: func() {}, users: 1}
	d.cond.L = &d.mu
	return d
}

// opened returns a download that has all of the file f in already, of
// size bytes, as a song from the cache.
func opened(f *os.File, size int64) *download {
	d := &download{file: f, n: size, size: size, done: true, cancel: func() {}, users: 1}
	d.cond.L = &d.mu
	return d
}

// openedAt returns a download that has all of the file f in already, of
// size bytes, at path: the file goes when nothing reads it, unless the
// cache kept it.
func openedAt(f *os.File, size int64, path string) *download {
	d := &download{file: f, n: size, size: size, done: true, cancel: func() {}, users: 1, part: path}
	d.cond.L = &d.mu
	return d
}

func (d *download) run(ctx context.Context, url string) {
	op := d.traceOp
	started := time.Now()
	defer d.release()
	finish := func(err error) {
		d.mu.Lock()
		d.done, d.err = true, err
		d.cond.Broadcast()
		got, expected := d.n, d.size
		d.mu.Unlock()
		sourceLog("download op=%d elapsed_ms=%d bytes=%d expected=%d %s", op, time.Since(started).Milliseconds(), got, expected, safePlaybackError(err))
	}
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		finish(err)
		return
	}
	req.Header.Set("User-Agent", netease.UserAgent)
	res, err := subsonic.Do(req)
	if err != nil {
		finish(err)
		return
	}
	defer res.Body.Close()
	if req.URL.Scheme == "milkfrog" {
		d.mu.Lock()
		d.remote = &privateRead{ctx: ctx, url: url, ranged: res.Header.Get("Accept-Ranges") == "bytes" && res.ContentLength > 0, offset: res.Header.Get("X-MilkFrog-Offset") == "1", transcoded: req.URL.Query().Get("format") == "mp3" && res.Header.Get("Accept-Ranges") != "bytes"}
		if res.ContentLength > 0 {
			d.size = res.ContentLength
		}
		d.mu.Unlock()
	}
	kind := "other"
	switch {
	case strings.HasPrefix(res.Header.Get("Content-Type"), "audio/"):
		kind = "audio"
	case strings.HasPrefix(res.Header.Get("Content-Type"), "application/json"):
		kind = "json"
	case strings.HasPrefix(res.Header.Get("Content-Type"), "text/html"):
		kind = "html"
	}
	sourceLog("download op=%d stage=response http_status=%d content_kind=%s length=%d", op, res.StatusCode, kind, res.ContentLength)
	if res.StatusCode != http.StatusOK {
		finish(&playbackHTTPError{res.StatusCode})
		return
	}
	buf := make([]byte, 64<<10)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			d.write(buf[:n])
		}
		if err == io.EOF {
			// Whole if as long as promised: the cache's.
			if d.part != "" && (d.size <= 0 || d.n == d.size) && !(req.URL.Scheme == "milkfrog" && strings.Contains(strings.ToLower(res.Header.Get("Cache-Control")), "no-store")) {
				d.hand()
			}
			if d.size > 0 && d.n < d.size {
				// Cut short: the song stops here, and is not the song's end.
				finish(fmt.Errorf("player: %d of %d bytes of the song came", d.n, d.size))
				return
			}
			finish(nil)
			return
		}
		if err != nil {
			finish(err)
			return
		}
	}
}

// Err returns why the download stopped, unless it came whole.
func (d *download) Err() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.err
}

// downloaded returns how many bytes have come in: all a seek may count on
// when the song's length is not known.
func (d *download) downloaded() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.n
}

// expected returns how many bytes the song is, if the response said.
func (d *download) expected() int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.size
}

// write adds b to what is in. Only run writes, so it reads the file and
// what is in without the lock, which guards them from readers.
func (d *download) write(b []byte) {
	if d.file != nil {
		if _, err := d.file.Write(b); err != nil {
			d.toMemory()
		}
	}
	d.mu.Lock()
	if d.file == nil {
		d.data = append(d.data, b...)
	}
	d.n += int64(len(b))
	d.cond.Broadcast()
	d.mu.Unlock()
}

// toMemory moves the song into memory from a file that takes no more, as
// on a full disk: it plays on, but is not kept.
func (d *download) toMemory() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.data = make([]byte, d.n, max(prealloc(d.size), d.n))
	got, _ := d.file.ReadAt(d.data, 0)
	d.data = d.data[:got]
	d.n = int64(got)
	d.file.Close()
	os.Remove(d.part)
	d.file, d.part = nil, ""
}

// hand gives the song, all in, to the cache, and reads it from where it
// is kept. Windows moves no file that is open: it closes the file first,
// and opens it again where it went, while no one reads it.
func (d *download) hand() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.file.Close()
	path, ok := d.keep(d.part, d.n)
	f, err := os.Open(path)
	if err != nil {
		d.file, d.n, d.done, d.err = nil, 0, true, err
		return
	}
	d.file = f
	if ok {
		d.part = ""
	}
}

// Close stops the download and wakes its readers: the stream lets the
// song go.
func (d *download) Close() {
	d.cancel()
	d.mu.Lock()
	if !d.done {
		d.done, d.err = true, context.Canceled
	}
	d.cond.Broadcast()
	closed := d.closed
	d.closed = true
	d.mu.Unlock()
	if !closed {
		d.release()
	}
}

// share counts one more user of the song, as a second stream decoding
// it, unless it is gone already.
func (d *download) share() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.users <= 0 {
		return false
	}
	d.users++
	return true
}

// release lets the song go for one of its users. With none left, nothing
// reads it any more: its file closes, and goes unless the cache kept it.
func (d *download) release() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.users--; d.users > 0 {
		return
	}
	if d.file != nil {
		d.file.Close()
	}
	if d.part != "" {
		os.Remove(d.part)
	}
	d.file, d.data, d.n, d.part = nil, nil, 0, ""
}

// Progress returns the share of the song downloaded so far.
func (d *download) Progress() float64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.done && d.err == nil {
		return 1
	}
	if d.size <= 0 {
		return 0
	}
	return float64(d.n) / float64(d.size)
}

// waitFor waits until n bytes are in, or the download ended, and returns
// how many there are.
func (d *download) waitFor(n int64) int64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	if n > 0 && n <= d.size && d.remote != nil {
		d.rangeLocked(max(0, n-4))
	}
	for d.availableLocked(n-1) < n && !d.done {
		d.cond.Wait()
	}
	return d.availableLocked(n - 1)
}

// readAt reads into b what is in from off, as much as fits. Its caller
// holds the lock.
func (d *download) readAt(b []byte, off int64) (int, error) {
	if r := d.remote; r != nil && off >= r.start && off < r.start+int64(len(r.data)) && r.start+int64(len(r.data)) > d.n {
		return copy(b, r.data[off-r.start:]), nil
	}
	n := min(int64(len(b)), d.n-off)
	if n <= 0 {
		return 0, nil
	}
	if d.file == nil {
		return copy(b, d.data[off:d.n]), nil
	}
	return d.file.ReadAt(b[:n], off)
}

// peek returns up to n bytes from off, as far as they are in.
func (d *download) peek(off int64, n int) []byte {
	d.mu.Lock()
	defer d.mu.Unlock()
	b := make([]byte, n)
	got, _ := d.readAt(b, off)
	return b[:got]
}

// A window reads a download a piece at a time, for scanning it byte by
// byte without reading the file for each.
type window struct {
	dl  *download
	off int64
	b   []byte
}

// at returns up to n bytes from off, as far as they are in.
func (w *window) at(off int64, n int) []byte {
	if off < w.off || off+int64(n) > w.off+int64(len(w.b)) {
		w.off, w.b = off, w.dl.peek(off, max(n, 32<<10))
	}
	return w.b[off-w.off : min(int64(len(w.b)), off-w.off+int64(n))]
}

// A downloadReader reads a download from an offset, waiting for its bytes.
// It is no io.Seeker, so go-mp3 does not read the whole file up front to
// find where each frame starts.
type downloadReader struct {
	d   *download
	pos int64
}

func (r *downloadReader) Read(p []byte) (int, error) {
	d := r.d
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.remote != nil {
		d.rangeLocked(r.pos)
	}
	for d.availableLocked(r.pos) <= r.pos && !d.done {
		if d.remote != nil && d.remote.ranged && r.pos >= d.size {
			return 0, io.EOF
		}
		d.cond.Wait()
	}
	if d.availableLocked(r.pos) <= r.pos {
		if d.err != nil {
			return 0, d.err
		}
		return 0, io.EOF
	}
	n, err := d.readAt(p, r.pos)
	if n == 0 {
		return 0, cmp.Or(err, io.ErrUnexpectedEOF)
	}
	r.pos += int64(n)
	return n, nil
}

// A stream decodes a download for package audio, and measures the
// spectrum of what it decodes, for the visualizers: an MP3's or a FLAC's.
type stream interface {
	audio.Decoder
	Close() error
	// source returns the download decoded, and its spectrum.
	source() (*download, *spectrum)
	// Err returns why the song's bytes stopped short, if they did: the
	// decoder reads that as the song's end.
	Err() error
}

// openStream opens the song dl fetches. An MP3 says nothing of its length:
// durationMs is it.
func openStream(dl *download, durationMs int64) (stream, error) {
	return openDecoder(dl, durationMs, false)
}

func openDecoder(dl *download, durationMs int64, shared bool) (stream, error) {
	if dl.savedFrames > 0 {
		return openSavedMP3(dl, shared)
	}
	if dl.localM4A {
		return openM4AStream(dl, shared)
	}
	off := id3Size(dl)
	if dl.waitFor(off+4) >= off+4 && string(dl.peek(off, 4)) == "fLaC" {
		return openFLACStream(dl)
	}
	return openMP3Stream(dl, durationMs)
}

// openShared opens a second stream of what dl fetches, for decoding apart
// from what plays: it measures no spectrum, and closing it lets the song
// go for it alone, leaving the download to the stream that plays.
func openShared(dl *download, durationMs int64) (stream, error) {
	if !dl.share() {
		return nil, errors.New("player: the song is gone")
	}
	s, err := openDecoder(dl, durationMs, true)
	if err != nil {
		dl.release()
		return nil, err
	}
	switch s := s.(type) {
	case *mp3Stream:
		s.spec, s.drop = nil, dl.release
	case *flacStream:
		s.spec, s.drop = nil, dl.release
	}
	return s, nil
}

// mp3Stream decodes a download for package audio, seeking by bytes: songs
// are encoded at a constant bit rate, so time and bytes are in proportion.
// It also measures the spectrum of what it decodes, for the visualizers.
type mp3Stream struct {
	offsetBody io.ReadCloser
	dl         *download
	dec        *gomp3.Decoder
	rate       int
	frames     int64 // the song's length in decoded frames, -1 if unknown
	start      int64 // the first audio frame's byte, after the ID3 tag
	xing       *xing // what the first frame says of the whole file, if it does
	pos        int64 // the frame decoded next
	skip       int   // bytes of decoded audio to drop after a seek
	buf        []byte
	spec       *spectrum
	drop       func() // lets the download go, as the stream closes
	closeMu    sync.Once
}

func openMP3Stream(dl *download, durationMs int64) (*mp3Stream, error) {
	s := &mp3Stream{dl: dl, drop: dl.Close}
	dec, err := gomp3.NewDecoder(&downloadReader{d: dl})
	if err != nil {
		return nil, err
	}
	s.dec, s.rate = dec, dec.SampleRate()
	s.start = id3Size(dl)
	s.frames = durationMs * int64(s.rate) / 1000
	// The file's own header knows its length better than the API's duration
	// does, where it carries one. It counts MPEG frames, each holding a
	// frame of sound or half of one, while the player counts decoded frames:
	// read as decoded frames, a five-minute song was a tenth of a second
	// long, and its position stayed at the start.
	if x := readXing(dl, s.start); x != nil {
		s.xing = x
		if x.frames > 0 {
			if n := frameSamples(dl.peek(s.start, 4)); n > 0 {
				s.frames = x.frames * int64(n)
			}
		}
	}
	// A song of unknown length must say so: mygo's audio reads 0 as a source
	// with nothing in it, and would hold it at its start.
	if s.frames <= 0 {
		s.frames = -1
	}
	s.spec = newSpectrum(s.rate, s.frames)
	return s, nil
}

// id3Size returns the length of the ID3v2 tag at the start of the file.
func id3Size(dl *download) int64 {
	dl.waitFor(10)
	b := dl.peek(0, 10)
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return 0
	}
	size := int64(b[6]&0x7f)<<21 | int64(b[7]&0x7f)<<14 | int64(b[8]&0x7f)<<7 | int64(b[9]&0x7f)
	return 10 + size
}

func (s *mp3Stream) SampleRate() int { return s.rate }
func (s *mp3Stream) Channels() int   { return 2 }
func (s *mp3Stream) Len() int64      { return s.frames }
func (s *mp3Stream) Err() error      { return s.dl.Err() }

func (s *mp3Stream) Read(dst []float32) (int, error) {
	n := len(dst) / 2 * 4
	if cap(s.buf) < n {
		s.buf = make([]byte, n)
	}
	b := s.buf[:n]
	for s.skip > 0 {
		got, err := io.ReadFull(s.dec, b[:min(n, s.skip)])
		s.skip -= got
		if err != nil {
			s.skip = 0
		}
	}
	got, err := io.ReadFull(s.dec, b)
	got -= got % 4
	samples := got / 2
	for i := range samples {
		dst[i] = float32(int16(binary.LittleEndian.Uint16(b[2*i:]))) / (1 << 15)
	}
	frames := int64(samples / 2)
	s.spec.feed(s.pos, dst[:samples], 2)
	s.pos += frames
	if samples > 0 {
		return samples, nil
	}
	if err == io.ErrUnexpectedEOF || err == nil {
		err = io.EOF
	}
	return 0, err
}

// preroll is how many frames of sound a seek decodes before the one asked
// for, and drops. An MP3 frame borrows bits from the frames before it, up
// to 511 bytes back, which at 128 kbps is two frames, and its sound
// overlaps theirs: the first few decoded from the middle of a file are
// noise, as loud as the loudest sound.
const preroll = 4 * 1152

func (s *mp3Stream) SetPosition(frame int64) error {
	frame = max(frame, 0)
	if handled, e := s.seekTranscoded(frame); handled {
		return e
	}
	s.closeOffset()
	from := frame - preroll
	var off, landed int64
	if from > 0 && s.frames > 0 {
		off = findFrame(s.dl, s.byteAt(from))
		// The bytes hold the frame the table says they hold, not the one
		// the proportion asked for: the song plays on from where it landed.
		landed = s.frameAt(off)
	}
	dec, err := gomp3.NewDecoder(&downloadReader{d: s.dl, pos: off})
	if err != nil {
		return err
	}
	s.dec = dec
	// Drop what comes before frame: the preroll, or near the start, all of
	// it from there.
	s.pos, s.skip = landed+min(frame, preroll), int(min(frame, preroll))*4
	return nil
}

// end returns the byte the song's audio ends at: as far as a seek may go.
func (s *mp3Stream) end() int64 {
	if s.xing != nil && s.xing.bytes > 0 {
		return s.start + s.xing.bytes
	}
	if size := s.dl.expected(); size > s.start {
		return size
	}
	// Not known: what has come in is all a seek may count on, and waiting
	// for the rest of the song would stop the thread that asks.
	return s.dl.downloaded()
}

// byteAt returns the byte the frame at is likely to be at: where the file's
// own table says, else in proportion to the bytes and the frames.
func (s *mp3Stream) byteAt(frame int64) int64 {
	end := s.end()
	if s.xing != nil {
		return s.xing.offsetAt(frame, s.frames, s.start, end)
	}
	if end <= s.start || s.frames <= 0 {
		return 0
	}
	off := s.start + int64(float64(end-s.start)*float64(frame)/float64(s.frames))
	return min(off, end-4)
}

// frameAt returns the frame the byte off holds: the table read backwards,
// else in proportion. A song that is no VBR stays where it was sought.
func (s *mp3Stream) frameAt(off int64) int64 {
	end := s.end()
	if s.xing != nil {
		return s.xing.frameAt(off, s.frames, s.start, end)
	}
	if end <= s.start || s.frames <= 0 {
		return 0
	}
	f := int64(float64(s.frames) * float64(off-s.start) / float64(end-s.start))
	return max(min(f, s.frames), 0)
}

func (s *mp3Stream) source() (*download, *spectrum) { return s.dl, s.spec }

func (s *mp3Stream) Close() error {
	s.closeMu.Do(func() { s.closeOffset(); s.drop() })
	return nil
}

// findFrame returns the start of the first MP3 frame at or after off whose
// header the next frame's confirms, so that bytes that only look like one
// within the audio do not count.
func findFrame(dl *download, off int64) int64 {
	w := window{dl: dl}
	for tries := 0; tries < 64<<10; tries++ {
		have := dl.waitFor(off + 4)
		if have < off+4 {
			return off
		}
		size := frameSize(w.at(off, 4))
		if size > 0 {
			dl.waitFor(off + int64(size) + 4)
			next := w.at(off+int64(size), 4)
			if len(next) < 4 || frameSize(next) > 0 {
				return off
			}
		}
		off++
	}
	return off
}

var (
	bitratesV1 = [16]int{0, 32, 40, 48, 56, 64, 80, 96, 112, 128, 160, 192, 224, 256, 320, 0}
	bitratesV2 = [16]int{0, 8, 16, 24, 32, 40, 48, 56, 64, 80, 96, 112, 128, 144, 160, 0}
	rates      = [4]int{44100, 48000, 32000, 0}
)

// frameSamples returns how many frames of sound the MPEG layer III frame
// whose header b starts with holds: 1152 for MPEG-1, 576 for MPEG-2 and 2.5.
func frameSamples(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 || (b[1]>>1)&3 != 1 {
		return 0
	}
	switch (b[1] >> 3) & 3 {
	case 3: // MPEG 1
		return 1152
	case 2, 0: // MPEG 2, MPEG 2.5
		return 576
	}
	return 0
}

// frameSize returns the length of the MPEG layer III frame whose header b
// starts with, or 0 if it starts with none.
func frameSize(b []byte) int {
	if len(b) < 4 || b[0] != 0xff || b[1]&0xe0 != 0xe0 {
		return 0
	}
	version := (b[1] >> 3) & 3 // 3: MPEG 1, 2: MPEG 2, 0: MPEG 2.5
	layer := (b[1] >> 1) & 3   // 1: layer III
	if version == 1 || layer != 1 {
		return 0
	}
	bi, ri := b[2]>>4, (b[2]>>2)&3
	if bi == 0 || bi == 15 || ri == 3 {
		return 0
	}
	pad := int(b[2]>>1) & 1
	rate := rates[ri]
	switch version {
	case 3:
		return 144*bitratesV1[bi]*1000/rate + pad
	case 2:
		return 72*bitratesV2[bi]*1000/(rate/2) + pad
	default:
		return 72*bitratesV2[bi]*1000/(rate/4) + pad
	}
}

// The spectrum of a song, measured in chunks of fftSize frames as it
// decodes, a second ahead of what plays: the visualizers look up the
// chunk playing.

const (
	fftSize = 1024
	Bands   = 24
)

type spectrum struct {
	mu     sync.RWMutex
	rate   int
	chunks [][Bands]float32
	have   []bool
	window [fftSize]float32
	acc    []float32 // mono samples of the chunk being filled
	accAt  int64     // its first frame
	edges  [Bands + 1]int
	plan   *algofft.Plan[complex128] // nil if it could not be made
	fft    []complex128
}

func newSpectrum(rate int, frames int64) *spectrum {
	n := int(frames/fftSize) + 2
	s := &spectrum{rate: rate, chunks: make([][Bands]float32, n), have: make([]bool, n), accAt: -1}
	for i := range s.window {
		s.window[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fftSize-1)))
	}
	// Bands spaced evenly in pitch, from 40 Hz to 14 kHz.
	lo, hi := math.Log(40), math.Log(14000)
	for i := range s.edges {
		f := math.Exp(lo + (hi-lo)*float64(i)/Bands)
		s.edges[i] = max(1, min(fftSize/2-1, int(f*fftSize/float64(rate))))
	}
	for i := 1; i < len(s.edges); i++ {
		s.edges[i] = max(s.edges[i], s.edges[i-1]+1)
	}
	s.fft = make([]complex128, fftSize)
	s.plan, _ = algofft.NewPlan[complex128](fftSize)
	return s
}

// feed takes samples interleaved at ch channels decoded from frame at, unless
// the stream measures no spectrum. It averages every channel to mono, so two
// channels give exactly the old (left+right)/2.
func (s *spectrum) feed(at int64, samples []float32, ch int) {
	if s == nil {
		return
	}
	if ch <= 0 {
		return
	}
	if s.accAt < 0 || at != s.accAt+int64(len(s.acc)) {
		// The start, or a seek: begin a chunk at a chunk's boundary.
		s.acc = s.acc[:0]
		skip := (fftSize - at%fftSize) % fftSize
		if skip*int64(ch) >= int64(len(samples)) {
			s.accAt = -1
			return
		}
		samples = samples[int(skip)*ch:]
		at += skip
		s.accAt = at
	}
	for i := 0; i+ch <= len(samples); i += ch {
		var sum float32
		for c := 0; c < ch; c++ {
			sum += samples[i+c]
		}
		s.acc = append(s.acc, sum/float32(ch))
		if len(s.acc) == fftSize {
			s.analyze(s.accAt / fftSize)
			s.accAt += fftSize
			s.acc = s.acc[:0]
		}
	}
}

func (s *spectrum) analyze(chunk int64) {
	if chunk < 0 || chunk >= int64(len(s.chunks)) {
		return
	}
	for i, v := range s.acc {
		s.fft[i] = complex(float64(v*s.window[i]), 0)
	}
	if s.plan != nil {
		s.plan.ForwardInPlace(s.fft)
	} else {
		fft(s.fft) // the plan could not be made: this is the same transform
	}
	var bands [Bands]float32
	for b := range Bands {
		var sum float64
		for k := s.edges[b]; k < s.edges[b+1]; k++ {
			sum += cmplx.Abs(s.fft[k])
		}
		mag := sum / float64(s.edges[b+1]-s.edges[b]) / (fftSize / 4)
		// Higher bands carry less energy: tilt them up, as the ear hears.
		mag *= 1 + float64(b)/6
		db := 20 * math.Log10(mag+1e-9)
		bands[b] = float32(math.Max(0, math.Min(1, (db+60)/52)))
	}
	s.mu.Lock()
	s.chunks[chunk] = bands
	s.have[chunk] = true
	s.mu.Unlock()
}

// at returns the bands of frame, or false if not measured.
func (s *spectrum) at(frame int64) ([Bands]float32, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := frame / fftSize
	if c < 0 || c >= int64(len(s.chunks)) || !s.have[c] {
		return [Bands]float32{}, false
	}
	return s.chunks[c], true
}

// fft transforms x in place; len(x) is a power of two.
func fft(x []complex128) {
	n := len(x)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := range size / 2 {
				a, b := x[start+k], x[start+k+size/2]*wk
				x[start+k], x[start+k+size/2] = a+b, a-b
				wk *= w
			}
		}
	}
}
