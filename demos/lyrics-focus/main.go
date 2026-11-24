// Lyrics Focus is an offline MyGo UI study. Its clock simulates playback;
// Android exposes that clock through a system MediaSession; there is no audio engine.
package main

import (
	"log"
	"os"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"rookie-music/demos/lyrics-focus/mediasession"
)

func main() {
	a := newDemo()
	a.openHome()
	// Read before the UI loop. Use the device's stock CJK sans face so an OEM
	// handwriting theme does not change the typography of this reference demo.
	var fontData []byte
	if runtime.GOOS == "android" {
		fontData, _ = os.ReadFile("/system/fonts/NotoSansCJK-Regular.ttc")
	}
	mygo.App.WhenReady(func() {
		if len(fontData) > 0 {
			if err := ui.RegisterFont(fontData, "Lyrics Demo Sans"); err != nil {
				log.Printf("demo font: %v", err)
			} else {
				a.font = "Lyrics Demo Sans"
			}
			fontData = nil
		}
		a.setSystemBars = func(dark bool) {
			style := mygo.BarStyleDark
			if dark {
				style = mygo.BarStyleLight
			}
			mygo.SystemBars.SetStyle(style)
		}
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: "Milkfroge Music · UI Demo", Width: 426, Height: 916,
			BackgroundColor: "#9381ad", Content: ui.View(a.view),
		})
		if runtime.GOOS == "android" {
			a.bindPlatform(w)
			a.anchor = time.Now()
			a.media = mediasession.Open(func(cmd mediasession.Command) {
				// Plugin events already run on MyGo's main thread. The model
				// continues to handle commands without a visible Activity.
				a.mediaCommand(cmd, time.Now())
				w.Invalidate()
			})
			a.syncMedia(time.Now())
			mygo.App.OnQuit(a.media.Close)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
