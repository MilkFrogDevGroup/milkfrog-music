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

	"milkfrog-music/internal/skin"
)

// A phone has no updater of its own: mygo's replaces an app installed as a
// bundle or a directory, and Android installs from an APK. It checks the
// release the website links instead, and offers the APK of its own ABI in
// the browser.
const releaseRepo = "MilkFrogDevGroup/milkfrog-music"

var (
	// fetchRelease, fetchReleases and openRelease are swapped by tests.
	fetchRelease  = fetchLatestRelease
	fetchReleases = fetchPublishedReleases
	openRelease   = func(url string) { _ = mygo.Shell.OpenExternal(url) }
	appVersion    = mygo.App.Version
)

// releaseState is the phone's last check of the release feed.
type releaseState struct {
	checking bool
	checked  bool
	version  string // the newest release's version, empty when up to date
	notes    string // its notes, as the row shows them
	url      string // its APK for this phone
	err      string
	// auto is a check the app started itself, which may ask about what it
	// found rather than wait for the listener to open the settings.
	auto bool
	// Tests supply a main-thread dispatcher without opening a native window.
	run func(func())
}

// updatePrompt asks, once the app found a newer release by itself, whether
// to install it now, be reminded later, or skip that version.
type updatePrompt struct {
	open bool
}

// updateNow is the clock the check reads; tests move it.
var updateNow = time.Now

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
	var rel release
	err := githubGet(ctx, "https://api.github.com/repos/"+releaseRepo+"/releases/latest", &rel, 1<<20)
	if err != nil {
		return release{}, err
	}
	return rel, nil
}

// fetchPublishedReleases reads the releases GitHub publishes, newest first,
// which is the alpha channel's feed: the updater reads the same for the
// desktop when prereleases are on.
func fetchPublishedReleases(ctx context.Context) ([]release, error) {
	var rels []release
	err := githubGet(ctx, "https://api.github.com/repos/"+releaseRepo+"/releases?per_page=30", &rels, 4<<20)
	if err != nil {
		return nil, err
	}
	return rels, nil
}

// githubGet reads the JSON of url into v, or a message fit for the row.
func githubGet(ctx context.Context, url string, v any, limit int64) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "MilkFrog-Music")
	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return errors.New("无法连接 GitHub，请检查网络后重试")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GitHub 返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit))
	if err != nil || int64(len(data)) == limit {
		return errors.New("无法读取新版本信息")
	}
	if err := json.Unmarshal(data, v); err != nil {
		return errors.New("无法解析新版本信息")
	}
	return nil
}

// checkRelease asks the feed what runs here: a newer version with its notes
// and the APK for goarch, or nothing when the version running is the newest.
// A channel that offers prereleases reads the releases themselves, as the
// updater does for the desktop, and takes the highest version among them.
func checkRelease(ctx context.Context, current, goarch string, prereleases bool) (releaseState, error) {
	var (
		rel release
		err error
	)
	if prereleases {
		rel, err = fetchNewestRelease(ctx)
	} else {
		rel, err = fetchRelease(ctx)
	}
	if err != nil {
		return releaseState{}, err
	}
	s := releaseState{checked: true}
	latest := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if compareVersion(latest, current) <= 0 {
		return s, nil
	}
	s.version, s.notes, s.url = latest, releaseNotes(rel.Body), apkAsset(rel, goarch)
	if s.url == "" {
		return s, errors.New("新版本还没有手机安装包，请稍后再试")
	}
	return s, nil
}

// fetchNewestRelease picks the published release of the highest version.
func fetchNewestRelease(ctx context.Context) (release, error) {
	rels, err := fetchReleases(ctx)
	if err != nil {
		return release{}, err
	}
	var newest release
	for _, rel := range rels {
		if rel.TagName == "" {
			continue
		}
		if newest.TagName == "" || compareVersion(rel.TagName, newest.TagName) > 0 {
			newest = rel
		}
	}
	if newest.TagName == "" {
		return release{}, errors.New("没有找到任何发布版本")
	}
	return newest, nil
}

