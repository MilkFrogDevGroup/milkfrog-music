package island

import (
	_ "embed"
	"fmt"
	"sync"

	"github.com/egoist/mygo/ui"
)

// Register this private, embedded copy before any retained layouts are shaped.
// Latin uses JetBrains Mono; Chinese/Japanese fall through to bundled WenKai.
const appFontFamily = "JetBrains Mono, LXGW WenKai, Microsoft YaHei UI, Segoe UI"

//go:embed assets/fonts/JetBrainsMono-Regular.ttf
var jetBrainsMonoRegular []byte

//go:embed assets/fonts/LXGWWenKai-Regular.ttf
var wenKaiRegular []byte

var fontOnce sync.Once

func registerFonts() {
	fontOnce.Do(func() {
		if err := ui.RegisterFont(jetBrainsMonoRegular, "JetBrains Mono"); err != nil {
			panic(fmt.Errorf("register bundled JetBrains Mono: %w", err))
		}
		if err := ui.RegisterFont(wenKaiRegular, "LXGW WenKai"); err != nil {
			panic(fmt.Errorf("register bundled LXGW WenKai: %w", err))
		}
	})
}
