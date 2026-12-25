---
name: skin-design
description: "Design, write and validate a custom TOML skin for milkfrog-music (奶蛙): detect the current operating system, resolve its real user skin folder, choose an accessible light/dark palette with optional window opacity and material blur, and save the file there without overwriting an existing skin. Use when asked to create, restyle, review or troubleshoot a milkfrog-music external skin; not for changing the Go skin engine or shipping image/font assets."
---

# 奶蛙自定义皮肤设计

为 **milkfrog-music** 写外部皮肤：交付物是一份放进皮肤目录的 `*.toml` 配色文件。外部皮肤只控制颜色和窗口的透明度/模糊，不加载 CSS、图片、图标或字体；要改布局或新增页面得改 Go 引擎，不走这个技能。

这份技能可以单独从仓库的 raw 链接读取。**即使不能访问仓库里的其它文件，仅凭本文件也要能完成设计、找到当前系统的目录并写入。** 在仓库内开发时可以再核对 `docs/skins.md` 与 `internal/skin/skinfile/skinfile.go`，两者不一致时以代码为准。

## 先读什么

如果就在仓库里，或者能取得仓库文件，可以参考：

- `docs/skins.md`：文件位置、完整键表、规则和平台差异。
- `internal/skin/skinfile/skinfile.go`：`Build`、`buildTokens` 是校验与自动配色的唯一真源。
- `internal/skin/milk/skin.go`：内置「奶蛙」的配色风向参考；不要把它的色值当成外部皮肤额外能力。
- `internal/skin/skinfile/skinfile_test.go`：可用的合法 TOML 示例。
- `AGENTS.md`：仓库测试规矩。

如果用户只给了 raw `SKILL.md` 的链接，不必停下来索要这些仓库文件：下面的模板、键表、对比度和目录规则已经足够直接交付。

## 交付流程

1. **理解审美需求，自己探测系统。** 用户说想要什么风格、明暗或氛围，就直接设计；**不要先问用户用的是什么操作系统**，用下面的命令自己判断。只有用户明确提到要改到某个额外目录时才追问路径。没指定风格就给一套双色板安全牌，并说明窗口透明默认关闭。
2. **先定色板再落文件。** 每套至少写 `background`、`foreground`、`accent`。正文和弱的次要文字都在 `background`、`sidebar`、`sheet` 三个面上检查；`muted` 是次要文字，不是装饰灰。
3. **选一种结构。** 跟随系统明暗就写完整 `[light]` + `[dark]`；固定只做一种气质就写顶层 `mode = "light"|"dark"` + `[colors]`。两者绝不混写。
4. **需要透桌面时才加 `[window]`。** 透明度是 0.2–1，`1` 不透明；`sidebar-opacity` 省略时跟随 `background-opacity`。`blur = true`/`"auto"` 开启系统材质，也可以指定材质名。面板、浮层、文字保持不透明。
5. **起一个短小写 id 当文件名**，例如 `moss.toml`、`dusk-glass.toml`。不能叫 `native` 或 `milk`，免得和内置皮肤冲突。写好 `name` 和一句话 `hint`，让外观选择里一眼能认出。
6. **自动解析当前系统的皮肤目录并保存**（见下），不要问用户目录在哪。交付时给文件完整路径、选了哪个结构、色板和透明度参数，以及没在实机验证的平台差异。

## 自动定位当前系统目录（写入前必须做）

应用在所有系统都读取当前用户主目录下的 `.config/milkfrog-music/skin/`。**先把 `~` 展开成真实的绝对路径再写入，不要把字面量 `~` 当目录名。** 目录不存在就创建；写入失败时报告权限错误，不要改去写当前仓库、`skills/`、`~/Downloads` 或系统临时目录。

