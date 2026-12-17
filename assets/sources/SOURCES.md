# assets/sources —— 音源标识素材

这里放的是「音源」在 UI 里用来标识自己的图像文件，按源 ID 命名（`internal/source/source.go`：
`netease` / `qqmusic` / `bilibili` / `local` / `subsonic` / `kuwo` / `youtube`）。它们只是**标识**，不参与播放逻辑；
也不允许在代码里重画、描摹或让模型生成近似图形。

取用记录（SVG 取自 2026-12-08，PNG 来源及日期见下表）。

## 1. 品牌 logo

| 文件 | 对应音源 | 来源 URL | 许可 / 商标 |
|---|---|---|---|
| `bilibili.png` | 哔哩哔哩 | 用户提供，2026-12-17 | 原始 512×512 PNG，仅用作音源标识，品牌归原权利人所有 |
| `navidrome.png` | Navidrome | <https://raw.githubusercontent.com/navidrome/navidrome/master/resources/logo-192x192.png> | Navidrome 官方项目图标，原始 PNG，品牌归原权利人所有 |
| `subsonic.png` | 其他 Subsonic 音乐库 | <https://www.subsonic.org/pages/inc/img/favicon.png> | Subsonic 官网图标，原始 PNG，品牌归原权利人所有 |
| `netease.svg` | 网易云音乐 | <https://cdn.worldvectorlogo.com/logos/netease-music.svg>（即 <https://worldvectorlogo.com/logo/netease-music> 的下载资源） | 商标，版权归网易（NetEase, Inc.）所有；Worldvectorlogo 只做收录，**不授予任何使用许可** |
| `qqmusic.svg` | QQ 音乐（预留） | <https://cdn.worldvectorlogo.com/logos/qq-music-1.svg> | 商标，版权归腾讯（Tencent）所有；同上，站点不授予许可 |

使用范围：**仅用于在界面中标识「这是哪个音乐服务」**（音源切换器、设置页音源列表、搜索结果分源
分组头、关于页）。不做任何再创作：不描摹、不重绘、不裁剪成自定义形状、不改配色。原始落盘形态的
修改只有下面这几项排版属性，几何与颜色一处未动：

- `netease.svg`：删掉了 `width="2500" height="2500"`（原文件把 300×300 的画布钉死在 2500px，
  内联进界面会撑破布局）。`viewBox="0 0 300 300"`、全部 path、`#e20000` / `#fff` 保持不变。
- `qqmusic.svg`：
  - 删掉了 `width="2317" height="2500"`；
  - `viewBox` 从 `-147 -173.3 470 492.3` 收紧为 `-147 -151 470 470`。原 viewBox 顶部多了
    22.3 单位的空白（logo 圆形 bbox 为 x −147…323、y −151…319），不收紧的话 logo 会整体偏上，
    在 18px 尺寸下肉眼可见；收紧只是换画框，图形本身未缩放、未位移；
  - 渐变 `id="a"` 改名 `qqmusic-a`，避免同一页面内联多个图标时 id 撞车导致取错渐变。

> 已知缺口：这两个文件都来自 Worldvectorlogo 的 CDN 直链。站点本身被 Cloudflare 挑战保护，
> 用户给的 `.../downloaded?format=svg` 直链在命令行取到的是挑战页（HTTP 403），
> 因此改用同一套资源的 CDN 地址，取到的是**同一份官方图形**（已逐字节比对 viewBox 与 path）。

## 2. 通用图标（没有品牌 logo 的源）

| 文件 | 用途 | 来源 | 许可 |
|---|---|---|---|
| `local.png` | 桌面端「本地音乐」 | 项目方提供的奶蛙唱片原图，2026-12-15 | 原图权利归原权利人所有；去除白底、保留透明中心孔，缩放至 512 像素 |
| `local.svg` | 移动端「本地音乐」 | [Lucide](https://lucide.dev) 1.89.0 `disc-3`，<https://cdn.jsdelivr.net/npm/lucide-static@1.89.0/icons/disc-3.svg> | ISC，Copyright (c) Lucide Contributors，文件未修改（含许可证注释） |

为什么是 Lucide：它和本仓库的图标语言是同一套——24 网格、圆头圆角描边、线性、`currentColor`。
`internal/app/icons.go` 的 `strokeIcon` 就是 24 网格 + `stroke-width 1.75` + round cap，Lucide 原生
24 网格 + stroke 2 + round cap，套用时把描边压到 1.75 即可无缝接上，不用换风格。

为什么是 `disc-3`（一张唱片）：它是唯一一个在 18px 下仍然读得出来的候选，同时语义是「音乐」而不是
「设置里的存储项」。它在侧边栏里还是个圆形，和一圈方形图标拉开区别。

实测被淘汰的三个（都在 1.89.0 里试过、按 18/22/28/56px 渲染对比过）：

- `library`：三条竖线加一条斜线，18px 下读成「条形码 / 四条竖杠」，不像曲库。
- `library-big`：用 CSS mask 渲染时镂空失效，出来是一个实心圆角块（`rect` 的 `rx` + 描边在 mask
  上下文里表现不可靠），不可用。
- `hard-drive`：形状清楚，但语义是「本机磁盘」，会被读成存储管理或下载目录，不是音乐源。
- `music-4` / `audio-lines`：都更像「正在播放」，和播放键撞语义。

`folder-music` 在 Lucide 1.89.0 里**不存在**（试过两次，404）。

本地音乐标识按平台复用以上资源，不在各个渲染位置另抄 path。

ISC 许可全文（Lucide 采用的标准 ISC 文本）：

```
ISC License

Copyright (c) for portions of Lucide are held by Cole Bemis 2013-2022 as part of
Feather (MIT). All other copyright (c) for Lucide are held by Lucide Contributors
2022.

Permission to use, copy, modify, and/or distribute this software for any purpose
with or without fee is hereby granted, provided that the above copyright notice
and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES WITH
REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF MERCHANTABILITY AND
FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR ANY SPECIAL, DIRECT,
INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES WHATSOEVER RESULTING FROM LOSS
OF USE, DATA OR PROFITS, WHETHER IN AN ACTION OF CONTRACT, NEGLIGENCE OR OTHER
TORTIOUS ACTION, ARISING OUT OF OR IN CONNECTION WITH THE USE OR PERFORMANCE OF
THIS SOFTWARE.
```

## 3. 以后加新源时

1. 先找**官方**矢量（品牌官网 / 官方媒体包 / Worldvectorlogo / Wikimedia Commons）。
2. 取不到就停手，用通用图标集里的一个语义合适的线性图标顶上，并在提交说明里写「未取到官方图形」。
3. 命名 `assets/sources/<源ID>.svg`，源 ID 与 `internal/source` 里的常量保持一致。
4. 在这份表里补一行：来源 URL、许可/商标、改过哪些排版属性。
