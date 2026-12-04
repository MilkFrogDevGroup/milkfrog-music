# 奶蛙音乐 · MilkFrog Music

[![Listed on Awesome MyGo](https://awesomemygo.dev/badge.svg)](https://awesomemygo.dev/apps/milkfrog-music)

![奶蛙音乐的桌面版](website/public/shots/desktop-home.webp)

奶蛙音乐是一个第三方的网易云音乐客户端，fork 自 [egoist/mygo-music](https://github.com/egoist/mygo-music)，用 [MyGo](https://github.com/egoist/mygo) 构建，原生界面，没有 WebView。上游是本地文件播放器、靠插件扩展；这个 fork 把音乐源换成了网易云，并补上奶蛙自己的界面、手机端与补源工具。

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
- 音量均衡：按整首响度在播放前校准（目标 −16 LUFS，真峰值 −1 dBTP）
- 智能过渡：在小节线上按速度与调性把下一首混进来，像 DJ 换碟
- 暂停与继续淡入淡出，拖动进度无杂音
- 退出再打开，从上次的队列与进度继续
- 喜欢歌曲、播放队列（封面墙，可拖可甩）、随机与循环

**歌词与界面**

- 逐字歌词与翻译；网易云取不到时按 QQ 音乐补，两家的缓存各记各的
- 正在播放页的律动视图与歌曲评论；间奏时热评浮上来
- 刘海播放器与词岛歌词（macOS / Windows）
- 浅色 / 深色 / 跟随系统；「奶蛙」与「原生」两套主题可切换
- 手机版按手机重排：发现 / 播客 / 我的三个标签，各自保留页面栈，返回键逐层退

## 补源

**补源**：网易云拿不到播放地址时，按 网易云 → 酷我 → YouTube 轮流找同一首歌，最多三轮，每个可用来源最多试三次，成功即停。关掉补源就只试网易云；关掉 YouTube 或缺少必需工具时跳过 YouTube；付费电台节目不跨平台补源。预算：网易云单次 2 秒，酷我每轮 8 秒，YouTube 每轮 60 秒（含搜索、下载与转码）；预算不嵌套，切歌会取消旧的查源任务。`NM_QUEUE=1` 时日志记来源、轮次与耗时，不含签名下载地址。

Windows、macOS 和 Linux 的 YouTube 补源只需要 yt-dlp：直接下载 AAC/M4A 并在播放器内解码，不需要 FFmpeg，也不需要 JavaScript 运行时（检测到时会传给 yt-dlp 用）。曲目没有 AAC 音轨时按「无可用音源」处理，不做转码。补源工具只用于音源，不用于歌词。设置 → 音源与工具 → 补源工具 会先查环境变量、PATH 与常见安装位置，再查「音源工具目录」，最后查 MyGo 用户数据目录的 `tools/`；工具齐全时不会出现安装按钮，点「重新检测」可发现后来装上的工具。

Windows x64 / ARM64 可以直接在线安装缺失的工具：从上游 GitHub Release 取 yt-dlp 和 Deno，只补缺的组件，已有的系统 Node / Deno 可复用。不需要管理员权限，不改系统 PATH，下载可取消，失败保留旧版本。安装器要求上游提供 SHA-256 摘要，验证通过才发布新工具集；工具放在用户数据目录而不是安装目录，应用更新后仍可复用。下载优先走代理环境变量，没配时复用 Windows 当前用户的静态系统代理（不执行 PAC / WPAD 脚本）。

Android 不内置也不在线安装 YouTube 工具。没有检测到可用 yt-dlp 时，只使用网易云和酷我；有 yt-dlp 时，也只在两者失败后尝试 YouTube，直接下载 AAC/M4A 并在应用内解码，不需要 FFmpeg。若检测到 JavaScript 运行时，则传给 yt-dlp 使用。YouTube 补源还需要当前网络能访问 YouTube。Windows 以外的桌面平台可用系统包管理器或指定工具目录。

Windows 在线安装的工具来源记录在 `SOURCES.json`。工具二进制不加入本仓库。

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

macOS 包是 ad hoc 签名、没有公证，第一次打开要在 Finder 里右键 →「打开」。Linux 包依赖 GTK3、libsecret、PulseAudio / ALSA，`yt-dlp` / Deno 是可选依赖；Arch 上这些由 pacman / AUR 一并处理，不用自己装。

Android 换过包名，所以不是老应用的升级：0.2.x 的 `com.rookie.music` 不会自动升到 `bond.naiwagroup.music`，两个包可以并存，但数据不会带过去。桌面版的 bundle id 也换过，旧版本留在 Keychain 与数据目录里的东西不会带过来，要重新扫码登录。

## 应用身份

`mygo.json` 里的 `identifier`（`bond.naiwagroup.music`，官网域名倒过来）同时是 macOS / Windows / Linux 的 bundle id 与 Android 包名；换掉它等于换一个应用身份。显示名固定为 `MilkFrog Music`（奶蛙音乐），安装包前缀是 `milkfrog-music`；只改显示名不会影响登录、设置和缓存。

## 从源码构建

需要 Go 1.27.3 或更新（以 `go.mod` 为准）。

```bash
go tool mygo dev         # 开发模式运行
go tool mygo build       # 打包到 build/
go test ./internal/...   # 测试
```

`patches/` 里还剩一个 MyGo 触摸修复（滚动时指针跟随手指），`v0.11.1` 还没含它，所以触摸相关测试和 Android 发布构建要走包装脚本。它把锁定的 MyGo 复制到临时目录、打上补丁再跑，不碰模块缓存和 `go.mod`。fling 续滑与 Android 分包压缩上游已经有：前者进了 0.11，后者用 `mygo.json` 的 `android.extractNativeLibs` 与自动的 `abiFilters` 代替：

```bash
scripts/with-mygo-fix.sh go test ./internal/...
scripts/android.sh build -platform android/arm64
```

直接 `go test` 跑的是没打补丁的上游，触摸回归会故意失败；细节见 [patches/README.md](patches/README.md)。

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
# programs.milkfrog-music.youtubeSupport = true; # 额外安装 yt-dlp 与 Deno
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

`nix/package.nix` 里的 `vendorHash` 是 Go 模块集合的哈希，改了 `go.mod` / `go.sum` 之后它会过期。有 Nix 的话跑 `./scripts/nix-vendor-hash.sh`，它按 Nix 报的新值改好文件并把包构建一遍；CI 的 Nix job 失败时也会把这个值写进运行摘要，手边没有 Nix 就在 Actions 里手动跑一次 Nix vendor hash，同样会改好并开 PR。

## 目录

| 路径                                         | 内容                                           |
| -------------------------------------------- | ---------------------------------------------- |
| `main.go`、`internal/app`                    | 应用入口、界面、设置、导航与平台差异           |
| `internal/netease`                           | 网易云 API 客户端（eapi、登录、歌词与评论）    |
| `internal/player`                            | 播放、缓存、淡入淡出、定位与队列               |
| `internal/lyrics`、`internal/lyricsource`    | 歌词解析与多来源（网易云 / QQ 音乐）           |
| `internal/loudness`、`internal/analysis`     | 响度均衡，速度 / 小节 / 调性分析（智能过渡）   |
| `internal/island`                            | 词岛的绘制、粒子与字形扫光                     |
| `internal/unlock`                            | 补源：酷我、YouTube 与工具安装                 |
| `internal/speech`                            | 播客转写（sherpa-onnx、Qwen3-ASR、Silero VAD） |
| `internal/artcolor`、`internal/androidmedia` | 封面色提取、Android 媒体会话                   |
| `website/`                                   | 官网（TanStack Start + Solid）                 |
| `nix/`、`scripts/`、`patches/`               | Nix 打包、构建脚本、MyGo 触摸补丁              |
| `resources/`、`icon/`                        | 图标、粒子图集与旧版图标素材                   |
| `docs/`                                      | 设计记录                                       |

## 文档

- [docs/loudness.md](docs/loudness.md)：预载式响度均衡的规则与取消行为
- [docs/lyrics-island.md](docs/lyrics-island.md)：词岛歌词在各平台的行为与字体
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
