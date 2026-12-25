# 外部皮肤

除了内置的「奶蛙」和「原生」外观，播放器还会读取用户目录里的皮肤文件。写一个 TOML 文件放进去，就能定义自己的配色，也可以让主窗口和侧栏半透明，让桌面从背后透出来。

## 文件放在哪

皮肤文件放在用户目录下的 `.config/milkfrog-music/skin/` 里，macOS、Linux、Windows 都是同一个位置（不跟 `settings.json` 走，也不要用显示名 `MilkFrog Music` 去找）：

| 系统 | 目录 |
|---|---|
| macOS / Linux | `~/.config/milkfrog-music/skin/` |
| Windows | `%USERPROFILE%\.config\milkfrog-music\skin\` |

注意目录名是单数 `skin`，`milkfrog-music` 全小写带连字符。

- 只读取 `.toml` 文件；以 `.` 开头的文件和子目录会被跳过。
- 文件名（去掉 `.toml`）就是皮肤的 id，也会出现在设置页的外观选择里。
- 手机端没有文件选择器：在 **设置 → 外观 → 粘贴皮肤代码** 里粘贴整份 TOML 内容后保存，应用会按 `name` 生成文件名写进默认目录，并在同一处列出、删除已保存的皮肤。保存不会覆盖已有的皮肤，遇到同名 id 时会提示先删除。
- 文件可以是软链接：链接改指向哪个文件、或者链接指向的真实文件被原地重写，都会生效。
- id 不能和内置皮肤重名（`native`、`milk`）。

### 额外目录

桌面端可以在 **设置 → 外观 → 皮肤目录** 里点「添加目录」选更多文件夹；默认目录始终会读，不需要重复添加。每一行「额外目录」都可以单独移除。选好的文件夹会保存到 `settings.json` 的 `skinDirs` 数组（也支持手写 `~/` 开头的路径）：

```json
{
  "skinDirs": ["~/my-skins", "/Users/me/Downloads/theme-pack"]
}
```

扫描顺序是默认目录在前、`skinDirs` 按保存顺序在后。同一个 id 出现在多个目录时，**靠前的目录生效**，后面的那份会被跳过并在日志里记一条 `skins:` 提示；一个目录里的坏文件也不会挡住其他目录里的好皮肤。额外的文件夹不存在时会尝试创建；删掉它之后，其中的皮肤会停止提供，目录重新建好并放入文件后会重新读入。每个目录都会参与热重载，手机端不显示目录设置。

想从零设计一份皮肤，可以先看仓库里的 [skin-design 技能](../skills/skin-design/SKILL.md)。

## 热重载

运行中不需要重启：

- 新增、改写、删除、改名皮肤文件，大约零点几秒内界面就会刷新，皮肤选择也会跟着更新。
- 这是靠文件系统事件加快捷方式完成的；有些平台（如 macOS）对「把软链接原子改名」不一定会发事件，所以每秒还会对照一次文件列表、软链接指向、大小和修改时间，最多慢一秒。
- 当前选中的皮肤文件被删掉或者写坏时，界面会回退到「原生」外观；文件修好或放回来，又会自动用回它。
- 颜色、明暗、透明度和系统窗口模糊都会当场生效；桌面窗口启动时就带着透明通道，运行中第一次改用透明皮肤也不需要重启。

## 文件格式

一份皮肤就是一个文件。可以写两套色板分别配系统的浅色和深色外观，也可以只写一套并声明它属于浅色还是深色。

两套色板要同时写 `[light]` 和 `[dark]`，两张表的键完全一样：

```toml
name = "Nord"             # 显示名，省略时用文件名
hint = "冷色黄昏"          # 选择卡片下面的一行说明

[light]
background = "#f5f2e8"    # 必填：页面底色
foreground = "#2e3036"    # 必填：正文颜色
accent = "#4c7a5c"        # 必填：强调色
# 以下都可以省略
sidebar = "#ede9dc"       # 侧栏底色，默认同 background
sheet = "#fbf8ef"         # 面板/浮层底色，默认同 sidebar
muted = "#6b6f66"         # 次要文字，默认由 foreground 和 background 调出来
on-accent = "#ffffff"     # 强调色上的文字，默认取黑白里更清晰的那个
danger = "#c0392b"
warning = "#9a6700"
success = "#2f7d4f"

[dark]
background = "#1f2229"
foreground = "#e6e1d3"
accent = "#9cc7a6"
sidebar = "#23272f"
sheet = "#2a2e37"
muted = "#a7a89c"
on-accent = "#142018"
danger = "#ff8a80"
warning = "#f0c36a"
success = "#7fe0a0"

[window]                  # 可省略；两套色板共用
background-opacity = 0.85 # 0.2–1，1 为不透明
sidebar-opacity = 0.65    # 省略时跟随 background-opacity
blur = true               # 窗口背后的模糊材质，默认关闭
```

只要一套颜色时，用 `[colors]` 加顶层的 `mode`。`mode` 必填，只能是 `"light"` 或 `"dark"`，表示这套颜色是浅色还是深色；它会固定用这套外观，不随系统的浅色/深色切换：

```toml
name = "Omarchy Glass"
mode = "dark"             # 必填："light" 或 "dark"

[colors]
background = "#10141a"    # 必填
foreground = "#e8e8e8"    # 必填
accent = "#7fb4ff"        # 必填
# sidebar、sheet、muted、on-accent、danger、warning、success 同样可省略

