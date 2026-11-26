import { createFileRoute } from '@tanstack/solid-router'
import { For, Show, createSignal, onMount } from 'solid-js'
import { Layout } from '../components/Layout'
import { GitHubMark, Icon } from '../components/Icon'
import { MilkMark } from '../components/MilkMark'
import { downloadUrl, edition, release, repo, site } from '../site'

export const Route = createFileRoute('/download')({
  head: () => ({ meta: [{ title: `下载 · ${site.name}` }] }),
  component: Download,
})

type OS = 'mac' | 'windows' | 'linux' | 'android'

// A download of a platform: the asset of the release it is, found by its
// name, as the release names installers.
type Build = { label: string; kind: string; match: (name: string) => boolean; primary?: boolean; note?: string }

const has = (...parts: string[]) => (name: string) => {
  const n = name.toLowerCase()
  return parts.every((p) => n.includes(p))
}

const platforms: { os: OS; name: string; note: string; builds: Build[] }[] = [
  {
    os: 'mac',
    name: 'macOS',
    note: 'macOS 13 或更新，已签名并经过 Apple 公证',
    builds: [
      { label: 'Apple 芯片', kind: '.dmg', match: has('arm64.dmg'), primary: true },
      { label: 'Intel', kind: '.dmg', match: has('amd64.dmg') },
      { label: 'Apple 芯片', kind: '.tar.gz', match: has('darwin', 'arm64', '.tar.gz') },
      { label: 'Intel', kind: '.tar.gz', match: has('darwin', 'amd64', '.tar.gz') },
    ],
  },
  {
    os: 'windows',
    name: 'Windows',
    note: 'Windows 10 或更新；安装到当前用户，不需要管理员权限',
    builds: [
      { label: 'x64', kind: '安装程序', match: has('setup', 'amd64', '.exe'), primary: true },
      { label: 'ARM64', kind: '安装程序', match: has('setup', 'arm64', '.exe') },
      { label: 'x64', kind: '.tar.gz', match: has('windows', 'amd64', '.tar.gz') },
      { label: 'ARM64', kind: '.tar.gz', match: has('windows', 'arm64', '.tar.gz') },
    ],
  },
  {
    os: 'linux',
    name: 'Linux',
    note: 'Debian/Ubuntu 用 .deb，Fedora/RHEL 用 .rpm，Arch 用 .pkg.tar.zst，其他发行版用压缩包',
    builds: [
      { label: 'x64', kind: '.deb', match: has('_amd64.deb'), primary: true },
      { label: 'ARM64', kind: '.deb', match: has('_arm64.deb') },
      { label: 'x64', kind: '.rpm', match: has('x86_64.rpm') },
      { label: 'ARM64', kind: '.rpm', match: has('aarch64.rpm') },
      { label: 'Arch x64', kind: '.pkg.tar.zst', match: has('x86_64.pkg.tar.zst') },
      { label: 'Arch ARM64', kind: '.pkg.tar.zst', match: has('aarch64.pkg.tar.zst') },
      { label: 'x64', kind: '.tar.gz', match: has('linux', 'amd64', '.tar.gz') },
      { label: 'ARM64', kind: '.tar.gz', match: has('linux', 'arm64', '.tar.gz') },
    ],
  },
  {
    os: 'android',
    name: 'Android',
    note: '侧载用 .apk；上架 Google Play 的是 .aab。包名 com.rookie.music',
    builds: [
      { label: 'ARM64', kind: '.apk', match: has('arm64-v8a.apk'), primary: true },
      { label: 'armeabi-v7a', kind: '.apk', match: has('armeabi-v7a.apk') },
      { label: 'Google Play', kind: '.aab', match: has('.aab') },
    ],
  },
]

const installSh = `curl -fsSL ${repo}/releases/latest/download/install.sh | sh`
const installPs = `irm ${repo}/releases/latest/download/install.ps1 | iex`

const asset = (b: Build) => release.assets.find((a) => b.match(a.name))

