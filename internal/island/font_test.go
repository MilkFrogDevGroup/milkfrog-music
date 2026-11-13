package island

import (
	"errors"
	"testing"
)

// resetFonts forgets what the text system was given: the tests start from a
// process that downloaded nothing.
func resetFonts() {
	fonts.Lock()
	fonts.registered, fonts.inUse = false, false
	fonts.Unlock()
}

// The lyrics are set in the downloaded font only while it is in use, and it
// is handed to the text system once.
func TestFontFamily(t *testing.T) {
	resetFonts()
	defer resetFonts()
	old := registerFont
	defer func() { registerFont = old }()
	register := 0
	registerFont = func([]byte, string) error { register++; return nil }

	if got := Family(); got != systemFamily {
		t.Fatalf("family %q without a downloaded font", got)
	}
	if err := Register([]byte("font")); err != nil {
		t.Fatal(err)
	}
	if got, want := Family(), extendedFamily+", "+systemFamily; got != want {
		t.Fatalf("family %q with the downloaded font, want %q", got, want)
	}
	// Going back to the system's font, and choosing the downloaded one again,
	// do not hand it over a second time.
	Release()
	if InUse() || Family() != systemFamily {
		t.Fatal("the downloaded font still comes first after Release")
	}
	if err := Register([]byte("font")); err != nil || register != 1 {
		t.Fatalf("handed the font over %d times: %v", register, err)
	}

	// A font the text system refuses is not one the lyrics are set in.
	resetFonts()
	registerFont = func([]byte, string) error { return errors.New("not a font") }
	if err := Register([]byte("broken")); err == nil {
		t.Fatal("registered a font the text system refused")
	}
	if InUse() {
		t.Fatal("a font that failed to register comes first")
	}
}
