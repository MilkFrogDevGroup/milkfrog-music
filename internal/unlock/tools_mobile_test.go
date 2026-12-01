package unlock

import (
	"os"
	"path/filepath"
	"testing"
)

// An app update must not pair its new native runtime with the old app's extracted script and libraries.
func TestAndroidPreparedToolsBelongToCurrentAPK(t *testing.T) {
	root := t.TempDir()
	bin, stage := filepath.Join(root, "lib"), filepath.Join(root, "installed-fixture")
	script := filepath.Join(stage, "yt-dlp")
	apk := filepath.Join(root, "base.apk")
	files := map[string]string{
		filepath.Join(root, "installed.json"):               `{"yt-dlp":"installed-fixture/yt-dlp"}`,
		script:                                              "script",
		filepath.Join(bin, "libpython.so"):                  "python",
		filepath.Join(bin, "libqjs.so"):                     "quickjs",
		filepath.Join(stage, "python/usr/etc/tls/cert.pem"): "cert",
	}
	for name, contents := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if got := preparedAndroidToolPaths(root, bin, apk); got.youtubeReady() {
		t.Fatal("unmarked tools left by an old component are still accepted")
	}
	if err := os.WriteFile(filepath.Join(stage, "app-path"), []byte(apk), 0600); err != nil {
		t.Fatal(err)
	}
	if got := preparedAndroidToolPaths(root, bin, apk); !got.youtubeReady() || got.YtDlp != script {
		t.Fatalf("prepared tools for the current APK were not selected: %+v", got)
	}
	if got := preparedAndroidToolPaths(root, bin, filepath.Join(root, "update", "base.apk")); got.youtubeReady() {
		t.Fatal("the updated APK retained stale tools")
	}
}
