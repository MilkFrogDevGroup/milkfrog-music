//go:build android || ios

package main

import (
	"log"

	"milkfrog-music/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
