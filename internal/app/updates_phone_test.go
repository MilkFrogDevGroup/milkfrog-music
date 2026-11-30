package app

import (
	"context"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	cases := []struct {
		latest, current string
		newer           bool
	}{
		{"0.4.0", "0.3.0", true},
		{"v0.4.0", "0.3.0", true},
		{"0.10.0", "0.9.9", true},
		{"1.0", "0.9.9", true},
		{"0.3.0", "0.3.0", false},
		{"0.2.9", "0.3.0", false},
		{"0.3.0", "", true},
	}
	for _, c := range cases {
		if got := newerVersion(c.latest, c.current); got != c.newer {
			t.Errorf("newerVersion(%q, %q) = %v, want %v", c.latest, c.current, got, c.newer)
		}
	}
}

// A check offers the APK of the phone's own ABI, and nothing when the
// version that runs is the newest.
func TestCheckRelease(t *testing.T) {
	rel := release{
		TagName: "v0.4.0",
		Body:    "### 界面\n\n- 新主题\n- 新的播放页",
		Assets: []releaseAsset{
			{Name: "milkfrog-source-tools-arm64-v8a.apk", URL: "https://example.com/tools.apk"},
			{Name: "milkfrog-music-0.4.0-arm64-v8a.apk", URL: "https://example.com/arm64.apk"},
			{Name: "milkfrog-music-0.4.0-armv7a.apk", URL: "https://example.com/v7a.apk"},
			{Name: "milkfrog-music-0.4.0.aab", URL: "https://example.com/bundle.aab"},
		},
	}
	restore := fetchRelease
	t.Cleanup(func() { fetchRelease = restore })
	fetchRelease = func(context.Context) (release, error) { return rel, nil }

	got, err := checkRelease(context.Background(), "0.3.0", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if got.version != "0.4.0" || got.url != "https://example.com/arm64.apk" || got.notes == "" {
		t.Fatalf("arm64 release = %+v", got)
	}
	if got.notes != "界面\n- 新主题\n- 新的播放页" {
		t.Fatalf("notes = %q", got.notes)
	}

	got, err = checkRelease(context.Background(), "0.3.0", "arm")
	if err != nil {
		t.Fatal(err)
	}
	if got.url != "https://example.com/v7a.apk" {
		t.Fatalf("arm release url = %q", got.url)
	}

	// The version that runs is the newest: nothing to offer.
	got, err = checkRelease(context.Background(), "0.4.0", "arm64")
	if err != nil {
		t.Fatal(err)
	}
	if !got.checked || got.version != "" || got.url != "" {
		t.Fatalf("up to date check = %+v", got)
	}

	// A release with only the optional component must not offer it as a main app update.
	fetchRelease = func(context.Context) (release, error) {
		return release{TagName: "v0.4.0", Assets: rel.Assets[:1]}, nil
	}
	if _, err := checkRelease(context.Background(), "0.3.0", "arm64"); err == nil {
		t.Fatal("offered a release without a phone build")
	}
}
