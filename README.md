# 网易云音乐 · MyGo

用 Go 和 [MyGo](https://github.com/egoist/mygo) 写的第三方网易云音乐桌面客户端，原生界面，无 WebView。

## 功能

- 扫码登录，登录态保存在系统凭据存储中
- 每日推荐、推荐歌单、排行榜、我的歌单
- 搜索单曲、歌手、专辑、用户与播客，输入时显示搜索建议，保留搜索历史
- 歌手页的热门与最新歌曲、专辑与动态，关注歌手；专辑页与用户页
- 播客：浏览与收听节目，订阅播客；在本机把节目转写成字幕（Qwen3-ASR），像歌词一样随播放滚动
- 私人 FM（推荐 / 熟悉 / 探索）与心动模式
- 边下边播，支持标准 / 较高 / 极高 / 无损（FLAC）/ Hi-Res 音质
- 灰色歌曲解锁：VIP 或付费专辑的歌曲，从酷我音乐寻找同一首歌播放，多为 320k，无损音质下优先 FLAC；装了 yt-dlp 与 ffmpeg 后还可用 YouTube 补源（可在设置中关闭）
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

## Linux 安装包

Release 里除了 Debian/Ubuntu 的 `.deb`，还有 Arch Linux 的 pacman 包：

```bash
sudo pacman -U ./mygo-cloudmusic-<版本>-1-x86_64.pkg.tar.zst
```

Arch Linux ARM 用 `...-aarch64.pkg.tar.zst`。包依赖 GTK3、libsecret、PulseAudio/ALSA 等；`yt-dlp` 与 `ffmpeg` 是可选依赖。

## NixOS

仓库带有 `flake.nix`，可以直接安装，也可以作为 NixOS 模块启用。这个仓库是私有的，Nix 取源码时需要权限：本地 clone 用 `path:` 最省事；想跟着远端更新就用 SSH，或者把 `gh auth token` 交给 Nix。

```nix
# /etc/nixos/flake.nix
inputs.mygo-cloudmusic.url = "path:/path/to/mygo-cloudmusic";
# 或者从私有远端取：
# inputs.mygo-cloudmusic.url = "git+ssh://git@github.com/Beriholic/mygo-cloudmusic";
inputs.mygo-cloudmusic.inputs.nixpkgs.follows = "nixpkgs";
```

```nix
# configuration.nix
imports = [ inputs.mygo-cloudmusic.nixosModules.default ];
programs.mygo-cloudmusic.enable = true;
# programs.mygo-cloudmusic.youtubeSupport = true; # 额外安装 yt-dlp 与 ffmpeg
```

然后照常 `sudo nixos-rebuild switch --flake .#主机名`。使用 SSH 输入时，root 也要能访问密钥；可以 `sudo --preserve-env=SSH_AUTH_SOCK nixos-rebuild ...`。用 `github:` 输入则可以把 gh 的 token 传给 Nix（token 会出现在进程参数里，注意别写进 shell 历史）：

```bash
nix flake metadata github:Beriholic/mygo-cloudmusic \
  --option access-tokens "github.com=$(gh auth token)"
sudo nixos-rebuild switch --flake .#主机名 \
  --option access-tokens "github.com=$(gh auth token)"
```

Nix 只会复制 git 跟踪的文件；第一次加完 flake 后先 `git add flake.nix flake.lock nix/ README.md .gitignore`（或直接提交），`nix build` 才能看到它们。

模块默认启用 GNOME Keyring，登录态需要它提供的 Secret Service；如果已经在用 KWallet 等别的实现，设 `programs.mygo-cloudmusic.enableKeyring = false`。

只装包而不改 NixOS 配置：

```bash
nix profile install path:/path/to/mygo-cloudmusic
nix run path:/path/to/mygo-cloudmusic
```

在仓库里开发时也可以直接：

```bash
nix build
./result/bin/mygo-cloudmusic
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