[window]                  # 同样可省略
background-opacity = 0.6
sidebar-opacity = 0.4
blur = true
```

规则：

- 缺 `[light]` 或 `[dark]` 任意一张表都会被拒绝，不会拿另一套去顶替。
- `[colors]` 写单套色板时必须带 `mode = "light"` 或 `mode = "dark"`，不写、写错都会报错；单套色板在系统浅色和深色下都显示它自己声明的那套颜色。
- 单套和双套不能混写：有 `[colors]` 就不要再写 `[light]` / `[dark]`；写了 `[light]` / `[dark]` 就不要再写 `mode`，明暗由系统的浅色/深色外观选择。
- 每套色板里 `background`、`foreground`、`accent` 必填，其余颜色可省略，省略的会按上面的默认值推导，对比度保护对单套和双套完全一样。
- 颜色一律写 `#rrggbb`，不接受带透明度的颜色值（`#rrggbbaa`），透明度和模糊只用 `[window]` 里的键控制。
- `blur` 默认 `false`（不模糊）；写 `true` 或 `"auto"` 让系统挑自己最合适的窗口模糊材质；也可以指明材质名：`"window"`、`"sidebar"`、`"under-window"`、`"glass"`、`"acrylic"`、`"mica"`，或 `"none"` / `false` 关闭。写错名字会报错并列出可选值。单套和双套都共用同一张 `[window]` 表。


## 自动补全和可读性下限

文件只需要写核心颜色，其余的都会推导出来：悬停/按下叠层、焦点环、选中色、滚动条、反色、卡片阴影、圆角（6）、滚动条宽度（6）、焦点环（2）等，和内置皮肤用同一套推导规则。

为了保证文字能看清，会自动往黑色或白色方向推：

| 颜色 | 在 `background` / `sidebar` / `sheet` 上至少要有 |
|---|---|
| `foreground` | 4.5:1 |
| `muted` | 3:1 |
| `danger` / `warning` / `success` | 3:1 |
| 推导出的 `selected` | 3.5:1 |
| 推导出的 `focus` | 3:1 |
| `on-accent` 在 `accent` 上 | 3:1 |

已经达标就原样使用；不达标就逐步向黑/白混合，取第一个达标的颜色。所以写了一对对比度很差的颜色时，实际显示的不是你写的值——这是故意的。

「喜欢」后的实心红心不跟 `accent` 走，所有皮肤下都固定是红色（`#ff4d6d`），点红心时的彩色纸屑和光圈也固定这组颜色；只有未喜欢时的描边心才会用皮肤里的 `muted` 或前景色。

## 透明度与窗口模糊

- `background-opacity` 管页面底色（`background`），`sidebar-opacity` 管侧栏（`sidebar`）。面板、浮层（`sheet`）、文字、控件始终保持不透明，否则浮层上的文字会和底下的内容叠在一起看不清。
- 桌面端的主窗口和设置窗口启动时**始终**带着透明通道，不管当时有没有透明皮肤。所以运行中新增、改写或选中一个透明皮肤会立刻透出桌面，不用重启；手机端窗口始终不透明。
- 系统设置里打开了「减弱透明度 / Reduce Transparency」时，所有皮肤都按不透明画，模糊也就透不出来了。
- 透明度数值在文件里算出来的颜色通道是 8 位的，`0.6` 约等于 alpha 153。
- `blur` 开启的是**系统窗口材质**（macOS 的 `NSVisualEffectView`、Windows 11 的系统背景），模糊的是窗口背后的桌面和其它窗口，不是页面里的封面或面板。它没有半径数值，想要更糊、更亮或更暗就换一种材质：macOS 上 `"window"`、`"sidebar"`、`"under-window"` 都是背景类材质，`"glass"` 在 macOS 26 上是 Liquid Glass（更早的系统上是 popover 材质），`"acrylic"` 会映射到较暗的 HUD 材质；Windows 11 上 `"acrylic"` 是真正的实时模糊，`"mica"` 是跟着桌面壁纸着色，其余名字会映射到 Mica 或 Liquid Glass，`"glass"` 映射到 Acrylic。Linux 和手机上没有任何窗口材质，写了也不会有效果；但这不影响桌面合成器自己处理透明区域，例如 Hyprland 可以按窗口规则给透出来的区域加模糊，皮肤里不用开 `blur`。
- `blur = true` / `"auto"` 在 macOS 用 `under-window`，在 Windows 11 用 `acrylic`，Linux 上不做事。想让桌面被模糊，至少得让 `background-opacity` 或 `sidebar-opacity` 小于 1，否则不透明的页面会把材质盖住。
- 主窗口和设置窗口都支持。改皮肤或改 `blur` 后会立刻更新窗口材质；但在 Windows 上，如果窗口启动时没有任何材质，系统可能要求下次启动后才显示新的模糊材质。Linux 需要混成器，现代桌面基本都开了；Windows 11 22H2 起支持系统模糊材质。

## 校验失败时

某个文件读不懂（语法错误、双套色板缺 `[light]` 或 `[dark]`、单套色板缺 `mode` 或 `mode` 不认识、单套双套混写、缺必填颜色、颜色值不合法、未知键、透明度越界、`blur` 写错、id 与内置重名等）不会让应用启动失败，只会：

1. 在日志里打印一行 `skins: <文件名>: <哪一行/哪个键错了>`；
2. 跳过这个文件，其它皮肤和内置皮肤照常可用。

设置页的外观选择里能看到所有成功加载的文件皮肤，选中即应用，选择会存进 `settings.json` 的 `DesktopTheme` / `MobileTheme`。
