import { createFileRoute } from '@tanstack/solid-router'
import { For, Show, createSignal, onMount } from 'solid-js'
import { Layout } from '../components/Layout'
import { GitHubMark, Icon } from '../components/Icon'
import { MilkMark } from '../components/MilkMark'
import { apk, downloadUrl, edition, release, repo, site } from '../site'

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

const platforms: { os: OS; name: string; builds: Build[] }[] = [
  {
    os: 'mac',
    name: 'macOS',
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
    builds: [
      { label: 'ARM64', kind: '.apk', match: (name) => name === apk('arm64-v8a'), primary: true },
      { label: 'armeabi-v7a', kind: '.apk', match: (name) => name === apk('armeabi-v7a') },
      { label: 'Google Play', kind: '.aab', match: has('.aab') },
    ],
  },
]

const installSh = `curl -fsSL ${repo}/releases/latest/download/install.sh | sh`
const installPs = `irm ${repo}/releases/latest/download/install.ps1 | iex`
const domesticDownload = { url: 'https://wwbac.lanzoue.com/b01jtlbqrg', password: '84sl' }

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

  const [source, setSource] = createSignal<'github' | 'command'>('github')
  const [domesticOpen, setDomesticOpen] = createSignal(false)
  let domesticDialog!: HTMLDialogElement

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
          <div class="segmented download-sources" role="group" aria-label="下载源">
            <button
              type="button"
              classList={{ on: !domesticOpen() && source() === 'github' }}
              aria-pressed={source() === 'github'}
              aria-controls="github-downloads"
              onClick={() => setSource('github')}
            >
              <GitHubMark size={16} /> GitHub 直源下载
            </button>
            <button
              type="button"
              classList={{ on: domesticOpen() }}
              aria-haspopup="dialog"
              aria-controls="domestic-download"
              onClick={(event) => {
                event.currentTarget.focus({ preventScroll: true })
                domesticDialog.showModal()
                setDomesticOpen(true)
              }}
            >
              <Icon name="cloud" size={16} /> 国内网盘下载
            </button>
            <button
              type="button"
              classList={{ on: !domesticOpen() && source() === 'command' }}
              aria-pressed={source() === 'command'}
              aria-controls="command-install"
              onClick={() => setSource('command')}
            >
              <Icon name="terminal" size={16} /> 命令行安装
            </button>
          </div>
        </div>

        <div id="github-downloads" hidden={source() !== 'github'}>
          <GitHubDownloads os={os()} />
        </div>
        <div id="command-install" hidden={source() !== 'command'}>
          <div class="install">
            <h2>用一行命令安装</h2>
            <p>下载最新版本，装到你的用户目录，以后同样自动更新。</p>
            <Command label="macOS 与 Linux" text={installSh} />
            <Command label="Windows PowerShell" text={installPs} />
          </div>
        </div>
        <DomesticDownloadDialog
          ref={(dialog) => { domesticDialog = dialog }}
          onClose={() => setDomesticOpen(false)}
        />

        <p class="fine download-more">
          <GitHubMark size={14} />
          <a href={edition}>所有版本与更新说明</a>
        </p>
      </section>
    </Layout>
  )
}

function GitHubDownloads(props: { os?: OS }) {
  const checks = release.assets.filter((a) => a.name !== 'SHA256SUMS').slice(0, 3)

  return (
    <>
      <div class="platforms">
        <For each={platforms}>
          {(p) => (
            <article class="platform">
              <div class="platform-head">
                <h2>{p.name}</h2>
                <Show when={props.os === p.os}>
                  <span class="pill">你的系统</span>
                </Show>
              </div>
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
    </>
  )
}

function DomesticDownloadDialog(props: { ref: (dialog: HTMLDialogElement) => void; onClose: () => void }) {
  return (
    <dialog
      ref={props.ref}
      id="domestic-download"
      class="download-dialog"
      aria-labelledby="domestic-download-title"
      onClose={props.onClose}
    >
      <h2 id="domestic-download-title">国内网盘下载</h2>
      <p>打开蓝奏云后，输入提取码即可查看安装包。</p>
      <dl class="download-share">
        <dt>分享链接</dt>
        <dd><code>{domesticDownload.url}</code></dd>
        <dt>提取码</dt>
        <dd><code>{domesticDownload.password}</code></dd>
      </dl>
      <div class="actions">
        <form method="dialog">
          <button type="submit" class="btn btn-ghost">关闭</button>
        </form>
        <a class="btn btn-primary" href={domesticDownload.url} target="_blank" rel="noopener noreferrer">
          前往蓝奏云 <Icon name="arrow" size={16} />
        </a>
      </div>
    </dialog>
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
