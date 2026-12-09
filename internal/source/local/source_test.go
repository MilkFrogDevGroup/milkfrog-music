package local

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"milkfrog-music/internal/library"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

type testFile struct {
	name, title, artist, album, lrc string
}

func useMusicDir(t *testing.T, dir string) {
	t.Helper()
	mygo.App.SetPath(mygo.PathMusic, dir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathMusic, "") })
}

func writeTaggedMP3(t *testing.T, path string, f testFile) {
	t.Helper()
	data := make([]byte, 512)
	tag := make([]byte, 128)
	copy(tag, "TAG")
	copy(tag[3:33], f.title)
	copy(tag[33:63], f.artist)
	copy(tag[63:93], f.album)
	data = append(data, tag...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func writeLyricMP3(t *testing.T, path, lrc string) {
	t.Helper()
	payload := append([]byte{3, 'e', 'n', 'g', 0}, []byte(lrc)...)
	var frame bytes.Buffer
	frame.WriteString("USLT")
	_ = binary.Write(&frame, binary.BigEndian, uint32(len(payload)))
	frame.Write([]byte{0, 0})
	frame.Write(payload)
	size := frame.Len()
	header := []byte{'I', 'D', '3', 3, 0, 0,
		byte(size >> 21 & 0x7f), byte(size >> 14 & 0x7f), byte(size >> 7 & 0x7f), byte(size & 0x7f)}
	data := append(header, frame.Bytes()...)
	data = append(data, make([]byte, 256)...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func scanLibrary(t *testing.T, indexDir string) *library.Music {
	t.Helper()
	m, err := library.OpenMusic(indexDir)
	if err != nil {
		t.Fatal(err)
	}
	noSearch := func(context.Context, string) ([]netease.Track, error) { return nil, nil }
	if _, _, err := m.Scan(context.Background(), nil, nil, func(int) {}, noSearch, false); err != nil {
		t.Fatal(err)
	}
	return m
}

func newScannedSource(t *testing.T, files ...testFile) (*Source, string) {
	t.Helper()
	musicDir := t.TempDir()
	useMusicDir(t, musicDir)
	for _, f := range files {
		path := filepath.Join(musicDir, f.name)
		if f.lrc != "" {
			writeLyricMP3(t, path, f.lrc)
		} else {
			writeTaggedMP3(t, path, f)
		}
	}
	return New(scanLibrary(t, t.TempDir())), musicDir
}

func allTracks(t *testing.T, src *Source) []source.Track {
	t.Helper()
	got, err := src.Search(context.Background(), source.SearchRequest{Kind: source.SearchTracks, Page: source.PageRequest{Limit: 100}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tracks) == 0 {
		t.Fatal("scan produced no tracks")
	}
	return got.Tracks
}

// A scan produces tracks with local refs and searchable title, artist and album metadata.
func TestScanSearchAndCatalogue(t *testing.T) {
	src, _ := newScannedSource(t,
		testFile{name: "a.mp3", title: "Night Drive", artist: "Alice", album: "Roads"},
		testFile{name: "b.mp3", title: "Daylight", artist: "Bob", album: "Roads"},
		testFile{name: "c.mp3", title: "Morning", artist: "Alice", album: "Days"},
	)
	ctx := context.Background()
	tracks := allTracks(t, src)
	if len(tracks) != 3 {
		t.Fatalf("tracks=%d", len(tracks))
	}
	for _, track := range tracks {
		if track.Ref.Source != source.SourceLocal || !strings.HasPrefix(track.Ref.ID, trackRefPrefix) {
			t.Fatalf("unstable-looking ref: %+v", track.Ref)
		}
		if track.Album == nil || track.Album.Title == "" || len(track.Artists) == 0 {
			t.Fatalf("metadata not mapped: %+v", track)
		}
	}
	detailTrack, err := src.GetTrack(ctx, tracks[0].Ref)
	if err != nil || detailTrack.Ref != tracks[0].Ref || detailTrack.Title != tracks[0].Title {
		t.Fatalf("track detail=%+v err=%v", detailTrack, err)
	}

	night, err := src.Search(ctx, source.SearchRequest{Query: "night drive", Kind: source.SearchTracks, Page: source.PageRequest{Limit: 10}})
	if err != nil || len(night.Tracks) != 1 || night.Tracks[0].Title != "Night Drive" {
		t.Fatalf("title search=%+v err=%v", night, err)
	}
	byAlbum, err := src.Search(ctx, source.SearchRequest{Query: "roads", Kind: source.SearchTracks, Page: source.PageRequest{Limit: 10}})
	if err != nil || len(byAlbum.Tracks) != 2 {
		t.Fatalf("album search=%+v err=%v", byAlbum, err)
	}
	albums, err := src.Search(ctx, source.SearchRequest{Query: "roads", Kind: source.SearchAlbums, Page: source.PageRequest{Limit: 10}})
	if err != nil || len(albums.Albums) != 1 || albums.Albums[0].TrackCount != 2 {
		t.Fatalf("albums=%+v err=%v", albums, err)
	}
	artists, err := src.Search(ctx, source.SearchRequest{Query: "alice", Kind: source.SearchArtists, Page: source.PageRequest{Limit: 10}})
	if err != nil || len(artists.Artists) != 1 {
		t.Fatalf("artists=%+v err=%v", artists, err)
	}
	detail, err := src.GetAlbum(ctx, albums.Albums[0].Ref, source.PageRequest{Limit: 10})
	if err != nil || len(detail.Tracks.Items) != 2 || detail.Tracks.Page.Total != 2 {
		t.Fatalf("album detail=%+v err=%v", detail, err)
	}
	artistTracks, err := src.GetArtistTracks(ctx, source.ArtistTracksRequest{Artist: artists.Artists[0].Ref, Page: source.PageRequest{Limit: 10}})
	if err != nil || len(artistTracks.Items) != 2 {
		t.Fatalf("artist tracks=%+v err=%v", artistTracks, err)
	}
	artistAlbums, err := src.GetArtistAlbums(ctx, source.ArtistAlbumsRequest{Artist: artists.Artists[0].Ref, Page: source.PageRequest{Limit: 10}})
	if err != nil || len(artistAlbums.Items) != 2 {
		t.Fatalf("artist albums=%+v err=%v", artistAlbums, err)
	}
}

// The factory opens the library index at its root instead of the music directory.
func TestFactoryOpensLibraryRoot(t *testing.T) {
	musicDir := t.TempDir()
	useMusicDir(t, musicDir)
	writeTaggedMP3(t, filepath.Join(musicDir, "song.mp3"), testFile{name: "song.mp3", title: "Song", artist: "Artist", album: "Album"})
	indexDir := t.TempDir()
	scanLibrary(t, indexDir)
	opened, err := NewFactory(indexDir).Open(context.Background(), source.SourceConfig{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := opened.Search(context.Background(), source.SearchRequest{Kind: source.SearchTracks, Page: source.PageRequest{Limit: 10}})
	if err != nil || len(got.Tracks) != 1 || got.Tracks[0].Title != "Song" {
		t.Fatalf("factory tracks=%+v err=%v", got, err)
	}
}

// The same file keeps its ref after a restart and another scan.
func TestTrackRefStableAcrossScans(t *testing.T) {
	musicDir := t.TempDir()
	useMusicDir(t, musicDir)
	path := filepath.Join(musicDir, "song.mp3")
	writeTaggedMP3(t, path, testFile{name: "song.mp3", title: "Song", artist: "Artist", album: "Album"})
	indexDir := t.TempDir()

	first := New(scanLibrary(t, indexDir))
	a := allTracks(t, first)[0].Ref
	second := New(scanLibrary(t, indexDir))
	b := allTracks(t, second)[0].Ref
	if a != b {
		t.Fatalf("ref changed across scans: %+v != %+v", a, b)
	}
	if _, err := second.GetTrack(context.Background(), b); err != nil {
		t.Fatalf("ref from the first scan no longer resolves: %v", err)
	}
}

// A local stream points at the file itself and reports its size and path.
func TestStreamIsTheLocalFile(t *testing.T) {
	src, musicDir := newScannedSource(t, testFile{name: "song.mp3", title: "Song", artist: "Artist", album: "Album"})
	ref := allTracks(t, src)[0].Ref
	info, err := src.GetStreamURL(context.Background(), source.StreamRequest{Track: ref, Quality: source.QualityHigh})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(musicDir, "song.mp3")
	if info.Delivery != source.DeliveryLocalFile || info.LocalPath != path || info.Format != source.FormatMP3 || !info.Seekable {
		t.Fatalf("stream=%+v", info)
	}
	if info.Source != source.SourceLocal || info.Track != ref || info.Quality != source.QualityUnknown {
		t.Fatalf("stream source/ref/quality=%+v", info)
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(info.LocalPath)
	if err != nil || !bytes.Equal(got, want) || info.Size != int64(len(want)) {
		t.Fatalf("local path does not open the file: size=%d err=%v", info.Size, err)
	}
}

// Embedded LRC lyrics are returned, and a file without lyrics returns an empty lyric instead of failing.
func TestEmbeddedLyrics(t *testing.T) {
	src, _ := newScannedSource(t,
		testFile{name: "a - With Lyrics.mp3", title: "With Lyrics", artist: "Artist", album: "Album", lrc: "[00:01.00]first line\n[00:03.50]second line\n"},
		testFile{name: "b - No Lyrics.mp3", title: "No Lyrics", artist: "Artist", album: "Album"},
	)
	ctx := context.Background()
	byTitle := func(query string) source.Ref {
		got, err := src.Search(ctx, source.SearchRequest{Query: query, Kind: source.SearchTracks, Page: source.PageRequest{Limit: 10}})
		if err != nil || len(got.Tracks) != 1 {
			t.Fatalf("search %q=%+v err=%v", query, got, err)
		}
		return got.Tracks[0].Ref
	}
	lyric, err := src.GetLyric(ctx, byTitle("with lyrics"))
	if err != nil || len(lyric.Lines) != 2 || lyric.Lines[0].Text != "first line" || lyric.HasWordTiming || lyric.HasTranslation {
		t.Fatalf("lyric=%+v err=%v", lyric, err)
	}
	empty, err := src.GetLyric(ctx, byTitle("no lyrics"))
	if err != nil || len(empty.Lines) != 0 {
		t.Fatalf("empty lyric=%+v err=%v", empty, err)
	}
}

// Browse lists the whole library, albums and artists without pretending to have folders on disk.
func TestBrowse(t *testing.T) {
	src, _ := newScannedSource(t,
		testFile{name: "a.mp3", title: "One", artist: "Alice", album: "Roads"},
		testFile{name: "b.mp3", title: "Two", artist: "Bob", album: "Roads"},
	)
	ctx := context.Background()
	var browse source.BrowseService = src
	roots, err := browse.BrowseRoots(ctx, nil)
	if err != nil || len(roots) != 3 {
		t.Fatalf("roots=%+v err=%v", roots, err)
	}
	all, err := browse.Browse(ctx, source.BrowseRequest{Collection: roots[0].Ref, Page: source.PageRequest{Limit: 10}})
	if err != nil || len(all.Items) != 2 || all.Page.Total != 2 {
		t.Fatalf("all tracks=%+v err=%v", all, err)
	}
	albums, err := browse.BrowseRoots(ctx, &roots[1].Ref)
	if err != nil || len(albums) != 1 || albums[0].TrackCount != 2 {
		t.Fatalf("albums=%+v err=%v", albums, err)
	}
	albumPage, err := browse.Browse(ctx, source.BrowseRequest{Collection: albums[0].Ref, Page: source.PageRequest{Limit: 10}})
	if err != nil || len(albumPage.Items) != 2 {
		t.Fatalf("album tracks=%+v err=%v", albumPage, err)
	}
}

// The declared capabilities match what the adapter implements and leave playlists, recommendations and word timing off.
func TestCapabilitiesAreHonest(t *testing.T) {
	src := New(nil)
	caps := src.Capabilities()
	want := source.CapSearchTracks | source.CapSearchAlbums | source.CapSearchArtists |
		source.CapTrackDetail | source.CapStreamURL | source.CapLyrics |
		source.CapAlbum | source.CapArtist | source.CapArtistTracks | source.CapArtistAlbums |
		source.CapBrowse | source.CapLocalFiles
	if caps.Features != want || len(caps.Qualities) != 0 {
		t.Fatalf("capabilities=%+v", caps)
	}
	for _, bit := range []source.CapabilitySet{
		source.CapSearchPlaylists, source.CapWordLyrics, source.CapLyricsTranslation,
		source.CapPlaylist, source.CapCharts, source.CapRecommend, source.CapPlaybackReport,
	} {
		if caps.Features&bit != 0 {
			t.Fatalf("capability %x declared without support", bit)
		}
	}
	if src.Auth() != nil || src.Library() != nil || src.Podcasts() != nil || src.Comments() != nil ||
		src.Radio() != nil || src.Videos() != nil || src.Reporter() != nil {
		t.Fatal("an optional service is non-nil")
	}
	if _, ok := any(src).(source.BrowseService); !ok {
		t.Fatal("local source does not implement BrowseService although CapBrowse is declared")
	}
	var se *source.SourceError
	if _, err := src.GetPlaylist(context.Background(), source.Ref{}, source.PageRequest{}); !errors.As(err, &se) || se.Code != source.CodeUnsupported {
		t.Fatalf("playlist error=%v", err)
	}
	if _, err := src.GetRecommend(context.Background(), source.RecommendRequest{}); !errors.As(err, &se) || se.Code != source.CodeUnsupported {
		t.Fatalf("recommend error=%v", err)
	}
}
