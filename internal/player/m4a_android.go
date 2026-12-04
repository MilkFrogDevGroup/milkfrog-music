//go:build android && cgo

package player

/*
#cgo LDFLAGS: -lmediandk
#include <media/NdkMediaCodec.h>
#include <media/NdkMediaExtractor.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
	AMediaExtractor *extractor;
	AMediaCodec *codec;
	int rate, channels, started, fed, input_eof, output_eof;
	int64_t duration, pts_offset;
} AAC;

static void aac_close(AAC *a) {
	if (a->codec) {
		if (a->started) AMediaCodec_stop(a->codec);
		AMediaCodec_delete(a->codec);
	}
	if (a->extractor) AMediaExtractor_delete(a->extractor);
	free(a);
}

static AAC *aac_open(int fd, int64_t size) {
	AAC *a = calloc(1, sizeof(AAC));
	if (!a) return NULL;
	a->extractor = AMediaExtractor_new();
	if (!a->extractor || AMediaExtractor_setDataSourceFd(a->extractor, fd, 0, size) != AMEDIA_OK) goto fail;
	for (size_t i = 0; i < AMediaExtractor_getTrackCount(a->extractor); i++) {
		AMediaFormat *f = AMediaExtractor_getTrackFormat(a->extractor, i);
		if (!f) continue;
		const char *mime;
		int32_t rate, channels;
		int64_t duration;
		int ok = AMediaFormat_getString(f, AMEDIAFORMAT_KEY_MIME, &mime) && !strcmp(mime, "audio/mp4a-latm") &&
			AMediaFormat_getInt32(f, AMEDIAFORMAT_KEY_SAMPLE_RATE, &rate) && rate > 0 && rate <= 192000 &&
			AMediaFormat_getInt32(f, AMEDIAFORMAT_KEY_CHANNEL_COUNT, &channels) && (channels == 1 || channels == 2) &&
			AMediaFormat_getInt64(f, AMEDIAFORMAT_KEY_DURATION, &duration) && duration > 0 && duration <= INT64_MAX/rate;
		if (ok) {
			ok = AMediaExtractor_selectTrack(a->extractor, i) == AMEDIA_OK &&
				AMediaExtractor_getSampleTrackIndex(a->extractor) >= 0;
			int64_t first = ok ? AMediaExtractor_getSampleTime(a->extractor) : INT64_MIN;
			if (first == INT64_MIN) {
				AMediaFormat_delete(f);
				goto fail;
			}
			a->rate = rate;
			a->channels = channels;
			a->duration = duration;
			a->codec = AMediaCodec_createDecoderByType(mime);
			AMediaFormat_setInt32(f, "pcm-encoding", 2); // PCM 16 bit
			// MP4 edit lists can put valid AAC priming frames before zero.
			// Shift them for the codec's uint64_t API and trim by timestamp,
			// without letting the codec trim the same delay again.
			if (first < 0) {
				a->pts_offset = -first;
				AMediaFormat_setInt32(f, "encoder-delay", 0);
			}
			ok = a->codec && AMediaCodec_configure(a->codec, f, NULL, NULL, 0) == AMEDIA_OK;
			AMediaFormat_delete(f);
			if (!ok || AMediaCodec_start(a->codec) != AMEDIA_OK) goto fail;
			a->started = 1;
			return a;
		}
		AMediaFormat_delete(f);
	}
fail:
	aac_close(a);
	return NULL;
}

static int aac_seek(AAC *a, int64_t us) {
	if (AMediaExtractor_seekTo(a->extractor, us, AMEDIAEXTRACTOR_SEEK_PREVIOUS_SYNC) != AMEDIA_OK) return 0;
	// A flush before the first output can discard the codec-specific data.
	if (a->fed && AMediaCodec_flush(a->codec) != AMEDIA_OK) return 0;
	a->input_eof = a->output_eof = 0;
	return 1;
}

// Pump input and return one PCM buffer. Bound waits so a stalled codec can't
// leave a playback or analysis worker stuck forever.
static int aac_next(AAC *a, int16_t *pcm, size_t cap, int64_t *us) {
	if (a->output_eof) return 0;
	for (int tries = 0; tries < 100; tries++) {
		if (!a->input_eof) {
			ssize_t in = AMediaCodec_dequeueInputBuffer(a->codec, 0);
			if (in >= 0) {
				size_t capacity;
				uint8_t *buf = AMediaCodec_getInputBuffer(a->codec, in, &capacity);
				if (!buf) return -1;
				int64_t at = 0;
				ssize_t n = 0;
				a->input_eof = AMediaExtractor_getSampleTrackIndex(a->extractor) < 0;
				if (!a->input_eof) {
					at = AMediaExtractor_getSampleTime(a->extractor);
					n = AMediaExtractor_readSampleData(a->extractor, buf, capacity);
					if (n <= 0 || (size_t)n > capacity || at < -a->pts_offset || at > INT64_MAX-a->pts_offset) return -1;
					at += a->pts_offset;
				}
				if (AMediaCodec_queueInputBuffer(a->codec, in, 0, n, at,
					a->input_eof ? AMEDIACODEC_BUFFER_FLAG_END_OF_STREAM : 0) != AMEDIA_OK) return -1;
				a->fed = 1;
				if (!a->input_eof) AMediaExtractor_advance(a->extractor);
			} else if (in != AMEDIACODEC_INFO_TRY_AGAIN_LATER) return -1;
		}
		AMediaCodecBufferInfo info;
		ssize_t out = AMediaCodec_dequeueOutputBuffer(a->codec, &info, 5000);
		if (out == AMEDIACODEC_INFO_OUTPUT_FORMAT_CHANGED) {
			AMediaFormat *f = AMediaCodec_getOutputFormat(a->codec);
			if (!f) return -1;
			int32_t encoding = 2, rate, channels;
			AMediaFormat_getInt32(f, "pcm-encoding", &encoding);
			int valid = AMediaFormat_getInt32(f, AMEDIAFORMAT_KEY_SAMPLE_RATE, &rate) && rate == a->rate &&
				AMediaFormat_getInt32(f, AMEDIAFORMAT_KEY_CHANNEL_COUNT, &channels) && channels == a->channels && encoding == 2;
			AMediaFormat_delete(f);
			if (!valid) return -1;
			continue;
		}
		if (out == AMEDIACODEC_INFO_TRY_AGAIN_LATER || out == AMEDIACODEC_INFO_OUTPUT_BUFFERS_CHANGED) continue;
		if (out < 0) return -1;
		a->output_eof = (info.flags & AMEDIACODEC_BUFFER_FLAG_END_OF_STREAM) != 0;
		int count = 0;
		if (info.size > 0 && !(info.flags & AMEDIACODEC_BUFFER_FLAG_CODEC_CONFIG)) {
			// NDK getOutputBuffer points to the start of the data range;
			// MediaCodecBufferInfo.offset is not used for this API.
			size_t size;
			const uint8_t *data = AMediaCodec_getOutputBuffer(a->codec, out, &size);
			if (!data || (size_t)info.size > size || (size_t)info.size > cap*sizeof(*pcm) ||
				info.size % (a->channels*sizeof(*pcm))) count = -1;
			else {
				memcpy(pcm, data, info.size);
				count = info.size / sizeof(*pcm);
				*us = info.presentationTimeUs - a->pts_offset;
			}
		}
		if (AMediaCodec_releaseOutputBuffer(a->codec, out, false) != AMEDIA_OK) return -1;
		if (count != 0 || a->output_eof) return count;
	}
	return -1;
}
*/
import "C"

