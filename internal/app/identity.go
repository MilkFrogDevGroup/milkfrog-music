package app

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"milkfrog-music/internal/source"
)

var privateRefs sync.Map // Stable UI handles only. Requests always carry the original Ref.

// legacyID is the numeric id the compatibility models and the NetEase API
// still ask for. It is only for callers that cannot take a source.Ref; a
// non-numeric ref is an error, never a silent zero. Local file refs are
// lossless because the library's own id is the number after file:.
func legacyID(ref source.Ref) (int64, error) {
	if (ref.Source.Private() || ref.Source == source.SourceBilibili) && ref.ID != "" {
		sum := sha256.Sum256([]byte(string(ref.Source) + "\x00" + ref.ID))
		key := int64(binary.LittleEndian.Uint64(sum[:])&((1<<61)-1)) | 1<<61
		prev, _ := privateRefs.LoadOrStore(key, ref)
		if prev != ref {
			return 0, fmt.Errorf("private identity collision")
		}
		return key, nil
	}
	id := ref.ID
	if ref.Source == source.SourceLocal {
		id = strings.TrimPrefix(id, "file:")
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("ref %q of source %q has no numeric compatibility id: %w", ref.ID, ref.Source, err)
	}
	return n, nil
}

// routeLegacyID is the numeric id a skin scene needs for a page target. It is
// a view-boundary helper: pages that carry a ref still pass it to the
// catalogue, while the scene format still names objects by int64.
func routeLegacyID(r route) int64 {
	id, _ := legacyID(r.ref)
	return id
}

// refFromID names an object of the active source by its source-local numeric
// id, for the parts of the UI whose targets still carry only an int64. A
// negative id is a scanned local file, whose ref keeps its file: prefix.
func refFromID(id int64) source.Ref {
	if id < 0 {
		return source.Ref{Source: source.SourceLocal, ID: "file:" + strconv.FormatInt(id, 10)}
	}
	return catalogRef(id)
}

// routeHasRef reports whether a route names an object: a NetEase id of 0 is
// no object, while a non-numeric source ref is an object of its own.
func routeHasRef(r route) bool {
	if r.ref.ID == "" {
		return false
	}
	id, err := legacyID(r.ref)
	return err != nil || id != 0
}

func restorePrivateLinks(t catalogTrack) {
	if t.Ref.Source.Private() || t.Ref.Source == source.SourceBilibili {
		_, _ = legacyID(t.Ref)
		for _, r := range t.PrivateLinks {
			if r.Source == t.Ref.Source {
				_, _ = legacyID(r)
			}
		}
	}
}
