package lyricsource

import (
	"context"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"milkfrog-music/internal/lyrics"
)

// QQ's malformed miniversion metadata must not discard valid QRC or line translations.
func TestQQMalformedMetadataEnvelope(t *testing.T) {
	body := `<!--<root><cmd value="1031" verson="4"><miniversion="1" /><content>[675,2500]Hi(675,2500)</content><contentts>[00:00.67]translation</contentts></cmd></root>-->`
	original, translation, err := decodeQQXML(context.Background(), []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	lines := parseQRC(original)
	attachQQTranslations(lines, lyrics.Build(translation, "", ""))
	if len(lines) != 1 || !lines[0].Timed || lines[0].Translation != "translation" || lines[0].Words[0].End != 3175*time.Millisecond {
		t.Fatalf("lost timing/translation: %+v", lines)
	}
	for _, broken := range []string{
		`<root><miniversion="bad" /><content>[00:01.00]text</content></root>`,
		`<root><content>[00:01.00]text</content>`,
	} {
		if _, _, err := decodeQQXML(context.Background(), []byte(broken)); err == nil {
			t.Fatal("accepted unrelated malformed XML")
		}
	}
}

// Centisecond translations attach without moving words, long notes, or original line boundaries.
func TestQQTranslationPrecisionPreservesOriginalTimeline(t *testing.T) {
	lines := parseQRC("[675,1000]One(675,1000)\n[1965,700]Two(1965,700)\n[2714,3000]Long(2714,3000)")
	before := append([]lyrics.Line(nil), lines...)
	for i := range before {
		before[i].Words = append([]lyrics.Word(nil), lines[i].Words...)
	}
	attachQQTranslations(lines, lyrics.Build("[00:00.67]first\n[00:01.96]second\n[00:02.71]third", "", ""))
	for i, want := range []string{"first", "second", "third"} {
		if lines[i].Translation != want {
			t.Fatalf("line %d translation=%q", i, lines[i].Translation)
		}
		before[i].Translation = want
	}
	if !reflect.DeepEqual(lines, before) {
		t.Fatal("translation changed original animation timeline")
	}
}

// Tolerance cannot steal another exact match, reuse translations, or join unrelated nearby lines.
func TestQQTranslationRejectsAmbiguousOrDifferentTimes(t *testing.T) {
	for _, tc := range []struct {
		at, trans []time.Duration
		want      []string
	}{
		{[]time.Duration{675, 680}, []time.Duration{670, 680}, []string{"T", "T"}},
		{[]time.Duration{671, 675}, []time.Duration{670}, []string{"", ""}},
		{[]time.Duration{670, 675}, []time.Duration{670}, []string{"T", ""}},
		{[]time.Duration{675}, []time.Duration{660}, []string{""}},
		{[]time.Duration{675}, []time.Duration{676}, []string{""}},
		{[]time.Duration{675}, []time.Duration{670, 670}, []string{""}},
	} {
		var lines, translations []lyrics.Line
		for _, at := range tc.at {
			lines = append(lines, lyrics.Line{At: at * time.Millisecond})
		}
		for _, at := range tc.trans {
			translations = append(translations, lyrics.Line{At: at * time.Millisecond, Text: "T"})
		}
		attachQQTranslations(lines, translations)
		for i, want := range tc.want {
			if lines[i].Translation != want {
				t.Fatalf("%v/%v: line %d=%q want %q", tc.at, tc.trans, i, lines[i].Translation, want)
			}
		}
	}
}

// QQ sometimes gives the original and its complete translation slightly different timestamps; align only a clearly paired timeline.
func TestQQSameDownloadTranslationClock(t *testing.T) {
	const original = "[1000,500]One(1000,500)\n[2000,1300]Two(2000,1300)\n[4000,500]Three(4000,500)"
	good := lyrics.Build("[00:00.95]first\n[00:02.05]second\n[00:04.06]third", "", "")
	lines := parseQRC(original)
	want := parseQRC(original)
	for i := range want {
		want[i].Translation = good[i].Text
	}
	if !attachQQParallelTranslations(lines, good) || !reflect.DeepEqual(lines, want) {
		t.Fatalf("missed complete translation or modified the original timeline: %+v", lines)
	}
	for _, alternate := range [][]lyrics.Line{
		good[:2],
		lyrics.Build("[00:00.95]first\n[00:02.07]second\n[00:04.06]third", "", ""),
	} {
		lines = parseQRC(original)
		if attachQQParallelTranslations(lines, alternate) || !reflect.DeepEqual(lines, parseQRC(original)) {
			t.Fatal("loosely paired a missing or mismatched line")
		}
	}
	close := parseQRC("[1000,1]x(1000,1)\n[1050,1]y(1050,1)")
	if attachQQParallelTranslations(close, lyrics.Build("[00:01.01]first\n[00:01.06]second", "", "")) {
		t.Fatal("loosely paired adjacent lines within the same tolerance")
	}
}

// HTTP 200 with QQ business errors must fail instead of accepting even populated song data.
func TestQQSearchBusinessErrors(t *testing.T) {
	for _, body := range []string{
		`{"code":2001,"req_1":{"data":{"body":{"song":{"list":[{"id":1}]}}}}}`,
		`{"code":0,"req_1":{"code":2001,"data":{"body":{"song":{"list":[{"id":1}]}}}}}`,
	} {
		client := &http.Client{Transport: legacyQQTransport(func(*http.Request) (*http.Response, error) { return fixtureResponse(200, body), nil })}
		if _, err := qqSearch(context.Background(), client, "Song", false); err == nil || !strings.Contains(err.Error(), "2001") {
			t.Fatalf("business error ignored: %v", err)
		}
	}
}

// QQ gets its full retry envelope after NetEase exhausts its independent ten-second window.
func TestResolverSequentialSourceWindows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		first := lookupFunc(func(ctx context.Context, _ Metadata) (Result, error) { <-ctx.Done(); return Result{}, ctx.Err() })
		second := lookupFunc(func(ctx context.Context, _ Metadata) (Result, error) {
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) != qqTotalBudget {
				t.Errorf("wrong fresh provider window: %v", time.Until(deadline))
			}
			time.Sleep(11 * time.Second)
			if err := ctx.Err(); err != nil {
				return Result{}, err
			}
			return Result{Lines: []lyrics.Line{{Text: "original", Translation: "translation"}}}, nil
		})
		r := &Resolver{Providers: map[string]Provider{NetEase: first, QQMusic: second}}
		start := time.Now()
		result, err := r.Resolve(context.Background(), Metadata{}, []string{NetEase, QQMusic})
		if err != nil || result.Source != QQMusic || result.Lines[0].Translation != "translation" || time.Since(start) != 21*time.Second {
			t.Fatalf("sequential windows: %+v %v elapsed=%v", result, err, time.Since(start))
		}
	})
}
