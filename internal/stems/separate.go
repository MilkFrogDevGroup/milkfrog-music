//go:build !android && !ios

package stems

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

// Separate runs m over input, which WriteMix wrote, and writes one 16-bit
// WAV per stem into dir: <name>.wav. frames is the file's frame count. It
// reads the mix a segment at a time, overlapping its chunks by a quarter,
// since the model hears each chunk's edges poorly, and adds what each
// chunk says into float32 files a stem, dividing the overlap out at the
// end. On an error, or ctx ending, it leaves no part of a stem behind. A
// separation that cannot run on the GPU starts over on the CPU.
func (s Store) Separate(ctx context.Context, m Mode, input string, frames int64, dir string, progress func(done, total int64)) error {
	md, ok := models[m]
	if !ok {
		return fmt.Errorf("stems: no model for %d stems", m)
	}
	if frames <= 0 {
		return errors.New("stems: the mix has no frames")
	}
	if !Available() {
		return ErrUnavailable
	}
	// The model is 136MB or more: its size is what tells it apart.
	if info, err := os.Stat(s.ModelPath(m)); err != nil {
		return fmt.Errorf("stems: the model is not installed: %w", err)
	} else if info.Size() != md.size {
		return fmt.Errorf("stems: %s is not the model it should be", m.ModelFile())
	}
	in, err := os.Open(input)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	sess, err := s.openSession(ctx, m)
	if err != nil {
		return err
	}
	defer func() {
		if sess != nil {
			sess.release()
		}
	}()
	err = s.separateWith(ctx, sess, m, in, frames, dir, progress)
	if err != nil && sess.cuda && errors.Is(err, errCUDA) {
		// The CUDA runtime cannot run the model on this machine: release
		// it, bring the CPU runtime in if it is missing, and start over.
		sess.release()
		sess = nil
		sess, err = s.fallbackSession(ctx, m, err)
		if err != nil {
			return err
		}
		err = s.separateWith(ctx, sess, m, in, frames, dir, progress)
	}
	return err
}

// openSession makes a session with the runtime the listener chose, falling
// back to the CPU when the CUDA one cannot start.
func (s Store) openSession(ctx context.Context, m Mode) (*session, error) {
	cuda := useGPU.Load()
	sess, err := newSession(s.LibPathFor(cuda), s.ModelPath(m), threads(), cuda)
	if err != nil && cuda && errors.Is(err, errCUDA) {
		return s.fallbackSession(ctx, m, err)
	}
	return sess, err
}

// fallbackSession switches the process to the CPU runtime and makes the
// session there.
func (s Store) fallbackSession(ctx context.Context, m Mode, cause error) (*session, error) {
	UseGPU(false)
	resetORT()
	fellBack.Store(true)
	if derr := s.Download(ctx, m, nil); derr != nil {
		return nil, fmt.Errorf("%w (and the CPU runtime: %v)", cause, derr)
	}
	return newSession(s.LibPathFor(false), s.ModelPath(m), threads(), false)
}