import (
	"errors"
	"io"
	"math"
	"sync"
)

const supportsM4A = true

type m4aStream struct {
	dl          *download
	codec       *C.AAC
	drop        func()
	spec        *spectrum
	rate, input int
	frames, pos int64
	align       bool
	pcm         []C.int16_t
	pend        []C.int16_t
	closeMu     sync.Once
}

func openM4AStream(d *download, shared bool) (stream, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file == nil || !d.done || d.err != nil {
		return nil, errors.New("player: AAC needs a complete local file")
	}
	c := C.aac_open(C.int(d.file.Fd()), C.int64_t(d.n))
	if c == nil {
		return nil, errors.New("player: cannot open Android AAC track")
	}
	s := &m4aStream{dl: d, codec: c, rate: int(c.rate), input: int(c.channels),
		frames: int64(c.duration) * int64(c.rate) / 1_000_000, drop: d.Close, align: true}
	if shared {
		s.drop = d.release
	} else {
		s.spec = newSpectrum(s.rate, s.frames)
		// Don't keep a file whose metadata opens but whose AAC can't be decoded.
		if err := s.next(); err != nil {
			C.aac_close(c)
			return nil, err
		}
	}
	return s, nil
}

func (s *m4aStream) SampleRate() int                { return s.rate }
func (s *m4aStream) Channels() int                  { return 2 }
func (s *m4aStream) Len() int64                     { return s.frames }
func (s *m4aStream) declaredFrames() int64          { return s.frames }
func (s *m4aStream) Err() error                     { return s.dl.Err() }
func (s *m4aStream) source() (*download, *spectrum) { return s.dl, s.spec }
func (s *m4aStream) enableSpectrum()                { s.spec = newSpectrum(s.rate, s.frames) }