| 当前系统 | 探测方式 | 皮肤目录（解析后的真实路径） |
|---|---|---|
| macOS / Linux 桌面 | `uname -s` 为 `Darwin` / `Linux` | `$HOME/.config/milkfrog-music/skin/` |
| Windows（PowerShell / 原生 Agent） | `$env:OS` 为 `Windows_NT` | `Join-Path $env:USERPROFILE '.config\milkfrog-music\skin'` |
| Windows（Git Bash 等 POSIX shell） | `uname -s` 含 `MINGW` / `MSYS` / `CYGWIN` | `$HOME/.config/milkfrog-music/skin/`，通常与 `%USERPROFILE%` 同一个目录 |
| WSL | `uname -s` 为 `Linux` 且 `/proc/version` 含 Microsoft | 先确认应用装在 WSL/Linux 还是 Windows：Linux 版用 `$HOME/.config/...`；Windows 版写到 `/mnt/c/Users/<Windows 用户名>/.config/milkfrog-music/skin/` |
| Android | 用户通过手机操作，或连接了 `adb` | 应用私有目录 `/data/user/0/bond.naiwagroup.music/files/.config/milkfrog-music/skin/`；普通用户用应用内「设置 → 外观 → 粘贴皮肤代码」，见下 |

可以这样解析并创建目录：

macOS / Linux：

```sh
uname -s
dir="$HOME/.config/milkfrog-music/skin"
mkdir -p "$dir"
printf '%s\n' "$dir"
```

Windows PowerShell：

```powershell
$dir = Join-Path $env:USERPROFILE '.config\milkfrog-music\skin'
New-Item -ItemType Directory -Force -Path $dir | Out-Null
$dir
```

注意：

- 目录名是单数 `skin`，`milkfrog-music` 全小写带连字符。
- **不要用 `%APPDATA%`、`~/Library/Application Support`、`$XDG_CONFIG_HOME` 或显示名 `MilkFrog Music` 来推皮肤目录**；代码固定从用户主目录拼 `.config/milkfrog-music/skin`。
- 文件名就是皮肤 id，例如 `moss.toml`。只用小写字母、数字和连字符最稳；不能叫 `native.toml` 或 `milk.toml`。
- 写之前检查目标文件是否已存在：内容相同就复用；内容不同且用户没有明确允许覆盖时，**不要覆盖**，换一个未占用的 id（例如 `moss-2.toml`）或问用户。
- **Android 的路径在应用私有存储里**，正式版不能靠普通 shell 直接写。引导用户打开应用「设置 → 外观 → 粘贴皮肤代码」，把 `.toml` 的内容粘贴进去保存；只有可调试构建连接 `adb` 时才可以用 `adb shell run-as bond.naiwagroup.music` 写入上面的私有目录。写进 Android 的 `Download` 文件夹不会自动生效。

桌面端写入后应用会在约一秒内自动重载并出现在「设置 → 外观」的皮肤选择里，不需要重启。

## 额外目录

用户可以再配置额外目录：桌面设置里的「外观 → 皮肤目录 → 添加目录/移除」，或 `settings.json` 的 `"skinDirs": ["~/my-skins", "/abs/path"]`（支持 `~`）。默认目录永远最先扫描，随后按 `skinDirs` 顺序；**同 id 先出现的赢**，后面的会被跳过并写日志。写文件前确认用户要的是默认目录还是额外目录，不要擅自覆盖用户已有皮肤；同名时明确说明会遮蔽哪个旧文件。手机端只读默认目录、不显示目录设置。

## 两种合法模板

跟随系统明暗的双色板：

```toml
name = "Nord Dusk"
hint = "冷色黄昏"

[light]
background = "#f5f2e8"
foreground = "#2e3036"
accent = "#4c7a5c"
sidebar = "#ede9dc"
sheet = "#fbf8ef"
muted = "#666b62"

[dark]
background = "#1f2229"
foreground = "#e6e1d3"
accent = "#9cc7a6"
sidebar = "#23272f"
sheet = "#2a2e37"
muted = "#a7a89c"
```

固定深色的毛玻璃：

```toml
name = "Omarchy Glass"
hint = "深夜墨蓝"
mode = "dark"

[colors]
background = "#10141a"
foreground = "#e8e8e8"
accent = "#7fb4ff"

[window]
background-opacity = 0.72
sidebar-opacity = 0.55
blur = "under-window"
```

所有可省略键：`sidebar`（默认同 `background`）、`sheet`（默认同 `sidebar`）、`muted`、`on-accent`、`danger`、`warning`、`success`。颜色只接受 `#rrggbb`，**颜色里不写 alpha**；透明只来自 `[window]`。未知键和错误语法会让整份文件被拒绝，不会部分生效。