// Install scripts are a few kilobytes; showing them as 0.0 MB reads like a bug.
function megabytes(bytes: number) {
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

function day(iso: string) {
  const d = new Date(iso)
  return `${d.getFullYear()}年${d.getMonth() + 1}月${d.getDate()}日`
}

function Download() {
  // The page is rendered at build time; the system of the visitor comes
  // once it runs in the browser.
  const [os, setOS] = createSignal<OS>()
  onMount(() => {
    const ua = navigator.userAgent
    if (/Android/.test(ua)) setOS('android')
    else if (/iPhone|iPad/.test(ua)) setOS(undefined)
    else if (/Mac/.test(ua)) setOS('mac')
    else if (/Windows/.test(ua)) setOS('windows')
    else if (/Linux|X11/.test(ua)) setOS('linux')
  })

  const checks = release.assets.filter((a) => a.name !== 'SHA256SUMS').slice(0, 3)

  return (
    <Layout>
      <section class="download">
        <div class="section-head download-head">
          <p class="eyebrow">
            <MilkMark size={18} />
            下载
          </p>
          <h1 class="display">
            <span>把奶蛙，</span>
            <span>放进你的机器。</span>
          </h1>
          <p class="fine download-version">
            版本 {release.tag_name.replace(/^v/, '')} · 发布于 {day(release.published_at)} · 桌面与 Android 同一个版本号
          </p>
        </div>

        <div class="platforms">
          <For each={platforms}>
            {(p) => (
              <article class="platform">
                <div class="platform-head">
                  <h2>{p.name}</h2>
                  <Show when={os() === p.os}>
                    <span class="pill">你的系统</span>
                  </Show>
                </div>
                <p class="platform-note">{p.note}</p>
                <div class="platform-builds">
                  <For each={p.builds}>
                    {(b) => {
                      const a = asset(b)
                      return (
                        <a
                          class="build"
                          classList={{ primary: b.primary }}
                          href={a ? downloadUrl(a.name) : edition}
                        >
                          <Icon name="download" size={16} />
                          <span class="build-label">{b.label}</span>
                          <span class="build-kind">{b.kind}</span>
                          <Show when={a}>{(x) => <span class="build-size">{megabytes(x().size)}</span>}</Show>
                        </a>
                      )
                    }}
                  </For>
                </div>
              </article>
            )}
          </For>
        </div>

        <div class="install">
          <h2>用一行命令安装</h2>
          <p>下载最新版本，装到你的用户目录，以后同样自动更新。</p>
          <Command label="macOS 与 Linux" text={installSh} />
          <Command label="Windows PowerShell" text={installPs} />
        </div>

        <div class="checks">
          <h2>校验</h2>
          <p>
            下载之后，可以对着 <a href={downloadUrl('SHA256SUMS')}>SHA256SUMS</a> 核一遍。下面是最常下的几个文件的体积：
          </p>
          <ul class="check-list">
            <For each={checks}>
              {(a) => (
                <li>
                  <code>{a.name}</code>
                  <span>{megabytes(a.size)}</span>
                </li>
              )}
            </For>
          </ul>
          <pre class="check-cmd">
            <code>{`shasum -a 256 -c SHA256SUMS --ignore-missing`}</code>
          </pre>
        </div>

        <p class="fine download-more">
          <GitHubMark size={14} />
          <a href={edition}>所有版本与更新说明</a>
        </p>
      </section>
    </Layout>
  )
}

function Command(props: { label: string; text: string }) {
  const [copied, setCopied] = createSignal(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  const copy = () => {
    navigator.clipboard?.writeText(props.text).then(() => {
      setCopied(true)
      clearTimeout(timer)
      timer = setTimeout(() => setCopied(false), 1600)
    })
  }
  return (
    <div class="command">
      <span class="command-label">{props.label}</span>
      <div class="command-line">
        <code>{props.text}</code>
        <button type="button" class="command-copy" onClick={copy} aria-label={`拷贝${props.label}的安装命令`}>
          {copied() ? '已拷贝' : '拷贝'}
        </button>
      </div>
    </div>
  )
}