// startReleaseCheck asks for the newest release in the background, and
// redraws when the answer comes. A check the app started itself asks about
// what it found, unless the listener skipped that version or put it off.
func (a *app) startReleaseCheck(auto bool) {
	s := &a.release
	if s.checking {
		return
	}
	s.checking, s.err, s.auto = true, "", auto
	run := s.run
	if run == nil {
		run = a.post
	}
	a.redraw()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		next, err := checkRelease(ctx, appVersion(), runtime.GOARCH, a.settings.AlphaUpdates)
		run(func() {
			next.checking = false
			if err != nil {
				next.err = err.Error()
			}
			*s = next
			if auto && err == nil && updateWanted(a.settings, next.version, updateNow()) {
				a.upd.open = true
			}
		})
	}()
}

// startAutoReleaseCheck looks for a newer release as the app starts, unless
// the listener turned that off or asked to be reminded later.
func (a *app) startAutoReleaseCheck() {
	if !a.settings.CheckUpdates || a.settings.UpdateRemindAt > updateNow().Unix() {
		return
	}
	a.startReleaseCheck(true)
}

// updateWanted reports whether an automatic check may ask about version: not
// one the listener skipped, and not while a reminder is pending.
func updateWanted(s settings, version string, now time.Time) bool {
	if version == "" || s.SkippedVersion == version {
		return false
	}
	return s.UpdateRemindAt == 0 || now.Unix() >= s.UpdateRemindAt
}

// remindUpdateLater keeps the release for another day, and asks again then.
func (a *app) remindUpdateLater() {
	a.settings.UpdateRemindAt = updateNow().Add(remindInterval).Unix()
	a.settings.save()
	a.upd.open = false
}

// skipUpdateVersion stops asking about the release found.
func (a *app) skipUpdateVersion() {
	a.settings.SkippedVersion = a.release.version
	a.settings.save()
	a.upd.open = false
}

// remindInterval is how long 晚点提醒 waits before asking about a release
// again.
const remindInterval = 24 * time.Hour

// compareVersion orders two versions as the updater does, so the phone and
// the desktop agree about what is newer: numbers part by part, a release
// after the prereleases under the same numbers (1.2.3 after 1.2.3-beta.1),
// and prerelease parts part by part (beta.2 after beta.10 by number, and
// alpha before beta).
func compareVersion(a, b string) int {
	a, b = strings.TrimPrefix(a, "v"), strings.TrimPrefix(b, "v")
	a, _, _ = strings.Cut(a, "+")
	b, _, _ = strings.Cut(b, "+")
	ar, apre, _ := strings.Cut(a, "-")
	br, bpre, _ := strings.Cut(b, "-")
	if c := compareFields(ar, br); c != 0 {
		return c
	}
	switch {
	case apre == bpre:
		return 0
	case apre == "":
		return 1
	case bpre == "":
		return -1
	}
	return compareFields(apre, bpre)
}

// compareFields compares the dotted parts of a version: numbers by value, so
// 0.10.0 comes after 0.9.9, and a number before a word.
func compareFields(a, b string) int {
	af, bf := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(af) || i < len(bf); i++ {
		var x, y string
		if i < len(af) {
			x = af[i]
		}
		if i < len(bf) {
			y = bf[i]
		}
		xn, xerr := strconv.Atoi(x)
		yn, yerr := strconv.Atoi(y)
		switch {
		case x == y:
			continue
		case x == "":
			return -1
		case y == "":
			return 1
		case xerr == nil && yerr == nil:
			if xn < yn {
				return -1
			}
			if xn > yn {
				return 1
			}
		case xerr == nil:
			return -1 // numbers sort before words
		case yerr == nil:
			return 1
		default:
			return strings.Compare(x, y)
		}
	}
	return 0
}

