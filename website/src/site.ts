export const repo = 'https://github.com/MilkFrogDevGroup/milkfrog-music'
export const mygo = 'https://mygo.egoist.dev'
export const edition = `${repo}/releases`

export type Asset = { name: string; size: number }
export type Release = { tag_name: string; published_at: string; assets: Asset[] }

// The release the download page links to. It is written down here rather
// than fetched: the site builds without network access, and a release that
// is published later is linked to by editing this list.
export const release: Release = {
  tag_name: 'v0.2.1',
  published_at: '2026-11-18T13:10:35Z',
  assets: [
    { name: 'install.sh', size: 21186 },
    { name: 'install.ps1', size: 6995 },
    { name: 'rookie-music-0.2.1-arm64.dmg', size: 8687104 },
    { name: 'rookie-music-0.2.1-amd64.dmg', size: 9744384 },
    { name: 'rookie-music-setup-0.2.1-amd64.exe', size: 7732717 },
    { name: 'rookie-music-setup-0.2.1-arm64.exe', size: 6659606 },
    { name: 'rookie-music_0.2.1_amd64.deb', size: 9218290 },
    { name: 'rookie-music_0.2.1_arm64.deb', size: 8384438 },
    { name: 'rookie-music-0.2.1-1.x86_64.rpm', size: 9219341 },
    { name: 'rookie-music-0.2.1-1.aarch64.rpm', size: 8384792 },
    { name: 'rookie-music-0.2.1-1-x86_64.pkg.tar.zst', size: 8909567 },
    { name: 'rookie-music-0.2.1-1-aarch64.pkg.tar.zst', size: 8046258 },
    { name: 'rookie-music-0.2.1-linux-amd64.tar.gz', size: 9704764 },
    { name: 'rookie-music-0.2.1-linux-arm64.tar.gz', size: 8870963 },
    { name: 'rookie-music-0.2.1-arm64-v8a.apk', size: 23454823 },
    { name: 'rookie-music-0.2.1-armeabi-v7a.apk', size: 23059745 },
    { name: 'rookie-music-0.2.1.aab', size: 27009586 },
    { name: 'SHA256SUMS', size: 1564 },
  ],
}

export const downloadUrl = (name: string) => `${repo}/releases/download/${release.tag_name}/${name}`

export const site = {
  name: '奶蛙音乐',
  latin: 'MilkFrog Music',
  title: '奶蛙音乐 · MilkFrog Music — 原生的网易云音乐客户端',
  description:
    '用 Go 与 MyGo 写成的第三方网易云音乐客户端，桌面与 Android。原生界面，没有 WebView；边下边播，无损与 Hi-Res，逐字歌词与律动，刘海播放器。',
}
