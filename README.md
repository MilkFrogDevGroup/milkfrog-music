# 奶蛙音乐 · MilkFrog Music

用 Go 和 [MyGo](https://github.com/egoist/mygo) 写的第三方网易云音乐桌面客户端，原生界面，无 WebView。前身是「MyGo 云音乐」。

下载与截图：<https://music.naiwagroup.bond/>

## 功能

- 扫码登录，登录态保存在系统凭据存储中
- 每日推荐、推荐歌单、排行榜、我的歌单
- 搜索单曲、歌手、专辑、用户与播客，输入时显示搜索建议，保留搜索历史
- 歌手页的热门与最新歌曲、专辑与动态，关注歌手；专辑页与用户页
- 播客：浏览与收听节目，订阅播客；在本机把节目转写成字幕（Qwen3-ASR），像歌词一样随播放滚动
- 私人 FM（推荐 / 熟悉 / 探索）与心动模式
- 边下边播，支持标准 / 较高 / 极高 / 无损（FLAC）/ Hi-Res 音质
- 音源补源：网易云请求失败后，按网易云 → 酷我 → YouTube轮流寻找同一首歌，最多三轮，成功即停止；酷我无损音质下优先 FLAC，YouTube 需配好 yt-dlp、FFmpeg 与 JavaScript 运行时（可在设置中关闭）；Windows 可在设置中在线安装缺失工具
- 听过的歌曲缓存在本机，再次播放无需等待
- 音量均衡，暂停与继续时淡出淡入，拖动进度无杂音
- 智能过渡：在乐句边界把下一首混进来，按速度与调性对齐，低频先换手，像 DJ 换碟（在设置中开启，需要先在后台听完这一首与下一首）
- 退出后再打开，从上次的播放队列与进度继续
- 逐字歌词与翻译，正在播放页的「律动」视图与歌曲评论
- 刘海播放器：在屏幕顶部刘海处显示迷你播放器，悬停展开（在设置中开启）
- 喜欢歌曲、播放队列、随机与循环播放
- 浅色 / 深色 / 跟随系统

## 单实例与 Windows 媒体同步

同一应用仅运行一个实例；重复启动时会显示并聚焦已有窗口（包括最小化或隐藏在托盘的窗口），不会额外创建播放器或系统媒体会话。

通过 Windows 系统媒体会话向 Fusion 提供歌名、歌手、专辑封面、时长与播放进度，无需额外桥接程序或 BetterNCM 插件。播放就绪后每秒主动校准实际音频进度；暂停、继续及跳转沿用播放器的即时事件更新，暂停或加载时不持续推进。

先启动 Fusion，再在本播放器播放歌曲；若 Fusion 没有自动选中，在其音乐源中选择本播放器对应的系统媒体会话。已有的播放/暂停、上一首、下一首和定位控制仍通过系统媒体指令处理；Fusion 的空格键、进度条和歌词点击是否发出相应指令，取决于 Fusion 的设置。

本地定制构建时可设置 `MYGO_LDFLAGS="-X github.com/egoist/mygo.packageUpdateFeed= -X github.com/egoist/mygo.packageUpdateKey="` 后运行 Windows 构建，禁用该构建的上游更新，防止本地修改被官方发行版覆盖；无需修改用户更新偏好或项目发布配置。

## 构建

需要 Go 1.27+。

```bash
go tool mygo dev     # 开发模式运行
go tool mygo build   # 打包到 build/
go test ./...        # 运行测试
```

### Android

Android 版本是手机布局，与桌面共用一套代码。Android 构建要 JDK 17：Gradle 8.14 跑不了更新的 Java，
模板又指定 Java 17 工具链，所以直接 `go tool mygo dev -platform android` 在默认 java 是 26 的机器上会失败：

```
* What went wrong:
26.0.2.1
```

用 `scripts/android.sh` 跑，它会从 nix 取一个 JDK 17 给 Gradle：

```bash
scripts/android.sh dev -platform android          # 装到手机并看日志
scripts/android.sh build -platform android/arm64  # 打包到 build/android/
```

`-platform android` 会把三个 ABI 的 Go 库一起打进一个 63 MB 的包；手机用 `android/arm64`（`arm64-v8a`）或
`android/arm`（`armeabi-v7a`）各出一个 20 MB 左右的包。Release 里两种都给：`milkfrog-music-<版本>-arm64-v8a.apk`、
`milkfrog-music-<版本>-armeabi-v7a.apk`，加一个交给 Play 按 ABI 拆分的 `.aab`。

也可以自己 `export JAVA_HOME`（`nix build nixpkgs#jdk17 --no-link --print-out-paths`）后再用 `go tool mygo`。

发到 Google Play 的包是 `build/android/milkfrog-music-<版本>.aab`，直接侧载的是同目录的 `.apk`；两个都用
`android/rookie.keystore` 里的上传密钥签名，口令在 `android/keystore.env`（`scripts/android.sh` 会读它）。
密钥和口令都不进仓库：CI 里密钥来自 `ANDROID_KEYSTORE`（base64），口令来自
`MYGO_ANDROID_KEYSTORE_PASSWORD` 与 `MYGO_ANDROID_KEY_PASSWORD` 两个 secret。

包名是 `bond.naiwagroup.music`，来自 `mygo.json` 的 `identifier`（官网域名倒过来）；这个字段也是 macOS/Windows/Linux 的 bundle id，
换掉它等于换一个应用身份。显示名称固定为 `MilkFrog Music`（奶蛙音乐），安装包文件名前缀为 `milkfrog-music`；重命名不会更换应用身份，旧版本的登录、设置和缓存会继续保留。

## Linux 安装包

Release 里除了 Debian/Ubuntu 的 `.deb`，还有 Arch Linux 的 pacman 包：

```bash
sudo pacman -U ./milkfrog-music-<版本>-1-x86_64.pkg.tar.zst
```

Arch Linux ARM 用 `...-aarch64.pkg.tar.zst`。包依赖 GTK3、libsecret、PulseAudio/ALSA 等；`yt-dlp` 与 `ffmpeg` 是可选依赖。

## NixOS

仓库带有 `flake.nix`，可以直接安装，也可以作为 NixOS 模块启用。这个仓库是私有的，Nix 取源码时需要权限：本地 clone 用 `path:` 最省事；想跟着远端更新就用 SSH，或者把 `gh auth token` 交给 Nix。

```nix
# /etc/nixos/flake.nix
inputs.rookie-music.url = "path:/path/to/rookie-music";
# 或者从私有远端取：
# inputs.rookie-music.url = "git+ssh://git@github.com/Beriholic/rookie-music";
inputs.rookie-music.inputs.nixpkgs.follows = "nixpkgs";
```

```nix
# configuration.nix
imports = [ inputs.rookie-music.nixosModules.default ];
programs.rookie-music.enable = true;
# programs.rookie-music.youtubeSupport = true; # 额外安装 yt-dlp 与 ffmpeg
```

然后照常 `sudo nixos-rebuild switch --flake .#主机名`。使用 SSH 输入时，root 也要能访问密钥；可以 `sudo --preserve-env=SSH_AUTH_SOCK nixos-rebuild ...`。用 `github:` 输入则可以把 gh 的 token 传给 Nix（token 会出现在进程参数里，注意别写进 shell 历史）：

```bash
nix flake metadata github:Beriholic/rookie-music \
  --option access-tokens "github.com=$(gh auth token)"
sudo nixos-rebuild switch --flake .#主机名 \
  --option access-tokens "github.com=$(gh auth token)"
```

Nix 只会复制 git 跟踪的文件；第一次加完 flake 后先 `git add flake.nix flake.lock nix/ README.md .gitignore`（或直接提交），`nix build` 才能看到它们。

模块默认启用 GNOME Keyring，登录态需要它提供的 Secret Service；如果已经在用 KWallet 等别的实现，设 `programs.rookie-music.enableKeyring = false`。

只装包而不改 NixOS 配置：

```bash
nix profile install path:/path/to/rookie-music
nix run path:/path/to/rookie-music
```

在仓库里开发时也可以直接：

```bash
nix build
./result/bin/milkfrog-music
nix develop
```

播客转写用的 sherpa-onnx 运行库仍由应用在首次使用时从本仓库的 release 下载，没有打进 Nix 包。改了 Go 依赖后，把 `nix/package.nix` 里的 `vendorHash` 换成 `lib.fakeHash`，`nix build` 报错里会给出新值。

## 致谢

- [MyGo](https://github.com/egoist/mygo)：原生 UI 与应用框架
- [NeteaseCloudMusicApi](https://github.com/Binaryify/NeteaseCloudMusicApi)：eapi 加密与登录流程的参考
- [folia-major](https://github.com/chthollyphile/folia-major)：歌词动画效果的参考
- [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx)、[Qwen3-ASR](https://github.com/QwenLM/Qwen3-ASR) 与 [Silero VAD](https://github.com/snakers4/silero-vad)：本机语音识别

本项目与网易云音乐官方无关，音乐版权归各权利人所有。

## 许可证

[AGPL-3.0](LICENSE)

## YouTube 补源工具

播放音源未缓存时，先请求网易云一次，失败后依次尝试酷我、YouTube，再回到网易云，最多三轮，每个可用来源最多三次。关闭补源时只尝试网易云；关闭 YouTube 或缺少必需工具时跳过 YouTube，付费电台节目不跨平台补源。网易云单次最多 2 秒，酷我每轮最多 8 秒，YouTube 每轮最多 60 秒（包含搜索、下载及转码）；这些预算不嵌套，切歌会取消旧的查源任务。任一来源成功即结束轮询；网络失败不会作为歌曲不可用的证据自动跳过当前目标。`NM_QUEUE=1` 日志包含来源、轮次、耗时及安全错误分类，不包含签名下载地址。

设置 → 播放 → **补源工具** 会先检测系统已有工具（环境变量、PATH 和常见安装位置），再查找“音源工具目录”，最后查找 MyGo 用户数据目录的 `tools/`。工具齐全时不会出现在线安装按钮，点击“重新检测”可发现后来安装或移除的工具。

Windows x64 / ARM64 在有缺失项时可选择“在线安装缺失工具”。播放器直接从上游 GitHub Release 获取 yt-dlp、FFmpeg（包含 ffprobe）和 Deno，仅补齐缺失组件；已有的系统 Node / Deno、FFmpeg 可复用。不需要管理员权限，不修改系统 PATH，下载可取消，安装失败保留旧版本，成功后立即可用。其他平台继续使用系统包管理器或指定工具目录。

安装器要求上游提供 SHA-256 摘要，验证后才发布新工具集；下载地址和跳转限定在 GitHub 的 HTTPS 下载主机。工具保存在播放器用户数据目录，而不是安装目录，因此应用更新后仍可复用。下载优先使用代理环境变量，未配置时复用 Windows 当前用户的静态系统代理（不执行 PAC/WPAD 脚本），不修改代理设置。网络不可达、上游限流或缺少校验信息时会提示失败，不会绕过校验。此处的“检测”判断文件是否存在，不承诺外部旧版工具兼容当前 YouTube。

工具仅用于网易云请求失败、酷我也未成功时的 YouTube 音频补源，不用于歌词；安装也不保证 YouTube 在当前网络下可用。安装源及许可证：
- yt-dlp：[上游仓库](https://github.com/yt-dlp/yt-dlp)，Windows 独立发行包遵循其 GPLv3+ 及第三方许可说明。
- FFmpeg：[LGPL 构建](https://github.com/FFmpeg-Builds/FFmpeg-Builds)，源码及构建脚本见上游仓库。
- Deno：[上游仓库](https://github.com/denoland/deno)，MIT 许可证。

每次安装会保存对应上游版本和来源说明（`SOURCES.json`）；项目不将这些二进制文件纳入源码仓库或播放器安装包。
