package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// releaseDocument is hosted inside a bounded scroll area on both platforms.
// Local owns downloads and animated players only while these notes are mounted.
func releaseDocument(c *ui.Context, body string) {
	box := ui.Column(c).FillWidth().MinWidth(0)
	state := *ui.Local(box, body, func() *noteDocument {
		ctx, cancel := context.WithCancel(context.Background())
		d := &noteDocument{ctx: ctx, cancel: cancel, images: make(map[string]*noteImage)}
		d.md.Block = d.block
		return d
	})
	box.Children(func() { markdown.View(c, body, &state.md) })
}

type noteDocument struct {
	ctx    context.Context
	cancel context.CancelFunc
	md     markdown.Options
	images map[string]*noteImage // UI thread only
}
type noteImage struct {
	mu     sync.Mutex
	bitmap *ui.Bitmap
	movie  *ui.VideoPlayer
	closed bool
}

func (d *noteDocument) Close() error {
	d.cancel()
	for _, e := range d.images {
		e.mu.Lock()
		e.closed = true
		if e.movie != nil {
			e.movie.Close()
		}
		e.mu.Unlock()
	}
	return nil
}

// Lift image references into the column so even a wide animation fits a phone.
// Paragraphs without images use the normal selectable Markdown renderer.
func (d *noteDocument) block(c *ui.Context, doc *parser.Document, i int) bool {
	b := doc.Block(i)
	if b.Kind != parser.Paragraph {
		return false
	}
	in := doc.Inlines(i)
	last := b.Start
	found := false
	text := func(end int) {
		if s := strings.TrimSpace(doc.Source()[last:end]); s != "" {
			markdown.View(c, s, nil)
		}
	}
	for k := 0; k < len(in); k = in[k].Next {
		n := in[k]
		if n.Kind != parser.Image {
			continue
		}
		text(n.Start)
		d.picture(c, n.Dest, parser.PlainText(in[k+1:n.Next]))
		last = n.End
		found = true
	}
	if found {
		text(b.End)
	}
	return found
}
func (d *noteDocument) picture(c *ui.Context, src, alt string) {
	e := d.images[src]
	if e == nil && len(d.images) < 6 && noteHTTPS(src) {
		e = &noteImage{}
		d.images[src] = e
		services := c.Services()
		go func() {
			bmp, movie, err := loadNoteImage(d.ctx, src)
			if err != nil {
				return
			}
			e.mu.Lock()
			defer e.mu.Unlock()
			if e.closed {
				if movie != nil {
					movie.Close()
				}
				return
			}
			e.bitmap, e.movie = bmp, movie
			services.Invalidate()
		}()
	}
	if e != nil {
		e.mu.Lock()
		bmp, movie := e.bitmap, e.movie
		e.mu.Unlock()
		var el ui.Element
		var w, h int
		if movie != nil {
			el = ui.Video(c, movie)
			w, h = movie.Size()
		} else if bmp != nil {
			el = ui.Image(c, bmp)
			w, h = bmp.Size()
		}
		if w > 0 && h > 0 {
			el.Width(float32(w)).MaxWidthPercent(100).AspectRatio(float32(w) / float32(h)).Radius(8).Label(alt)
			return
		}
	}
	if alt == "" {
		alt = "图片"
	}
	ui.Text(c, alt).TextColor(c.Theme().TextMuted)
}
func noteHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}

var noteClient = &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
	if len(via) >= 5 || !noteHTTPS(r.URL.String()) {
		return errors.New("invalid image redirect")
	}
	return nil
}}

const noteByteLimit = 6 << 20

func loadNoteImage(ctx context.Context, src string) (*ui.Bitmap, *ui.VideoPlayer, error) {
	if !noteHTTPS(src) {
		return nil, nil, errors.New("image needs HTTPS")
	}
	r, err := http.NewRequestWithContext(ctx, "GET", src, nil)
	if err != nil {
		return nil, nil, err
	}
	res, err := noteClient.Do(r)
	if err != nil {
		return nil, nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > noteByteLimit {
		return nil, nil, errors.New("image unavailable")
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, noteByteLimit+1))
	if err != nil {
		return nil, nil, err
	}
	return decodeNoteImage(data)
}
func decodeNoteImage(data []byte) (*ui.Bitmap, *ui.VideoPlayer, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, nil, err
	}
	if len(data) > noteByteLimit || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > 4<<20 {
		return nil, nil, errors.New("image too large")
	}
	if format != "gif" {
		b, err := ui.DecodeBitmap(data)
		return b, nil, err
	}
	if !noteGIFBudget(data) {
		return nil, nil, errors.New("invalid or oversized GIF")
	}
	dec, err := ui.NewGIFDecoder(data)
	if err != nil {
		return nil, nil, err
	}
	p, err := ui.NewVideoPlayer(dec)
	if err != nil {
		return nil, nil, err
	}
	return nil, p.SetLoop(true), nil
}

// GIF decodes all indexed frames up front. Scan frame descriptors and skip
// length-prefixed data blocks before asking the decoder to allocate them.
func noteGIFBudget(s []byte) bool {
	if len(s) < 13 {
		return false
	}
	table := func(flags byte) int {
		if flags&128 == 0 {
			return 0
		}
		return 3 << (1 + (flags & 7))
	}
	i := 13 + table(s[10])
	pixels := int64(0)
	frames := 0
	for i < len(s) {
		tag := s[i]
		i++
		switch tag {
		case 0x3b:
			return frames > 0
		case 0x21:
			i++ // extension label
		case 0x2c:
			if len(s)-i < 9 {
				return false
			}
			w, h := binary.LittleEndian.Uint16(s[i+4:]), binary.LittleEndian.Uint16(s[i+6:])
			pixels += int64(w) * int64(h)
			frames++
			if frames > 400 || pixels > 16<<20 {
				return false
			}
			i += 9 + table(s[i+8]) + 1 // descriptor, local palette, LZW size
		default:
			return false
		}
		for {
			if i >= len(s) {
				return false
			}
			n := int(s[i])
			i += 1 + n
			if n == 0 {
				break
			}
		}
	}
	return false
}
