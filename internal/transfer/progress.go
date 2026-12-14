// Package transfer carries task-local progress through the audio and HTTP layers.
package transfer

import (
	"context"
	"errors"
	"io"
	"time"
)

type Progress struct {
	Done, Total int64
	Frames      bool
	Confirming  bool
	Retrying    bool
}

type reporterKey struct{}

type reader struct {
	r    io.Reader
	read func(int64)
	pos  int64
}

func (r *reader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	if n > 0 {
		r.pos += int64(n)
		r.read(r.pos)
	}
	return n, err
}

func Meter(ctx context.Context, r io.Reader, n int64, touch func()) io.Reader {
	Report(ctx, Progress{Total: n})
	return &reader{r: r, read: func(pos int64) {
		touch()
		Report(ctx, Progress{Done: pos, Total: n})
	}}
}

func WithReporter(ctx context.Context, report func(Progress)) context.Context {
	return context.WithValue(ctx, reporterKey{}, report)
}

func Report(ctx context.Context, p Progress) {
	if report, ok := ctx.Value(reporterKey{}).(func(Progress)); ok {
		report(p)
	}
}

// Watch aborts a blocked network read/write, without penalizing a slow but active link.
func Watch(parent context.Context, message string) (context.Context, func(), func()) {
	ctx, cancel := context.WithCancelCause(parent)
	const idle = 45 * time.Second
	timer := time.AfterFunc(idle, func() { cancel(errors.New(message)) })
	return ctx, func() { timer.Reset(idle) }, func() { timer.Stop(); cancel(nil) }
}
