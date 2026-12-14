// Package assets embeds artwork that ships with the app.
package assets

import "embed"

// Source artwork is named by source ID, as in internal/source.
//
//go:embed sources/*.svg sources/*.png
var sourceFiles embed.FS

// SourceSVG returns the logo for a source ID, or false when it has none.
func SourceSVG(id string) ([]byte, bool) {
	data, err := sourceFiles.ReadFile("sources/" + id + ".svg")
	if err != nil {
		return nil, false
	}
	return data, true
}

// SourcePNG returns the unmodified artwork for a raster source logo.
func SourcePNG(id string) ([]byte, error) {
	return sourceFiles.ReadFile("sources/" + id + ".png")
}