// separateWith runs the chunks of a separation on one session.
func (s Store) separateWith(ctx context.Context, sess *session, m Mode, in *os.File, frames int64, dir string, progress func(done, total int64)) error {
	names := m.Names()
	const stride = SegmentFrames - Overlap
	var chunks int64
	for start := int64(0); start < frames; start += stride {
		chunks++
	}
	if progress != nil {
		progress(0, chunks)
	}

	sums := make([]*os.File, len(names))
	temps := make([]string, len(names))
	var wavs []string
	done := false
	defer func() {
		for _, f := range sums {
			if f != nil {
				f.Close()
			}
		}
		for _, p := range temps {
			os.Remove(p)
		}
		// A wav not finished is no stem to keep.
		if !done {
			for _, p := range wavs {
				os.Remove(p)
			}
		}
	}()
	for i, name := range names {
		p := filepath.Join(dir, name+".f32.part")
		temps[i] = p
		f, err := os.Create(p)
		if err != nil {
			return err
		}
		sums[i] = f
		// The file is as long as the track from the start, so a chunk
		// adds into the overlap of the one before it.
		if err := f.Truncate(frames * 8); err != nil {
			return err
		}
	}

	weight := make([]float32, frames)
	chunk := make([]float32, 2*SegmentFrames)
	out := make([]float32, len(names)*2*SegmentFrames)
	acc := make([]float32, 2*SegmentFrames)
	raw := make([]byte, SegmentFrames*2*4)
	old := make([]byte, Overlap*2*4)
	var accb []byte
	var n int64
	for start := int64(0); start < frames; start += stride {
		if err := ctx.Err(); err != nil {
			return err
		}
		clen := min(int64(SegmentFrames), frames-start)
		// The tail of the last chunk is shorter: it keeps the zeros.
		clear(chunk)
		nf, rerr := in.ReadAt(raw[:clen*8], start*8)
		if rerr != nil && rerr != io.EOF {
			return rerr
		}
		for i := int64(0); i < int64(nf)/8; i++ {
			chunk[i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*8:]))
			chunk[SegmentFrames+i] = math.Float32frombits(binary.LittleEndian.Uint32(raw[i*8+4:]))
		}
		if err := sess.run(out, chunk); err != nil {
			return err
		}
		win := window(start == 0, start+stride >= frames)
		for i := int64(0); i < clen; i++ {
			weight[start+i] += win[i]
		}
		for st := range names {
			buf := acc[:2*clen]
			clear(buf)
			addWindowed(buf, out[st*2*SegmentFrames:], win, int(clen))
			if start > 0 {
				ovf := min(int64(Overlap), clen)
				if _, err := sums[st].ReadAt(old[:ovf*8], start*8); err != nil {
					return err
				}
				for j := 0; j < int(ovf)*2; j++ {
					buf[j] += math.Float32frombits(binary.LittleEndian.Uint32(old[j*4:]))
				}
			}
			if _, err := sums[st].WriteAt(encodeFloat32(accb, buf), start*8); err != nil {
				return err
			}
		}
		n++
		if progress != nil {
			progress(n, chunks)
		}
	}
	for i, f := range sums {
		if err := f.Close(); err != nil {
			return err
		}
		sums[i] = nil
	}
	for _, name := range names {
		sum := filepath.Join(dir, name+".f32.part")
		wav := filepath.Join(dir, name+".wav")
		wavs = append(wavs, wav)
		if err := sumToWAV(sum, wav, weight, frames); err != nil {
			return err
		}
	}
	done = true
	return nil
}

// sumToWAV converts a stem's float32 sums, interleaved stereo, into a 16-bit
// WAV, dividing out the weight the chunks' windows added up to.
func sumToWAV(sum, wav string, weight []float32, frames int64) error {
	in, err := os.Open(sum)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(wav)
	if err != nil {
		return err
	}
	w := bufio.NewWriterSize(out, 256<<10)
	if _, err := w.Write(wavHeader(frames)); err != nil {
		out.Close()
		return err
	}
	const block = 16384
	raw := make([]byte, block*8)
	pcm := make([]float32, block*2)
	for start := int64(0); start < frames; start += block {
		n := min(int64(block), frames-start)
		if _, err := in.ReadAt(raw[:n*8], start*8); err != nil {
			out.Close()
			return err
		}
		s := pcm[:2*n]
		for i := int64(0); i < n; i++ {
			wt := weight[start+i]
			l := math.Float32frombits(binary.LittleEndian.Uint32(raw[i*8:]))
			r := math.Float32frombits(binary.LittleEndian.Uint32(raw[i*8+4:]))
			if wt > 0 {
				l /= wt
				r /= wt
			} else {
				l, r = 0, 0
			}
			s[2*i], s[2*i+1] = l, r
		}
		if err := writePCM16(w, s); err != nil {
			out.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
