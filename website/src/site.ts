import releaseData from './release.json'

export const repo = 'https://github.com/MilkFrogDevGroup/milkfrog-music'
export const mygo = 'https://mygo.egoist.dev'
// The project's entry in the directory of apps built with MyGo; the README
// carries the badge that points here.
export const awesome = 'https://awesomemygo.dev/apps/milkfrog-music'
export const edition = `${repo}/releases`

export type Asset = { name: string; size: number }
export type Release = { tag_name: string; published_at: string; assets: Asset[] }

// The release the download page links to. It is checked in, so a local
// build needs no network; scripts/release.mjs rewrites it from the tag's
// release before the Pages build, so a deploy links the version it was cut
// for.
export const release = releaseData as Release

// Where the site is served in production. Social cards want absolute URLs,
// so the image is spelled with it.
export const origin = 'https://music.naiwagroup.bond'

export const downloadUrl = (name: string) => `${repo}/releases/download/${release.tag_name}/${name}`

// Use the main app's name, not the optional tools APK's matching ABI suffix.
export const apk = (abi: string) => `milkfrog-music-${release.tag_name.replace(/^v/, '')}-${abi}.apk`

export const site = {
  name: '奶蛙音乐',
  latin: 'MilkFrog Music',
  title: '奶蛙音乐 · MilkFrog Music — 原生的网易云音乐客户端',
  description:
    '用 Go 与 MyGo 写成的第三方网易云音乐客户端，桌面与 Android。原生界面，没有 WebView；边下边播，无损与 Hi-Res，逐字歌词与律动，刘海播放器。',
}

// The public files below are spelled with the served base, so the site
// works both at the root and under a subpath (SITE_BASE).
export const asset = (path: string) => import.meta.env.BASE_URL + path.replace(/^\/+/, '')
