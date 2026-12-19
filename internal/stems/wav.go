//go:build !android && !ios

package stems

import (
	"encoding/binary"
	"io"
	"math"
)

// wavHeader returns the header of a WAV of frames: 16-bit PCM, two
// channels, SampleRate. It is the 44-byte canonical header.
func wavHeader(frames int64) []byte {
	data := uint32(frames * 4) // two channels of 16 bits
	h := make([]byte, 44)
	copy(h[0:], "RIFF")
	binary.LittleEndian.PutUint32(h[4:], 36+data)
	copy(h[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(h[16:], 16)
	binary.LittleEndian.PutUint16(h[20:], 1) // PCM
	binary.LittleEndian.PutUint16(h[22:], 2) // channels
	binary.LittleEndian.PutUint32(h[24:], SampleRate)
	binary.LittleEndian.PutUint32(h[28:], SampleRate*4) // bytes a second
	binary.LittleEndian.PutUint16(h[32:], 4)            // bytes a frame
	binary.LittleEndian.PutUint16(h[34:], 16)           // bits a sample
	copy(h[36:], "data")
	binary.LittleEndian.PutUint32(h[40:], data)
	return h
}

// writePCM16 writes interleaved samples as 16-bit little-endian, clamped:
// a stem may overshoot what a float32 allows.
func writePCM16(w io.Writer, samples []float32) error {
	b := make([]byte, len(samples)*2)
	for i, v := range samples {
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		binary.LittleEndian.PutUint16(b[i*2:], uint16(int16(math.Round(float64(v)*32767))))
	}
	_, err := w.Write(b)
	return err
}
