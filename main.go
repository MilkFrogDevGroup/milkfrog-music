package main

import (
	"log"
	"os"

	"milkfrog-music/internal/app"
)

func main() {
	run := app.Run
	if len(os.Args) == 2 && os.Args[1] == "--verify-qq-login" {
		run = app.RunQQValidation
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}
