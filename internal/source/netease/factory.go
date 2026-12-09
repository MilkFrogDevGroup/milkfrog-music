package netease

import (
	"context"

	"milkfrog-music/internal/source"
)

// Factory creates read-only NetEase sources. Constructing it does no I/O;
// Open is called by the registry on first use, so a source the listener never
// opens cannot delay startup or touch the network.
type Factory struct{}

var _ source.SourceFactory = Factory{}

// NewFactory returns the NetEase factory for the source registry.
func NewFactory() source.SourceFactory { return Factory{} }

func (Factory) Info() source.SourceInfo {
	return source.SourceInfo{
		ID:           source.SourceNetEase,
		DisplayName:  "网易云音乐",
		Capabilities: New().Capabilities(),
		BuiltIn:      true,
	}
}

func (Factory) Open(ctx context.Context, _ source.SourceConfig) (source.MusicSource, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return New(), nil
}
