package player

import (
	"bytes"
	"encoding/binary"
)

// xing is what an MP3's first frame says of the whole file, when it carries
// a Xing or Info tag, as LAME writes: how many frames and bytes it has, and
// a table of where each hundredth of it starts. A song is not always at the
// bit rate its duration would have it, and a seek read off the table lands
// where it says it does.
type xing struct {
	frames int64 // MPEG frames, not the frames of sound they decode to
	bytes  int64
	toc    []byte // 100 entries: the byte offset in 256ths of the bytes
}

// xingPeek is how far into the first frame the tag may begin: after the
// frame header and the side info, which is at most 4 + 32 bytes.
const xingPeek = 4 + 32 + 120

// readXing parses the tag of the first frame at start, if the file has one.
func readXing(dl *download, start int64) *xing {
	if dl.waitFor(start+4) < start+4 {
		return nil
	}
	b := dl.peek(start, xingPeek)
	i := bytes.Index(b, []byte("Xing"))
	if j := bytes.Index(b, []byte("Info")); j >= 0 && (i < 0 || j < i) {
		i = j
	}
	if i < 0 || i+8 > len(b) {
		return nil
	}
	flags := binary.BigEndian.Uint32(b[i+4:])
	x := &xing{}
	p := i + 8
	if flags&1 != 0 && p+4 <= len(b) {
		x.frames = int64(binary.BigEndian.Uint32(b[p:]))
		p += 4
	}
	if flags&2 != 0 && p+4 <= len(b) {
		x.bytes = int64(binary.BigEndian.Uint32(b[p:]))
		p += 4
	}
	if flags&4 != 0 && p+100 <= len(b) {
		x.toc = b[p : p+100]
	}
	return x
}

// offsetAt returns the byte the frame at starts at, from start to end.
func (x *xing) offsetAt(frame, frames, start, end int64) int64 {
	if frames <= 0 || end <= start {
		return start
	}
	f := float64(frame) / float64(frames)
	if len(x.toc) < 2 {
		return start + int64(f*float64(end-start))
	}
	// The table is a hundred points: read between the two it falls between.
	i := f * float64(len(x.toc)-1)
	lo := min(int(i), len(x.toc)-2)
	t := i - float64(lo)
	b := (1-t)*float64(x.toc[lo]) + t*float64(x.toc[lo+1])
	return start + int64(b/256*float64(end-start))
}

// frameAt returns the frame at byte off: the table read backwards.
func (x *xing) frameAt(off, frames, start, end int64) int64 {
	if frames <= 0 || end <= start {
		return 0
	}
	b := 256 * float64(off-start) / float64(end-start)
	if len(x.toc) < 2 {
		return max(min(int64(float64(frames)*b/256), frames), 0)
	}
	n := len(x.toc) - 1
	for i := 0; i < n; i++ {
		lo, hi := float64(x.toc[i]), float64(x.toc[i+1])
		if b > hi && i < n-1 {
			continue
		}
		t := 1.0
		if hi > lo {
			t = min(max((b-lo)/(hi-lo), 0), 1)
		}
		return max(min(int64((float64(i)+t)/float64(n)*float64(frames)), frames), 0)
	}
	return frames
}
