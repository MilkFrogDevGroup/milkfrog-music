package audiotags

import (
	"errors"
	"io"
	"os"

	"github.com/dhowden/tag"
)

// Skip over large audio atoms, but don't read unbounded amounts of metadata or artwork.
type tagReader struct {
	*io.SectionReader
	budget int
}

func (r *tagReader) Read(p []byte) (int, error) {
	if len(p) > r.budget {
		return 0, errors.New("metadata too large")
	}
	n, e := r.SectionReader.Read(p)
	r.budget -= n
	return n, e
}

func Read(f *os.File, size int64) (tag.Metadata, error) {
	return tag.ReadFrom(&tagReader{io.NewSectionReader(f, 0, size), 16 << 20})
}
