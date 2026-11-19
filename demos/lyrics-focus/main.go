// Lyrics Focus is an offline MyGo UI study. Its clock simulates playback;
// it does not create an audio engine or an Android media service.
package main

import (
	"log"
	"os"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	a := newDemo()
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
		mygo.SystemBars.SetStyle(mygo.BarStyleLight)
		mygo.NewWindow(mygo.WindowOptions{
			Title: "Milkfroge Music · UI Demo", Width: 426, Height: 916,
			BackgroundColor: "#9381ad", Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
