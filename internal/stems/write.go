//go:build !android && !ios

package stems

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
)

// A Source is decoded audio, as player.Audio is: interleaved samples of its
// channels, at its rate.
type Source interface {
	SampleRate() int
	Channels() int
	Read([]float32) (int, error)
}

// WriteMix decodes src into path as interleaved 44.1kHz stereo float32, the
// mix the model takes, and returns the frames written. Channels beyond the
// first two are dropped; mono is copied to both.
func WriteMix(path string, src Source, progress func(frames int64)) (frames int64, err error) {
	rate, ch := src.SampleRate(), src.Channels()
	if rate <= 0 || ch <= 0 {
		return 0, errors.New("stems: the source has no audio")
	}
	f, err := os.Create(path)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(path)
		}
	}()
	bw := bufio.NewWriterSize(f, 256<<10)

	const readFrames = 8192
	buf := make([]float32, readFrames*ch)
	stereo := make([]float32, readFrames*2)
	var resampled []float32
	var raw []byte
	var r *resampler
	if rate != SampleRate {
		r = newResampler(rate)
	}
	for {
		n, rerr := src.Read(buf)
		nf := n / ch
		if nf > 0 {
			for i := 0; i < nf; i++ {
				l := buf[i*ch]
				stereo[2*i] = l
				if ch > 1 {
					stereo[2*i+1] = buf[i*ch+1]
				} else {
					stereo[2*i+1] = l
				}
			}
			samples := stereo[:2*nf]
			if r != nil {
				resampled = r.push(resampled[:0], samples)
				samples = resampled
			}
			if raw, err = writeFloat32(bw, samples, raw); err != nil {
				return frames, err
			}
			frames += int64(len(samples) / 2)
			if progress != nil {
				progress(frames)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return frames, rerr
		}
		if n == 0 {
			return frames, io.ErrNoProgress
		}
	}
	if r != nil {
		resampled = r.finish(resampled[:0])
		if raw, err = writeFloat32(bw, resampled, raw); err != nil {
			return frames, err
		}
		frames += int64(len(resampled) / 2)
		if progress != nil {
			progress(frames)
		}
	}
	if err = bw.Flush(); err != nil {
		return frames, err
	}
	if err = f.Close(); err != nil {
		return frames, err
	}
	return frames, nil
}

// writeFloat32 writes sample as little-endian float32, reusing b when it is
// big enough.
func writeFloat32(w io.Writer, samples []float32, b []byte) ([]byte, error) {
	b = encodeFloat32(b, samples)
	_, err := w.Write(b)
	return b, err
}

// encodeFloat32 lays sample out as little-endian float32 in b, and returns it.
func encodeFloat32(b []byte, samples []float32) []byte {
	if cap(b) < len(samples)*4 {
		b = make([]byte, len(samples)*4)
	}
	b = b[:len(samples)*4]
	for i, v := range samples {
		binary.LittleEndian.PutUint32(b[i*4:], math.Float32bits(v))
	}
	return b
}

// The resampler's Kaiser window: a stopband some 70dB down, and a
// transition band narrow enough for 32 taps.
const (
	kaiserBeta = 8.5
	phases     = 1024
)

// A resampler turns interleaved stereo from some rate into SampleRate by a
// windowed sinc: a 32-tap kernel at the output's rate, wider in input
// samples when it downsamples, cutoff just under the lower Nyquist. Its
// weights, one set for each of 1024 positions between input samples, are
// made once. It keeps what the next output needs of the input, so chunks
// resample as the whole would.
type resampler struct {
	step float64     // input samples to each output sample
	half int         // the kernel's half-width, in input samples
	taps [][]float64 // per phase, weights of 2*half samples from floor(t)-half+1
	buf  []float32   // interleaved input frames from base on
	base int64
	t    float64 // the input frame of the next output
	eof  bool
}

func newResampler(rate int) *resampler {
	step := float64(rate) / SampleRate
	// 32 taps at the output's rate: 16 on either side, which in input
	// samples is more the further it downsamples.
	half := int(math.Ceil(16 * max(step, 1)))
	// Just under the output's Nyquist, and the input's when it upsamples.
	fc := 0.46 * min(1, 1/step)
	r := &resampler{step: step, half: half, taps: make([][]float64, phases)}
	i0beta := i0(kaiserBeta)
	h := float64(half)
	for p := range r.taps {
		frac := float64(p) / phases
		w := make([]float64, 2*half)
		var sum float64
		for k := range w {
			x := frac + h - 1 - float64(k)
			var v float64
			if x > -h && x < h {
				s := 2 * fc
				if x != 0 {
					s = math.Sin(2*math.Pi*fc*x) / (math.Pi * x)
				}
				y := x / h
				v = s * i0(kaiserBeta*math.Sqrt(1-y*y)) / i0beta
			}
			w[k] = v
			sum += v
		}
		for k := range w {
			w[k] /= sum
		}
		r.taps[p] = w
	}
	return r
}

// push resamples frames of interleaved stereo, appending what it can to out.
func (r *resampler) push(out, in []float32) []float32 {
	r.buf = append(r.buf, in...)
	return r.drain(out)
}

// finish flushes the tail: what the kernel still reaches of the input, and
// the zeros past it.
func (r *resampler) finish(out []float32) []float32 {
	r.eof = true
	return r.drain(out)
}

func (r *resampler) drain(out []float32) []float32 {
	nin := int64(len(r.buf) / 2)
	for {
		c := int64(math.Floor(r.t))
		if r.eof {
			// Past the last input frame is past the last output. The
			// sum of the steps lands a hair either side of it.
			if r.t >= float64(r.base+nin)-1e-6 {
				break
			}
		} else if c+int64(r.half) >= r.base+nin {
			break
		}
		p := int(math.Round((r.t - float64(c)) * phases))
		if p == phases {
			p = 0
		}
		w := r.taps[p]
		var l, rr float64
		j := c - int64(r.half) + 1
		for k, wk := range w {
			if idx := j + int64(k) - r.base; idx >= 0 && idx < nin {
				l += wk * float64(r.buf[2*idx])
				rr += wk * float64(r.buf[2*idx+1])
			}
		}
		out = append(out, float32(l), float32(rr))
		r.t += r.step
	}
	// Drop what no output to come reaches.
	if drop := int64(math.Floor(r.t)) - int64(r.half) - r.base; drop > 0 {
		drop = min(drop, nin)
		r.buf = r.buf[:copy(r.buf, r.buf[2*drop:])]
		r.base += drop
	}
	return out
}

// i0 is the modified Bessel function of the first kind, order zero, by its
// series: enough for the window's beta.
func i0(x float64) float64 {
	sum, term := 1.0, 1.0
	for k := 1; k < 25; k++ {
		term *= (x / 2) * (x / 2) / float64(k*k)
		sum += term
		if term < 1e-12*sum {
			break
		}
	}
	return sum
}
