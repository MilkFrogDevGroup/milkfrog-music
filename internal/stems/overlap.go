//go:build !android && !ios

package stems

// Overlap is how many frames neighbouring chunks share, a quarter of a
// segment: enough that the model's seams, which hear the edge of a chunk,
// crossfade away.
const Overlap = SegmentFrames / 4

// window returns how much of each frame of a chunk to keep: ramps of
// Overlap at the head and at the tail. The first chunk keeps its head flat
// and the last its tail, so the track's first and last samples do not fade
// to nothing, as they did when every edge ramped.
func window(first, last bool) []float32 {
	w := make([]float32, SegmentFrames)
	for i := range w {
		w[i] = 1
	}
	if !first {
		for i := range Overlap {
			w[i] = float32(i) / float32(Overlap)
		}
	}
	if !last {
		for i := range Overlap {
			w[SegmentFrames-1-i] = float32(i) / float32(Overlap)
		}
	}
	return w
}

// addWindowed adds one chunk's stem to dst, frames of interleaved stereo
// beginning where the chunk begins. src is the stem channel-major: its left
// channel, then its right, each SegmentFrames long. Overlapping chunks add
// up; the weights they came with are added to weight by the caller, once per
// frame rather than once per stem.
func addWindowed(dst, src, win []float32, n int) {
	for i := 0; i < n; i++ {
		w := win[i]
		dst[2*i] += src[i] * w
		dst[2*i+1] += src[SegmentFrames+i] * w
	}
}
