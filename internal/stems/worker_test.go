//go:build !android && !ios

package stems

import (
	"path/filepath"
	"testing"
)

// The worker reads -gpu false as CPU and -gpu=true as GPU: a flag.Bool used
// to leave the GPU on when the app passed the value as a separate argument.
func TestWorkerGPUFlag(t *testing.T) {
	defer UseGPU(false)
	for _, tc := range []struct {
		name string
		args []string
		want bool
	}{
		{"separate false", []string{"-gpu", "false"}, false},
		{"separate true", []string{"-gpu", "true"}, true},
		{"attached false", []string{"-gpu=false"}, false},
		{"attached true", []string{"-gpu=true"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			UseGPU(!tc.want)
			dir := t.TempDir()
			args := []string{
				"-root", dir, "-mode", "4", "-input", filepath.Join(dir, "mix.f32"),
				"-frames", "1", "-out", dir,
			}
			args = append(args, tc.args...)
			if code := Worker(args); code != 1 {
				t.Fatalf("Worker with a missing model returned %d, want 1", code)
			}
			if got := useGPU.Load(); got != tc.want {
				t.Fatalf("Worker with %q set UseGPU to %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}
