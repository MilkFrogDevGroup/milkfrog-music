//go:build !android && !ios

package stems

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
)

// Worker is the entry point of a child process that separates: args are its
// flags, and it prints a JSON line to stdout for each chunk, then one when it
// is done, so that the app which started it can show how far it is. It exits
// 0 on success, 1 on an error or an interrupt, which leaves no part of a stem
// behind.
func Worker(args []string) int {
	fs := flag.NewFlagSet("stems", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	root := fs.String("root", "", "the directory the model and runtime are in")
	mode := fs.Int("mode", 0, "how many stems: 4 or 6")
	input := fs.String("input", "", "the mix to separate, as WriteMix wrote it")
	frames := fs.Int64("frames", 0, "the mix's frames")
	out := fs.String("out", "", "the directory to write the stems into")
	// The value is parsed here rather than by flag.Bool, which treats a
	// separate "false" as a positional argument and leaves the GPU on.
	// This takes both "-gpu=false" and "-gpu false".
	gpu := fs.String("gpu", "false", "run on the GPU through the CUDA runtime, where this platform has one")
	if err := fs.Parse(args); err != nil {
		return 1
	}
	gpuOn, err := strconv.ParseBool(*gpu)
	if err != nil {
		fmt.Fprintln(os.Stderr, "stems: -gpu is true or false")
		return 1
	}
	if *root == "" || *input == "" || *out == "" || *frames <= 0 {
		fmt.Fprintln(os.Stderr, "stems: -root, -input, -frames and -out are required")
		return 1
	}
	m := Mode(*mode)
	if m != Four && m != Six {
		fmt.Fprintln(os.Stderr, "stems: -mode is 4 or 6")
		return 1
	}
	UseGPU(gpuOn)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = Store{Root: *root}.Separate(ctx, m, *input, *frames, *out, func(done, total int64) {
		fmt.Printf(`{"chunk":%d,"chunks":%d}`+"\n", done, total)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if FellBack() {
		fmt.Println(`{"fallback":true}`)
	}
	fmt.Println(`{"done":true}`)
	return 0
}
