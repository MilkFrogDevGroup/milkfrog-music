//go:build !android && !ios

package main

import (
	"log"
	"os"

	"milkfrog-music/internal/app"
	"milkfrog-music/internal/stems"
)

func main() {
	// A separation runs in a child process of the app, which holds the
	// model's memory and gives it back as it ends.
	if len(os.Args) > 1 && os.Args[1] == "stems-worker" {
		os.Exit(stems.Worker(os.Args[2:]))
	}
	run := app.Run
	if len(os.Args) == 2 && os.Args[1] == "--verify-qq-login" {
		run = app.RunQQValidation
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
