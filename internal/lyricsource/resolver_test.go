package lyricsource

import (
	"context"
	"errors"
	"testing"
	"time"

	"netease-music-mygo/internal/lyrics"
)

type fakeProvider struct {
	name   string
	result Result
	err    error
	calls  int
}

func (f *fakeProvider) Name() string { return f.name }
func (f *fakeProvider) Lookup(context.Context, Metadata) (Result, error) {
	f.calls++
	return f.result, f.err
}
func TestResolverUsesFirstAvailableSourceNotMostVerbatim(t *testing.T) {
	a := &fakeProvider{name: NetEase, result: Result{Lines: []lyrics.Line{{Text: "line"}}}}
	b := &fakeProvider{name: QQMusic, result: Result{Lines: []lyrics.Line{{Text: "word"}}, Verbatim: true}}
	r := &Resolver{Providers: map[string]Provider{NetEase: a, QQMusic: b}, cache: map[string]Result{}}
	got, e := r.Resolve(context.Background(), Metadata{ID: 1, Title: "x"}, []string{NetEase, QQMusic})
	if e != nil || got.Source != NetEase || got.Verbatim || a.calls != 1 || b.calls != 0 {
		t.Fatalf("selected=%+v err=%v calls=%d,%d", got, e, a.calls, b.calls)
	}
}
func TestResolverFallsBackAndCachesOnlySuccess(t *testing.T) {
	a := &fakeProvider{name: NetEase, err: errors.New("offline")}
	b := &fakeProvider{name: QQMusic, result: Result{Lines: []lyrics.Line{{Text: "ok", Translation: "translated"}}}}
	r := &Resolver{Providers: map[string]Provider{NetEase: a, QQMusic: b}, cache: map[string]Result{}}
	m := Metadata{ID: 4, Title: "title", Artists: []string{"singer"}, Duration: time.Minute}
	got, e := r.Resolve(context.Background(), m, []string{NetEase, QQMusic})
	if e != nil || got.Source != QQMusic {
		t.Fatalf("result=%+v err=%v", got, e)
	}
	got, e = r.Resolve(context.Background(), m, []string{NetEase, QQMusic})
	if e != nil || got.Source != QQMusic || b.calls != 1 {
		t.Fatalf("cache=%+v err=%v calls=%d", got, e, b.calls)
	}
}
func TestQRCParserPreservesWordTimesAndSpaces(t *testing.T) {
	got := parseQRC("[0,900]你好 (0,300)世(300,250)界(550,350)\n")
	if len(got) != 1 || !got[0].Timed || got[0].Text != "你好 世界" || got[0].Words[1].Start != 300*time.Millisecond || got[0].End != 900*time.Millisecond {
		t.Fatalf("parsed: %#v", got)
	}
}
func TestQRCRejectsBrokenHex(t *testing.T) {
	if _, err := decryptQRC("xyz"); err == nil {
		t.Fatal("malformed ciphertext accepted")
	}
}
func TestQQMatchingIsConservative(t *testing.T) {
	if canonical("Song（Live）") == canonical("Song") {
		t.Fatal("canonicalization erased version punctuation content unexpectedly")
	}
	if sameArtists([]string{"Singer A"}, []string{"Singer B"}) {
		t.Fatal("different singers matched")
	}
}

func TestResolverFallsBackForMissingQQTranslation(t *testing.T) {
	qq := &fakeProvider{name: QQMusic, result: Result{Lines: []lyrics.Line{{Text: "QQ original", Timed: true}}, Verbatim: true}}
	ne := &fakeProvider{name: NetEase, result: Result{Lines: []lyrics.Line{{Text: "NE original", Translation: "网易云翻译"}}}}
	r := &Resolver{Providers: map[string]Provider{QQMusic: qq, NetEase: ne}, cache: map[string]Result{}}
	got, err := r.Resolve(context.Background(), Metadata{ID: 8, Title: "song"}, []string{QQMusic, NetEase})
	if err != nil || got.Source != NetEase || !hasTranslation(got.Lines) || qq.calls != 1 || ne.calls != 1 {
		t.Fatalf("result=%+v err=%v calls=%d,%d", got, err, qq.calls, ne.calls)
	}
}

func TestResolverKeepsQQOriginalWhenNoFallbackTranslationExists(t *testing.T) {
	qq := &fakeProvider{name: QQMusic, result: Result{Lines: []lyrics.Line{{Text: "QQ original", Timed: true}}, Verbatim: true}}
	ne := &fakeProvider{name: NetEase, result: Result{Lines: []lyrics.Line{{Text: "NE original"}}}}
	r := &Resolver{Providers: map[string]Provider{QQMusic: qq, NetEase: ne}, cache: map[string]Result{}}
	got, err := r.Resolve(context.Background(), Metadata{ID: 9, Title: "song"}, []string{QQMusic, NetEase})
	if err != nil || got.Source != QQMusic || !got.Verbatim || qq.calls != 1 || ne.calls != 1 {
		t.Fatalf("result=%+v err=%v calls=%d,%d", got, err, qq.calls, ne.calls)
	}
}
