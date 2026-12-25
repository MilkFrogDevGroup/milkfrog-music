# 奶蛙音乐 · MilkFrog Music

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/milkfrog-music)

![奶蛙音乐的桌面版](website/public/shots/desktop-home.webp)

奶蛙音乐是一个第三方的网易云音乐客户端，fork 自 [egoist/mygo-music](https://github.com/egoist/mygo-music)，用 [MyGo](https://github.com/egoist/mygo) 构建，原生界面，没有 WebView。上游是本地文件播放器、靠插件扩展；这个 fork 把音乐源换成了网易云，并补上奶蛙自己的界面、手机端与补源。

官网、下载与截图：<https://music.naiwagroup.bond/> · 仓库：<https://github.com/MilkFrogDevGroup/milkfrog-music>

支持 macOS 13+（Apple 芯片 / Intel）、Windows x64 / ARM64、Linux x64 / ARM64，以及 Android（arm64-v8a / armeabi-v7a）。

## 功能

**发现与搜索**

- 每日推荐、推荐歌单、排行榜、我的歌单
- 私人 FM（推荐 / 熟悉 / 探索）与心动模式
- 搜索单曲、歌手、专辑、用户与播客；输入时给搜索建议，保留搜索历史
- 歌手页的热门、最新、专辑与动态，关注歌手；专辑页与用户页
- 播客浏览、收听与订阅；节目可在本机转写成字幕，随播放滚动（sherpa-onnx + Qwen3-ASR-0.6B + Silero VAD，首次使用时下载，模型与字幕只留在本机）

**播放**

- 扫码登录，登录态保存在系统凭据存储
- 边下边播，标准 / 较高 / 极高 / 无损（FLAC）/ Hi-Res 音质
- 听过的歌曲缓存在本机，再次播放不用等
- 桌面侧栏和安卓「我的」可查看本机最近播放的 300 首歌曲，重播置顶，不同步到账号。
- 歌曲菜单 → 下载；在「本地歌曲」查看进度、重试或离线播放。默认保存至系统「音乐」目录，可在设置 → 缓存与下载中更换；「打开本地目录」始终打开当前下载目录。下载文件命名为 `歌名 - 歌手.mp3`，保留已有封面和专辑标签，缺少时使用曲目信息补齐。换目录不移动旧文件，清缓存也不会删除下载。
- 「本地歌曲」自动收录系统音乐目录及子目录中的 MP3、FLAC、M4A（AAC），桌面启动时在后台扫描，安卓首次进入本地歌曲页时请求音乐读取权限。停留在本地歌曲页也会自动刷新。根据文件标签、文件名和时长尝试匹配网易云；匹配成功后可看封面、歌词与评论。匹配失败也可播放原文件。只发送搜索信息，不上传音频。从列表移除扫描记录不会删除原文件，未更改的文件不会被自动加回。
- 音量均衡（默认关闭，可在「设置 → 实验性功能」中开启）：按整首响度在播放前校准（目标 −16 LUFS，真峰值 −1 dBTP）
- 智能过渡：在小节线上按速度与调性把下一首混进来，像 DJ 换碟
- 暂停与继续淡入淡出，拖动进度无杂音
- 退出再打开，从上次的队列与进度继续
- 喜欢歌曲、播放队列（封面墙，可拖可甩）、随机与循环

**歌词与界面**

- 逐字歌词与翻译；网易云取不到时按 QQ 音乐补，两家的缓存各记各的
- 正在播放页的律动视图与歌曲评论；间奏时热评浮上来
- 刘海播放器与词岛歌词（macOS / Windows）
- 浅色 / 深色 / 跟随系统；内置「奶蛙」与「原生」主题，也支持外部 TOML 皮肤与热重载
- 手机版按手机重排：发现 / 播客 / 我的三个标签，各自保留页面栈，返回键逐层退

## 自定义皮肤

除了内置的「奶蛙」和「原生」，还可以用一份 TOML 文件设计自己的皮肤：写一套浅色、一套深色，或者只写单套；颜色之外还能调整窗口与侧栏的透明度、模糊材质。桌面端把文件放进皮肤目录后会自动出现在「设置 → 外观」并立即生效，修改文件也会自动重载；Android 可以在同一处粘贴 `.toml` 皮肤代码保存，或删除已保存的皮肤。完整字段与模板见 [docs/skins.md](docs/skins.md)。

想让 AI Agent 帮忙设计，可以直接把下面的话发给它，不需要先克隆仓库：

> 阅读 https://raw.githubusercontent.com/MilkFrogDevGroup/milkfrog-music/main/skills/skin-design/SKILL.md ，我想要一个「雨夜墨绿玻璃」风格的奶蛙音乐皮肤。

[skills/skin-design/SKILL.md](skills/skin-design/SKILL.md) 可以单独阅读：它会让 Agent 自己探测当前系统、把用户目录解析成真实路径、创建对应皮肤目录并写入配色文件，同时检查对比度，不覆盖已有同名皮肤。桌面端由 Agent 直接落盘；Android 正式版的皮肤目录属于应用私有存储，需要在应用内「设置 → 外观」粘贴皮肤代码保存或删除。

## 补源

**补源**：网易云拿不到播放地址时，按 网易云 → 酷我 → YouTube 轮流找同一首歌，最多三轮，每个可用来源最多试三次，成功即停。酷我与 YouTube 的先后可以在 设置 → 音源 → 补源顺序 里对调，默认酷我优先；这一行只在「解锁灰色歌曲」与「YouTube 音源」都打开时出现。关掉补源就只试网易云；关掉 YouTube 就跳过 YouTube；付费电台节目不跨平台补源。预算：网易云单次 2 秒，酷我每轮 8 秒，YouTube 每轮 60 秒（含搜索、下载与转码）；预算不嵌套，切歌会取消旧的查源任务。`NM_QUEUE=1` 时日志记来源、轮次与耗时，不含签名下载地址。

YouTube 补源由应用自带的引擎完成：它自己搜索、解析并下载 AAC/M4A，在播放器内解码，不需要 yt-dlp，不需要 FFmpeg，也不需要 JavaScript 运行时，Windows、macOS、Linux、Android 一样。曲目没有 AAC 音轨（只有 Opus）时按「无可用音源」处理，不做转码。补源只用于音源，不用于歌词。补源需要当前网络能访问 YouTube；连不上时这首歌按没有音源跳过，累计两次连不上后本次运行不再询问 YouTube。

## 单实例与系统媒体

同一应用只运行一个实例；重复启动会显示并聚焦已有窗口（包括最小化或藏在托盘里的），不会再开一个播放器或系统媒体会话。

Windows 上通过系统媒体会话（SMTC）向 Fusion 提供歌名、歌手、封面、时长与播放进度，不需要桥接程序或 BetterNCM。播放就绪后每秒校准一次实际音频进度；暂停、继续和跳转沿用播放器的即时事件，暂停或加载时不推进。先开 Fusion 再播放；如果 Fusion 没自动选中，在它的音乐源里选本播放器对应的系统媒体会话。

Android 通过 Media3 的 `MediaSessionService` 发布锁屏与通知栏播放卡片，显示封面、歌名、歌手，也能播放、暂停与切歌；服务和界面在同一进程里，播放生命周期由服务负责。

## 下载与安装

官网下载页按系统列出当前版本：<https://music.naiwagroup.bond/download>

也可以一行命令装到用户目录，之后同样自动更新：

```bash
# macOS 与 Linux
curl -fsSL https://github.com/MilkFrogDevGroup/milkfrog-music/releases/latest/download/install.sh | sh
```

```powershell
# Windows PowerShell
irm https://github.com/MilkFrogDevGroup/milkfrog-music/releases/latest/download/install.ps1 | iex
```

Arch Linux 可以走 AUR 安装：

```bash
# yay
yay -S milkfrog-music-bin

# paru
paru -S milkfrog-music-bin
```

包名带 `-bin`，因为 AUR 上放的是预编译包：二进制、桌面图标和依赖声明都在里面，GTK3、libsecret 这些由 pacman 一起装上，之后跟着 `yay` / `paru -Syu` 一起更新。

Release 里的文件：

| 平台            | 文件                                                                                      |
| --------------- | ----------------------------------------------------------------------------------------- |
| macOS           | `milkfrog-music-<版本>-arm64.dmg`、`...-amd64.dmg`                                        |
| Windows         | `milkfrog-music-setup-<版本>-amd64.exe`、`...-arm64.exe`                                  |
| Debian / Ubuntu | `milkfrog-music_<版本>_amd64.deb`、`..._arm64.deb`                                        |
| Fedora / RHEL   | `milkfrog-music-<版本>-1.x86_64.rpm`、`...-1.aarch64.rpm`                                 |
| Arch Linux      | 走 AUR：`yay -S milkfrog-music-bin` 或 `paru -S milkfrog-music-bin`                       |
| Android         | `milkfrog-music-<版本>-arm64-v8a.apk`、`...-armeabi-v7a.apk`、`milkfrog-music-<版本>.aab` |

上表里除 Arch 外的文件，下载后可以对着 `SHA256SUMS` 核一遍：

```bash
shasum -a 256 -c SHA256SUMS --ignore-missing
```

macOS 包是 ad hoc 签名、没有公证，第一次打开要在 Finder 里右键 →「打开」。Linux 包依赖 GTK3、libsecret、PulseAudio / ALSA。

Android 换过包名，所以不是老应用的升级：0.2.x 的 `com.rookie.music` 不会自动升到 `bond.naiwagroup.music`，两个包可以并存，但数据不会带过去。桌面版的 bundle id 也换过，旧版本留在 Keychain 与数据目录里的东西不会带过来，要重新扫码登录。

## 应用身份

`mygo.json` 里的 `identifier`（`bond.naiwagroup.music`，官网域名倒过来）同时是 macOS / Windows / Linux 的 bundle id 与 Android 包名；换掉它等于换一个应用身份。显示名固定为 `MilkFrog Music`（奶蛙音乐），安装包前缀是 `milkfrog-music`；只改显示名不会影响登录、设置和缓存。

## 从源码构建

需要 Go 1.27.3 或更新（以 `go.mod` 为准）。

```bash
scripts/with-mygo-fix.sh go tool mygo dev         # 开发模式运行
scripts/with-mygo-fix.sh go tool mygo build       # 打包到 build/
scripts/with-mygo-fix.sh go test ./internal/...   # 测试
```

桌面和 Android 构建、测试都需要锁定版本的 MyGo 补丁（触摸、音频输出、首帧混音通知及 Android 旧版存储权限）。包装脚本在临时目录打补丁，不改模块缓存和 `go.mod`；Nix 构建使用同一套补丁。详见 [patches/README.md](patches/README.md)。

### Android

Android 与桌面共用一套代码，界面是手机布局。构建要 JDK 17：MyGo 模板（Gradle 9.1、AGP 8.13）只要 Java 17 工具链，默认 `java` 是 26 的机器上直接 `go tool mygo dev -platform android` 会失败（`* What went wrong: 26.0.2.1`）。用 `scripts/android.sh`，它会从 nix 取一个 JDK 17：

```bash
scripts/android.sh dev -platform android          # 装到手机并看日志
scripts/android.sh build -platform android/arm64  # 打包到 build/android/
```

`-platform android` 把三个 ABI 的 Go 库一起塞进一个约 32 MB 的包；侧载用 `android/arm64`（`arm64-v8a`）或 `android/arm`（`armeabi-v7a`），各出一个 14 MB 左右的包（arm64 实测 13.9 MB）。发到 Play 的 `.aab` 由商店按 ABI 拆分。Go 库在包里是压缩的，安装时才解到 `nativeLibraryDir`：`mygo.json` 的 `android.extractNativeLibs` 管这个，单个 ABI 包的 `abiFilters` 由 mygo 按实际的 Go 库自动给。

Android 用 `android/rookie.keystore` 里的上传密钥签名，口令在 `android/keystore.env`（`scripts/android.sh` 会读）。两个都不进仓库：CI 里密钥来自 `ANDROID_KEYSTORE`（base64），口令来自 `MYGO_ANDROID_KEYSTORE_PASSWORD` 与 `MYGO_ANDROID_KEY_PASSWORD`。

本地做 Windows 定制构建时，可以设 `MYGO_LDFLAGS="-X github.com/egoist/mygo.packageUpdateFeed= -X github.com/egoist/mygo.packageUpdateKey="` 再构建，禁用该构建的上游更新，防止本地修改被官方发行版覆盖。

发版流程（改版本号、写 CHANGELOG、打 tag、发布 draft）见 [RELEASING.md](RELEASING.md)。

## Nix / NixOS

仓库带有 `flake.nix`，仓库是公开的，可以直接从 GitHub 取：

```bash
nix run github:MilkFrogDevGroup/milkfrog-music
nix profile install github:MilkFrogDevGroup/milkfrog-music
```

作为 NixOS 模块启用（选项是 `programs.milkfrog-music`）：

```nix
# /etc/nixos/flake.nix
inputs.milkfrog-music.url = "github:MilkFrogDevGroup/milkfrog-music";
inputs.milkfrog-music.inputs.nixpkgs.follows = "nixpkgs";
```

```nix
# configuration.nix
imports = [inputs.milkfrog-music.nixosModules.default];
programs.milkfrog-music.enable = true;
```

然后照常 `sudo nixos-rebuild switch --flake .#主机名`。

模块默认启用 GNOME Keyring，登录态需要它提供的 Secret Service；已经在用 KWallet 等其他实现时，设 `programs.milkfrog-music.enableKeyring = false`。

在仓库里开发：

```bash
nix build
./result/bin/milkfrog-music
nix develop
```

Nix 只复制 git 跟踪的文件；第一次加完 flake 后先 `git add flake.nix flake.lock nix/ README.md .gitignore`（或直接提交），`nix build` 才能看到它们。播客转写用的 sherpa-onnx 运行库仍由应用首次使用时下载，没有打进 Nix 包。

`nix/package.nix` 里的 `vendorHash` 是 Go 模块集合的哈希，改了 `go.mod` / `go.sum` 之后它会过期。有 Nix 的话跑 `./scripts/nix-vendor-hash.sh`，它按 Nix 报的新值改好文件并把包构建一遍；CI 的 Nix job 失败时也会把该填的值写进运行摘要，手边没有 Nix 就把那一行换掉提交，下一次 Nix build 会验证。

## 目录

| 路径                                         | 内容                                           |
| -------------------------------------------- | ---------------------------------------------- |
| `main.go`、`internal/app`                    | 应用入口、界面、设置、导航与平台差异           |
| `internal/netease`                           | 网易云 API 客户端（eapi、登录、歌词与评论）    |
| `internal/player`                            | 播放、缓存、淡入淡出、定位与队列               |
| `internal/lyrics`、`internal/lyricsource`    | 歌词解析与多来源（网易云 / QQ 音乐）           |
| `internal/loudness`、`internal/analysis`     | 响度均衡，速度 / 小节 / 调性分析（智能过渡）   |
| `internal/island`                            | 词岛的绘制、粒子与字形扫光                     |
| `internal/unlock`                            | 补源：酷我、YouTube 与内置引擎                 |
| `internal/speech`                            | 播客转写（sherpa-onnx、Qwen3-ASR、Silero VAD） |
| `internal/artcolor`、`internal/androidmedia` | 封面色提取、Android 媒体会话                   |
| `website/`                                   | 官网（TanStack Start + Solid）                 |
| `skills/`                                    | 可独立阅读的 Agent 技能（奶蛙皮肤设计等）      |
| `nix/`、`scripts/`、`patches/`               | Nix 打包、构建脚本、MyGo 触摸补丁              |
| `resources/`、`icon/`                        | 图标（含矢量源）、粒子图集与图标生成器         |
| `docs/`                                      | 设计记录                                       |

## 文档

- [docs/loudness.md](docs/loudness.md)：预载式响度均衡的规则与取消行为
- [docs/lyrics-island.md](docs/lyrics-island.md)：词岛歌词在各平台的行为与字体
- [docs/skins.md](docs/skins.md)：外部皮肤的键表、配色规则与目录优先级
- [docs/android-media-session.md](docs/android-media-session.md)：Android 系统媒体卡片的调研与接入
- [website/README.md](website/README.md)：官网结构与下载页的更新方式
- [CHANGELOG.md](CHANGELOG.md)、[RELEASING.md](RELEASING.md)：每个版本改了什么、怎么发版

## 致谢

- [MyGo](https://github.com/egoist/mygo)：原生 UI 与应用框架
- [egoist/mygo-music](https://github.com/egoist/mygo-music)：本项目的上游，播放器骨架与界面基础来自这里
- [NeteaseCloudMusicApi](https://github.com/Binaryify/NeteaseCloudMusicApi)：eapi 加密与登录流程的参考
- [UnblockNeteaseMusic](https://github.com/UnblockNeteaseMusic/server)：补源思路的参考
- [folia-major](https://github.com/chthollyphile/folia-major)：歌词动画效果的参考
- [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx)、[Qwen3-ASR](https://github.com/QwenLM/Qwen3-ASR) 与 [Silero VAD](https://github.com/snakers4/silero-vad)：本机语音识别

本项目与网易云音乐官方无关，音乐版权归各权利人所有。

## 许可证

[AGPL-3.0](LICENSE)
