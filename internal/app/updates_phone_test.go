package app

import (
	"context"
	"testing"
)

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.4.0", "0.3.0", 1},
		{"v0.4.0", "0.3.0", 1},
		{"0.10.0", "0.9.9", 1},
		{"1.0", "0.9.9", 1},
		{"0.3.0", "0.3.0", 0},
		{"0.2.9", "0.3.0", -1},
		{"0.3.0", "", 1},
		// The alpha channel: a prerelease sorts under its own release, and
		// the builds of main sort among themselves.
		{"0.3.4-alpha.20261203072114.1", "0.3.3", 1},
		{"0.3.4", "0.3.4-alpha.20261203072114.1", 1},
		{"0.3.4-alpha.20261203072114.1", "0.3.4", -1},
		{"0.3.4-alpha.20261203073000.2", "0.3.4-alpha.20261203072114.1", 1},
		{"0.3.4-alpha.20261203072114.1", "0.3.4-alpha.20261203072114.1", 0},
		{"0.3.3", "0.3.4-alpha.20261203072114.1", -1},
	}
	for _, c := range cases {
		if got := compareVersion(c.a, c.b); got != c.want {
			t.Errorf("compareVersion(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
		if got := compareVersion(c.b, c.a); got != -c.want {
			t.Errorf("compareVersion(%q, %q) = %d, want %d", c.b, c.a, got, -c.want)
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

	got, err := checkRelease(context.Background(), "0.3.0", "arm64", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.version != "0.4.0" || got.url != "https://example.com/arm64.apk" || got.notes == "" {
		t.Fatalf("arm64 release = %+v", got)
	}
	if got.notes != "界面\n- 新主题\n- 新的播放页" {
		t.Fatalf("notes = %q", got.notes)
	}

	got, err = checkRelease(context.Background(), "0.3.0", "arm", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.url != "https://example.com/v7a.apk" {
		t.Fatalf("arm release url = %q", got.url)
	}

	// The version that runs is the newest: nothing to offer.
	got, err = checkRelease(context.Background(), "0.4.0", "arm64", false)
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
	if _, err := checkRelease(context.Background(), "0.3.0", "arm64", false); err == nil {
		t.Fatal("offered a release without a phone build")
	}
}

// The alpha channel reads the releases themselves and takes the highest
// version among them; with it off, the newest release is the one offered, and
// a phone already on an alpha is offered nothing until a newer release comes.
func TestAlphaChannelOnPhone(t *testing.T) {
	restore := fetchReleases
	t.Cleanup(func() { fetchReleases = restore })
	fetchReleases = func(context.Context) ([]release, error) {
		return []release{
			{TagName: "v0.3.3", Body: "- 正式版", Assets: []releaseAsset{
				{Name: "milkfrog-music-0.3.3-arm64-v8a.apk", URL: "https://example.com/0.3.3.apk"},
			}},
			{TagName: "v0.3.4-alpha.20261203072114.1", Body: "- 第一个", Assets: []releaseAsset{
				{Name: "milkfrog-music-0.3.4-alpha.20261203072114.1-arm64-v8a.apk", URL: "https://example.com/a1.apk"},
			}},
			{TagName: "v0.3.4-alpha.20261203073000.2", Body: "- 第二个", Assets: []releaseAsset{
				{Name: "milkfrog-music-0.3.4-alpha.20261203073000.2-arm64-v8a.apk", URL: "https://example.com/a2.apk"},
			}},
		}, nil
	}

	got, err := checkRelease(context.Background(), "0.3.3", "arm64", true)
	if err != nil {
		t.Fatal(err)
	}
	if got.version != "0.3.4-alpha.20261203073000.2" || got.url != "https://example.com/a2.apk" {
		t.Fatalf("the alpha channel offered %+v", got)
	}
	if got.notes != "- 第二个" {
		t.Fatalf("notes = %q", got.notes)
	}

	// On an alpha with the channel off, the release feed has nothing newer:
	// updates only move forward, so the next release is what comes.
	restoreFetch, restoreLatest := fetchReleases, fetchRelease
	t.Cleanup(func() { fetchReleases, fetchRelease = restoreFetch, restoreLatest })
	fetchRelease = func(context.Context) (release, error) {
		return release{TagName: "v0.3.3"}, nil
	}
	got, err = checkRelease(context.Background(), "0.3.4-alpha.20261203073000.2", "arm64", false)
	if err != nil {
		t.Fatal(err)
	}
	if got.version != "" {
		t.Fatalf("a release older than the alpha offered %+v", got)
	}
}
