package island

import (
	"github.com/egoist/mygo/ui"
	"rookie-music/internal/artcolor"
)

const particleLightness = .70

func particleColor(c ui.Color) ui.Color {
	return artcolor.ClampLightness(c, particleLightness, 1)
}
