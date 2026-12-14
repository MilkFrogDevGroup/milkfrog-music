package qqmusic

import (
	"context"

	"milkfrog-music/internal/lyricsource"
	"milkfrog-music/internal/source"
)

func (s *Source) GetLyric(ctx context.Context, r source.Ref) (*source.Lyric, error) {
	t, err := s.GetTrack(ctx, r)
	if err != nil {
		return nil, err
	}
	res, err := lyricsource.QQTrackLyrics(ctx, t.NumericID, r.ID)
	if err != nil && len(res.Lines) == 0 {
		return nil, err
	}
	out := &source.Lyric{Source: s.ID(), Track: r, HasWordTiming: res.Verbatim}
	for _, v := range res.Lines {
		line := source.LyricLine{Start: v.At, End: v.End, Text: v.Text, Translation: v.Translation}
		if v.Timed {
			for _, w := range v.Words {
				line.Words = append(line.Words, source.LyricWord{Text: w.Text, Start: w.Start, End: w.End})
			}
		}
		out.Lines = append(out.Lines, line)
		out.HasTranslation = out.HasTranslation || v.Translation != ""
	}
	return out, nil
}