// apkAsset is the APK of a release for the ABI of the phone. The files are
// named after mygo.json's slug, the version and the ABI, as
// milkfrog-music-0.3.0-arm64-v8a.apk.
func apkAsset(rel release, goarch string) string {
	var suffixes []string
	switch goarch {
	case "arm64":
		suffixes = []string{"-arm64-v8a.apk"}
	case "arm":
		suffixes = []string{"-armeabi-v7a.apk", "-armv7a.apk"}
	case "amd64":
		suffixes = []string{"-x86_64.apk"}
	}
	for _, suffix := range suffixes {
		for _, asset := range rel.Assets {
			if asset.Name == "milkfrog-music-"+strings.TrimPrefix(rel.TagName, "v")+suffix {
				return asset.URL
			}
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
func (a *app) releaseGroup(c *ui.Context, p skin.Tokens, group func(string, func()), row func(string, string, func())) {
	s := &a.release
	group("关于", func() {
		row("自动检查更新", "打开应用时检查新版本，发现后提醒", func() {
			if ui.Switch(c.Key("phone-auto-check"), &a.settings.CheckUpdates).Label("自动检查更新").Changed() {
				a.settings.save()
			}
		})
		// The desktop's updater has the same row: on a phone the check reads
		// the releases itself, and takes the highest version among them.
		row("阿尔法更新渠道", "跟随 main 的构建，比正式版新但不保证稳定；关闭后会停留在当前阿尔法版，直到下一个正式版", func() {
			on := a.settings.AlphaUpdates
			if ui.Switch(c.Key("phone-alpha"), &on).Label("阿尔法更新渠道").Changed() {
				a.settings.AlphaUpdates = on
				a.settings.save()
				// Answer the choice now rather than at the next start.
				a.startReleaseCheck(false)
			}
		})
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
				ui.Text(c, "检查中…").FontSize(12).TextColor(p.Muted)
			case s.url != "":
				// The settings ask about a release through the same dialog a
				// start does, so both places offer 更新, 晚点提醒 and 跳过此版本.
				if ui.Button(c.Key("phone-download"), "更新到 "+s.version).Clicked() {
					a.showReleasePrompt()
				}
			default:
				if ui.Button(c.Key("phone-check-update"), "检查更新").Clicked() {
					a.startReleaseCheck(false)
				}
			}
		})
	})
}

// showReleasePrompt asks about the release the last check found. The settings
// open it as the start of the app does: one dialog, whether it came by itself
// or from 更新到.
func (a *app) showReleasePrompt() {
	if a.release.url == "" {
		return
	}
	a.upd.open = true
	a.redraw()
}

// releasePrompt asks about a release an automatic check found: install it
// now, be reminded in a day, or skip that version for good. It shows the
// notes the check brought, so the answer needs no trip to the settings.
func (a *app) releasePrompt(c *ui.Context) {
	d := &a.upd
	s := &a.release
	if s.url == "" {
		return
	}
	p := a.palette(c)
	ui.DialogBase(c.Key("update-prompt"), &d.open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.35))
		panel.Width(380).Padding(24).Radius(18).Gap(12).
			Background(p.BG).Border(1, p.Hairline).Shadow(0, 24, 60, -12, ui.RGBA(0, 0, 0, 0.4)).
			Transition(ui.ElementTransition{Animation: &ui.Snappy, Enter: &ui.Motion{Scale: 0.94}, Exit: &ui.Motion{Scale: 0.96}})
		ui.Text(c, "发现新版本 "+s.version).FontSize(17).FontWeight(700)
		ui.Text(c, "当前版本 "+appVersion()).FontSize(12).TextColor(p.Muted)
		if s.notes != "" {
			ui.Scroll(c.Key("update-notes")).MaxHeight(200).Children(func() {
				ui.Text(c, s.notes).FontSize(12).TextColor(p.Muted).LineHeight(1.5)
			})
		}
		ui.Column(c).Gap(8).Margin(4, 0, 0, 0).Children(func() {
			if pillButton(c.Key("update-now"), nil, "更新", p.Accent, p.OnAccent).Clicked() {
				openRelease(s.url)
				d.open = false
			}
			ui.Row(c).Gap(10).Children(func() {
				if pillButton(c.Key("update-later"), nil, "晚点提醒", p.Hover.Over(p.BG), p.Text).Clicked() {
					a.remindUpdateLater()
				}
				if pillButton(c.Key("update-skip"), nil, "跳过此版本", p.Hover.Over(p.BG), p.Muted).Clicked() {
					a.skipUpdateVersion()
				}
			})
		})
	})
}