func (s *m4aStream) Read(dst []float32) (int, error) {
	if len(dst) < 2 {
		return 0, nil
	}
	if s.pos >= s.frames {
		return 0, io.EOF
	}
	if err := s.next(); err != nil {
		return 0, err
	}
	frames := int(min(int64(min(len(dst)/2, len(s.pend)/s.input)), s.frames-s.pos))
	for i := range frames {
		dst[2*i] = float32(s.pend[i*s.input]) / 32768
		dst[2*i+1] = float32(s.pend[i*s.input+s.input-1]) / 32768
	}
	s.pend = s.pend[frames*s.input:]
	s.spec.feed(s.pos, dst[:2*frames])
	s.pos += int64(frames)
	return 2 * frames, nil
}

func (s *m4aStream) next() error {
	if s.pcm == nil {
		s.pcm = make([]C.int16_t, 32<<10)
	}
	for len(s.pend) == 0 {
		var us C.int64_t
		n := int(C.aac_next(s.codec, &s.pcm[0], C.size_t(len(s.pcm)), &us))
		if n < 0 {
			return errors.New("player: Android AAC decode failed")
		}
		if n == 0 {
			return io.EOF
		}
		from := 0
		if s.align {
			// Get the nearest sample, including for frames starting before zero.
			at := int64(us) / 1_000_000 * int64(s.rate)
			at += int64(math.Round(float64(int64(us)%1_000_000*int64(s.rate)) / 1_000_000))
			from = int(min(max(s.pos-at, 0), int64(n/s.input))) * s.input
			s.align = from == n
		}
		s.pend = s.pcm[from:n]
	}
	return nil
}

func (s *m4aStream) SetPosition(frame int64) error {
	frame = min(max(frame, 0), s.frames)
	// Let AAC overlap state warm up before the requested timestamp.
	from := max(frame-int64(s.rate)/10, 0)
	if C.aac_seek(s.codec, C.int64_t(from*1_000_000/int64(s.rate))) == 0 {
		return errors.New("player: Android AAC seek failed")
	}
	s.pend, s.pos, s.align = nil, frame, true
	return nil
}

func (s *m4aStream) Close() error {
	s.closeMu.Do(func() {
		C.aac_close(s.codec)
		s.drop()
	})
	return nil
}
