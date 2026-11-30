package app

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// A phone has no updater of its own: mygo's replaces an app installed as a
// bundle or a directory, and Android installs from an APK. It checks the
// release the website links instead, and offers the APK of its own ABI in
// the browser.
const releaseRepo = "MilkFrogDevGroup/milkfrog-music"

var (
	// fetchRelease and openRelease are swapped by tests.
	fetchRelease = fetchLatestRelease
	openRelease  = func(url string) { _ = mygo.Shell.OpenExternal(url) }
	appVersion   = mygo.App.Version
)

// releaseState is the phone's last check of the release feed.
type releaseState struct {
	checking bool
	checked  bool
	version  string // the newest release's version, empty when up to date
	notes    string // its notes, as the row shows them
	url      string // its APK for this phone
	err      string
	// Tests supply a main-thread dispatcher without opening a native window.
	run func(func())
}

type release struct {
	TagName string         `json:"tag_name"`
	Body    string         `json:"body"`
	Assets  []releaseAsset `json:"assets"`
}

type releaseAsset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// fetchLatestRelease reads GitHub's newest published release, which is
// never a draft or a prerelease.
func fetchLatestRelease(ctx context.Context) (release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.github.com/repos/"+releaseRepo+"/releases/latest", nil)
	if err != nil {
		return release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MilkFrog-Music")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return release{}, ctx.Err()
		}
		return release{}, errors.New("无法连接 GitHub，请检查网络后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return release{}, fmt.Errorf("GitHub 返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || len(data) == 1<<20 {
		return release{}, errors.New("无法读取新版本信息")
	}
	var rel release
	if err := json.Unmarshal(data, &rel); err != nil {
		return release{}, errors.New("无法解析新版本信息")
	}
	return rel, nil
}

// checkRelease asks the feed what runs here: a newer version with its notes
// and the APK for goarch, or nothing when the version running is the newest.
func checkRelease(ctx context.Context, current, goarch string) (releaseState, error) {
	rel, err := fetchRelease(ctx)
	if err != nil {
		return releaseState{}, err
	}
	s := releaseState{checked: true}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if !newerVersion(latest, current) {
		return s, nil
	}
	s.version, s.notes, s.url = latest, releaseNotes(rel.Body), apkAsset(rel, goarch)
	if s.url == "" {
		return s, errors.New("新版本还没有手机安装包，请稍后再试")
	}
	return s, nil
}

// startReleaseCheck asks for the newest release in the background, and
// redraws when the answer comes.
func (a *app) startReleaseCheck() {
	s := &a.release
	if s.checking {
		return
	}
	s.checking, s.err = true, ""
	run := s.run
	if run == nil {
		run = a.post
	}
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		next, err := checkRelease(ctx, appVersion(), runtime.GOARCH)
		run(func() {
			next.checking = false
			if err != nil {
				next.err = err.Error()
			}
			*s = next
		})
	}()
}

// versionParts reads the numbers of a version such as 0.10.0 or v1.2: the
// digits of each dotted part before any hyphen.
func versionParts(v string) []int {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if i := strings.IndexByte(v, '-'); i >= 0 {
		v = v[:i]
	}
	var parts []int
	for _, p := range strings.Split(v, ".") {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil {
			n = 0
		}
		parts = append(parts, n)
	}
	return parts
}

// newerVersion reports whether latest is a version after current, comparing
// each number, so 0.10.0 comes after 0.9.9.
func newerVersion(latest, current string) bool {
	a, b := versionParts(latest), versionParts(current)
	for i := 0; i < max(len(a), len(b)); i++ {
		x, y := 0, 0
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y
		}
	}
	return false
}

// apkAsset is the APK of a release for the ABI of the phone. The files are
// named after mygo.json's slug, the version and the ABI, as
// milkfrog-music-0.3.0-arm64-v8a.apk.
func apkAsset(rel release, goarch string) string {
	want := "arm64-v8a"
	if goarch == "arm" {
		want = "v7"
	}
	for _, a := range rel.Assets {
		if strings.HasSuffix(a.Name, ".apk") && strings.Contains(a.Name, want) {
			return a.URL
		}
	}
	for _, a := range rel.Assets {
		if strings.HasSuffix(a.Name, ".apk") {
			return a.URL
		}
	}
	return ""
}

// releaseNotes turns the Markdown of a release into the few lines the row
// shows: headings without their hashes, bullets as they are.
func releaseNotes(body string) string {
	var lines []string
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		line = strings.ReplaceAll(line, "**", "")
		if line == "" {
			continue
		}
		lines = append(lines, line)
	}
	text := strings.Join(lines, "\n")
	if r := []rune(text); len(r) > 600 {
		text = strings.TrimSpace(string(r[:600])) + "…"
	}
	return text
}

// releaseGroup is the settings' 关于 group on a phone: the version, a check
// of the newest release, and the APK it installs from.
func (a *app) releaseGroup(c *ui.Context, p palette, group func(string, func()), row func(string, string, func())) {
	s := &a.release
	group("关于", func() {
		desc := ""
		switch {
		case s.checking:
			desc = "正在检查新版本…"
		case s.err != "":
			desc = s.err
		case s.url != "":
			desc = "发现新版本 " + s.version
		case s.checked:
			desc = "已是最新版本"
		}
		row("当前版本 "+appVersion(), desc, func() {
			switch {
			case s.checking:
				ui.Text(c, "检查中…").FontSize(12).TextColor(p.muted)
			case s.url != "":
				if ui.Button(c.Key("phone-download"), "下载 "+s.version).Clicked() {
					openRelease(s.url)
				}
			default:
				if ui.Button(c.Key("phone-check-update"), "检查更新").Clicked() {
					a.startReleaseCheck()
				}
			}
		})
		if s.url != "" && s.notes != "" {
			ui.Column(c).Padding(12, 16).Gap(4).Children(func() {
				ui.Text(c, "更新内容").FontSize(12).FontWeight(600)
				ui.Text(c, s.notes).FontSize(11.5).TextColor(p.muted).LineHeight(1.45)
			})
		}
	})
}
