package local

import (
	"context"
	"path/filepath"

	"github.com/egoist/mygo"
	"milkfrog-music/internal/library"
	"milkfrog-music/internal/source"
)

// Factory opens a local source over a library index. An empty root means the
// same user-data/library directory the app uses.
type Factory struct {
	root string
}

// NewFactory returns a lazy local-source factory. root is the directory that
// holds system-music.json, not the music directory itself; an empty root uses
// DefaultRoot.
func NewFactory(root string) source.SourceFactory { return &Factory{root: root} }

// DefaultRoot is where the app keeps its library index.
func DefaultRoot() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "library"), nil
}

func (f *Factory) Info() source.SourceInfo {
	return source.SourceInfo{
		ID:           source.SourceLocal,
		DisplayName:  displayName,
		Capabilities: capabilities(),
		BuiltIn:      true,
	}
}

func (f *Factory) Open(ctx context.Context, cfg source.SourceConfig) (source.MusicSource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root := f.root
	if root == "" {
		root = cfg.Values["root"]
	}
	if root == "" {
		var err error
		root, err = DefaultRoot()
		if err != nil {
			return nil, sourceErr("Open", source.CodeConfig, false, err)
		}
	}
	music, err := library.OpenMusic(root)
	if err != nil {
		return nil, sourceErr("Open", source.CodeConfig, false, err)
	}
	return New(music), nil
}
