package local

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"milkfrog-music/internal/netease"
	"milkfrog-music/internal/source"
)

const (
	trackRefPrefix  = "file:"
	albumRefPrefix  = "album:"
	artistRefPrefix = "artist:"
)

func trackID(ref source.Ref, op string) (int64, error) {
	if ref.Source != "" && ref.Source != source.SourceLocal {
		return 0, configErr(op, fmt.Errorf("ref belongs to source %s", ref.Source))
	}
	if !strings.HasPrefix(ref.ID, trackRefPrefix) {
		return 0, configErr(op, fmt.Errorf("local track id %q is not a file ref", ref.ID))
	}
	id, err := strconv.ParseInt(strings.TrimPrefix(ref.ID, trackRefPrefix), 10, 64)
	if err != nil {
		return 0, configErr(op, fmt.Errorf("local track id %q is not a file ref", ref.ID))
	}
	return id, nil
}

func checkRefSource(ref source.Ref, op string) (source.Ref, error) {
	if ref.Source != "" && ref.Source != source.SourceLocal {
		return ref, configErr(op, fmt.Errorf("ref belongs to source %s", ref.Source))
	}
	ref.Source = source.SourceLocal
	return ref, nil
}

func trackRef(id int64) source.Ref {
	return source.Ref{Source: source.SourceLocal, ID: trackRefPrefix + strconv.FormatInt(id, 10)}
}

func albumRef(title string) source.Ref {
	return source.Ref{Source: source.SourceLocal, ID: albumRefPrefix + digest(searchKey(title))}
}

func artistRef(name string) source.Ref {
	return source.Ref{Source: source.SourceLocal, ID: artistRefPrefix + digest(searchKey(name))}
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:16])
}

// searchKey matches internal/library's filename matching: it drops case and
// punctuation so a search for "AC/DC" still finds an "ACDC" tag.
func searchKey(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, norm.NFKC.String(s))
}

func mapTrack(t netease.Track) source.Track {
	out := source.Track{
		Ref:          trackRef(t.ID),
		Kind:         source.TrackMusic,
		Title:        t.Name,
		Aliases:      append([]string(nil), t.Alias...),
		Duration:     time.Duration(t.Duration) * time.Millisecond,
		CoverURL:     t.Album.PicURL,
		Description:  t.Description,
		Availability: source.Availability{Playable: true},
	}
	for _, a := range t.Artists {
		if a.Name != "" {
			out.Artists = append(out.Artists, mapArtist(a.Name))
		}
	}
	if t.Album.Name != "" {
		album := source.Album{
			NumericID: groupNumber(albumRef(t.Album.Name)), Ref: albumRef(t.Album.Name),
			Title:    t.Album.Name,
			CoverURL: t.Album.PicURL,
		}
		album.Artists = append(album.Artists, out.Artists...)
		out.Album = &album
	}
	return out
}

func mapTracks(rows []netease.Track) []source.Track {
	if len(rows) == 0 {
		return nil
	}
	out := make([]source.Track, len(rows))
	for i, t := range rows {
		out[i] = mapTrack(t)
	}
	return out
}

func mapArtist(name string) source.Artist {
	return source.Artist{NumericID: groupNumber(artistRef(name)), Ref: artistRef(name), Name: name}
}

type albumGroup struct {
	Album  source.Album
	Tracks []netease.Track
}

func albumsFrom(rows []netease.Track) []albumGroup {
	groups := make([]albumGroup, 0)
	byKey := map[string]int{}
	for _, t := range rows {
		title := strings.TrimSpace(t.Album.Name)
		key := searchKey(title)
		if key == "" {
			continue
		}
		i, ok := byKey[key]
		if !ok {
			i = len(groups)
			byKey[key] = i
			groups = append(groups, albumGroup{Album: source.Album{NumericID: groupNumber(albumRef(title)), Ref: albumRef(title), Title: title}})
		}
		if title < groups[i].Album.Title {
			groups[i].Album.Title = title
		}
		if groups[i].Album.CoverURL == "" {
			groups[i].Album.CoverURL = t.Album.PicURL
		}
		groups[i].Tracks = append(groups[i].Tracks, t)
	}
	for i := range groups {
		groups[i].Album.TrackCount = len(groups[i].Tracks)
		groups[i].Album.Artists = uniqueArtists(groups[i].Tracks)
	}
	sortAlbums(groups)
	return groups
}

func uniqueArtists(rows []netease.Track) []source.Artist {
	var out []source.Artist
	seen := map[string]bool{}
	for _, t := range rows {
		for _, a := range t.Artists {
			if a.Name == "" || seen[searchKey(a.Name)] {
				continue
			}
			seen[searchKey(a.Name)] = true
			out = append(out, mapArtist(a.Name))
		}
	}
	return out
}

type artistGroup struct {
	Artist source.Artist
	Tracks []netease.Track
}

func artistsFrom(rows []netease.Track) []artistGroup {
	groups := make([]artistGroup, 0)
	byKey := map[string]int{}
	seenTrack := []map[int64]bool{}
	for _, t := range rows {
		for _, a := range t.Artists {
			name := strings.TrimSpace(a.Name)
			key := searchKey(name)
			if key == "" {
				continue
			}
			i, ok := byKey[key]
			if !ok {
				i = len(groups)
				byKey[key] = i
				groups = append(groups, artistGroup{Artist: mapArtist(name)})
				seenTrack = append(seenTrack, map[int64]bool{})
			}
			if name < groups[i].Artist.Name {
				groups[i].Artist.Name = name
				groups[i].Artist.Ref = artistRef(name)
			}
			if !seenTrack[i][t.ID] {
				seenTrack[i][t.ID] = true
				groups[i].Tracks = append(groups[i].Tracks, t)
			}
		}
	}
	sortArtists(groups)
	return groups
}

func findAlbum(groups []albumGroup, ref source.Ref) (albumGroup, bool) {
	for _, g := range groups {
		if g.Album.Ref == ref || strconv.FormatInt(g.Album.NumericID, 10) == ref.ID {
			return g, true
		}
	}
	return albumGroup{}, false
}

func findArtist(groups []artistGroup, ref source.Ref) (artistGroup, bool) {
	for _, g := range groups {
		if g.Artist.Ref == ref || strconv.FormatInt(g.Artist.NumericID, 10) == ref.ID {
			return g, true
		}
	}
	return artistGroup{}, false
}

// Numeric page targets use 48 bits of the same stable digest as the full local group ref.
func groupNumber(ref source.Ref) int64 {
	_, hash, _ := strings.Cut(ref.ID, ":")
	n, _ := strconv.ParseInt(hash[:12], 16, 64)
	return n
}
