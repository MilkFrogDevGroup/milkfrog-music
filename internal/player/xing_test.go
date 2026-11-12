package player

import (
	"encoding/binary"
	"testing"
)

// tag builds the first frame of an MP3 carrying a Xing tag, as LAME writes
// one: the flags say which of frames, bytes and the table are there.
func tag(flags uint32, frames, bytes int64, toc []byte) []byte {
	h := make([]byte, xingPeek)
	copy(h[36:], "Xing")
	binary.BigEndian.PutUint32(h[40:], flags)
	p := 44
	if flags&1 != 0 {
		binary.BigEndian.PutUint32(h[p:], uint32(frames))
		p += 4
	}
	if flags&2 != 0 {
		binary.BigEndian.PutUint32(h[p:], uint32(bytes))
		p += 4
	}
	if flags&4 != 0 {
		copy(h[p:], toc)
	}
	return h
}

// linearTOC is a table for a song at one bit rate throughout: each hundredth
// of it takes up a hundredth of the bytes.
func linearTOC() []byte {
	toc := make([]byte, 100)
	for i := range toc {
		toc[i] = byte(i * 255 / 99)
	}
	return toc
}

// A tag's table says where a point in the song starts, and read backwards,
// which frame a byte is at: a seek to its middle landed at a byte worked out
// by proportion, which is wrong for every song not at one bit rate.
func TestXingLandsWhereTheTableSays(t *testing.T) {
	x := readXing(downloaded(tag(1|2|4, 1000, 100000, linearTOC())), 0)
	if x == nil {
		t.Fatal("no tag read")
	}
	if x.frames != 1000 || x.bytes != 100000 {
		t.Errorf("%d frames of %d bytes, want 1000 of 100000", x.frames, x.bytes)
	}
	if off := x.offsetAt(500, 1000, 0, 100000); off < 49000 || off > 51000 {
		t.Errorf("halfway at byte %d, want about 50000", off)
	}
	if frame := x.frameAt(50000, 1000, 0, 100000); frame < 490 || frame > 510 {
		t.Errorf("byte 50000 at frame %d, want about 500", frame)
	}
}

// A tag with no table leaves the seek to proportion, which is all there is
// to go on: the flags decide which of the numbers follow, and reading them
// in the wrong order put the byte count where the frames were.
func TestXingWithoutTable(t *testing.T) {
	x := readXing(downloaded(tag(1|2, 1000, 100000, nil)), 0)
	if x == nil {
		t.Fatal("no tag read")
	}
	if x.toc != nil {
		t.Errorf("read a table of %d bytes that is not there", len(x.toc))
	}
	if off := x.offsetAt(250, 1000, 0, 100000); off != 25000 {
		t.Errorf("a quarter in at byte %d, want 25000", off)
	}
}
