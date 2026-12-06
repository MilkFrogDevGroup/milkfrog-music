package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// A phone with the native skin keeps the platform's accent. The role must
// follow the legacy field, since Apply writes the roles last.
func TestPhoneNativeKeepsPlatformAccent(t *testing.T) {
	was := phone
	phone = true
	defer func() { phone = was }()

	a := newTestApp()
	th := ui.LightTheme()
	got := *th
	a.paintTheme(&got)
	if got.Accent != th.Accent || got.AccentText != th.AccentText {
		t.Fatalf("accent = %v/%v, want %v/%v", got.Accent, got.AccentText, th.Accent, th.AccentText)
	}
}
