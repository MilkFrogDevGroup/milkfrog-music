# 网站

奶蛙音乐的主页，用 TanStack Start 与 Solid 写成。构建时预渲染为静态文件，部署到 Cloudflare（Workers 静态资源，不运行 Worker 脚本），发布 tag 时也由 `.github/workflows/pages.yml` 部署到 GitHub Pages：<https://music.naiwagroup.bond/>。

```bash
bun install          # 在仓库根目录
bun run dev          # http://localhost:3000
bun run build        # 输出到 website/dist/client
bun run deploy       # 构建并用 wrangler 部署
SITE_BASE=/sub/path/ bun run build   # 挂在子路径下的构建
```

站点从根路径提供（自定义域名 `music.naiwagroup.bond`），所以 Pages 的构建不需要 `SITE_BASE`；`src/site.ts` 的 `asset()` 负责给 `public/` 里的文件拼上 `BASE_URL`，挂在子路径下时同样成立。Pages 的构建在 tag 上跑 `scripts/release.mjs`，用该 tag 的 release 覆盖 `src/release.json`，下载页因此指向这次发版的文件。

## 页面

- `/` 首页：hero、奶蛙博物馆的三张画、滚动叙事「一首歌的五幕」、桌面窗口（可点，会动）、功能、Android 三屏、外观、下载。
- `/download` 四个平台的安装包矩阵、一行命令安装、校验。
- `/404`

## 素材

| 文件 | 来源 |
| --- | --- |
| `public/milkfrog.webp` | `resources/logo.png`（奶蛙戴耳机插画），转成 1200px 的 WebP |
| `public/icon.png` | `resources/milkfrog.png`，应用图标 1024 |
| `public/apple-touch-icon.png` | 上面那张缩到 512 |
| `public/mascot.png` | `internal/app/assets/milkfrog-mascot.png` |
| `public/art/*.jpg` | `demos/lyrics-focus/assets/frog-*.jpg`，奶蛙博物馆的三张油画 |
| `public/og.png` | 由脚本按奶蛙配色生成，1200×630 |
| `public/favicon.svg` | `demos/lyrics-focus/milk_theme.go` 里的 `milkMark` |

配色取自 `demos/lyrics-focus/theme.go` 的 `milkPalette`：浅色 `#faf6e9` 纸、`#f2cc48` 主色、`#423520` 墨、`#526c3c` 绿；深色 `#1f1c13` 纸、`#f2cf58` 主色、`#f5ecd7` 墨。

三张油画由 `demos/lyrics-focus/assets/ARTWORKS.md` 记着出处：取自用户提供的俱乐部站点，未声明原创或开放许可。正式发行前要先向俱乐部确认，届时换掉 `public/art/` 里的文件即可。

## 更新下载页

`src/site.ts` 里的 `release` 是写死的，构建不联网：发版后把 `tag_name`、`published_at` 与 `assets` 换成新版本的文件名和体积，下载链接会自动拼成
`https://github.com/MilkFrogDevGroup/milkfrog-music/releases/download/<tag>/<name>`。