## 配色与对比度

- 先把 `background` 定成大面积底色，`foreground` 定成主文字，`accent` 定成按钮/选中态等高亮色；`danger`、`warning`、`success` 只有需要语义色时才单独调。
- 对比度下限（最终会被引擎兜底）：`foreground` 对 `background`/`sidebar`/`sheet` 至少 **4.5:1**；`muted` 对这三个面至少 **3:1**；`danger`/`warning`/`success` 至少 **3:1**；推导的选中/焦点色也各有下限。别设计依赖低对比的「高级灰」正文，不达标会被自动向黑/白推，原本想写的氛围就没了。
- 次要文字可以用主文字向背景混 35–45%，只要仍明显区别于正文；占位符和弱提示不要比 `muted` 更淡。
- 浅色板选低饱和暖/冷灰纸面 + 深墨字 + 一个高辨识强调色；深色板别用纯 `#000` 大底和纯 `#fff` 正文，用带色相的深灰和略灰的亮字减少刺眼。强调色在两套板上都要像同一个品牌：深色板通常更亮、更柔。
- 未喜欢的心形是 `muted`/前景色；喜欢后的心形和动效固定红色 `#ff4d6d`，不要试图用 `accent` 改它。
- 给出一组 hex 时顺手用 WCAG 相对亮度公式算一下对比度（`(L1+0.05)/(L2+0.05)`），别只靠眼睛估。别在文档里把没实际跑过的兜底结果写成事实。

## 透明度与模糊

- `[window]` 只有 `background-opacity`、`sidebar-opacity`、`blur`。面板、浮层、文字、控件永远不透明，所以透明玻璃改的是窗口骨架，不是内容卡片。
- `blur = true` / `"auto"`：macOS 用 `under-window`，Windows 11 用 `acrylic`，Linux/手机没有系统材质、不生效。材质名可用 `"window"`、`"sidebar"`、`"under-window"`、`"glass"`、`"acrylic"`、`"mica"`；`false`/`"none"` 关闭。非法名字整份文件报错并列出候选。
- 想看见模糊，至少让 `background-opacity` 或 `sidebar-opacity` 小于 1；需要更强的可读性就提高透明度或只让侧栏半透明。macOS 上 `"glass"` 在 26 是 Liquid Glass、更早系统映射到 popover；`"acrylic"` 映射较暗 HUD。Windows 上 `"mica"` 跟壁纸着色而非实时模糊；冷启动时若此前没有任何材质，Windows 可能需要重启才显示新材质。
- 系统开启「减弱透明度 / Reduce Transparency」时全部按不透明绘制；Linux 合成器（如 Hyprland）可自己模糊透明窗口，皮肤无需开 `blur`。这些限制要在交付说明里讲清。

## 校验与排障

- 写入后重新读取刚保存的 TOML，检查：只有合法的 `[light]` + `[dark]` 或 `mode` + `[colors]` 其中一种结构；必填颜色都在；颜色都是 `#rrggbb`；没有未知键；透明度在 0.2–1；`blur` 是布尔值或允许的材质名。再用 WCAG 公式核算正文/`muted` 对比度，别把「引擎会兜底」当作写低对比色的理由。
- 如果就在仓库里并修改了校验/加载代码：`scripts/with-mygo-fix.sh go test ./internal/skin/skinfile`。它会验证解析、双/单色板、对比度下限、透明度与模糊名、多目录优先级和热重载。只新增 TOML 不需要写新测试。
- 真实应用里：把文件放进读取目录后，设置 → 外观的皮肤选择会出现该 id；选中后颜色、透明度、模糊立即生效。改文件不需要重启；选中皮肤被删或写坏会回退到「原生」，修好会自动恢复。
- 不生效时按序查：日志里的 `skins: ...` 错误行（文件已被跳过）→ 文件名/id 是否与内置或更靠前目录重名 → 是否写错键名或混用两种色板结构 → 目录是否真是默认/已配置的额外目录 → Linux/手机上模糊不生效是否属于平台限制。不要为解决签名、权限或语法问题去改 Go 校验规则。
