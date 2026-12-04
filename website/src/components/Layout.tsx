import { Link } from '@tanstack/solid-router'
import { createSignal, onCleanup, onMount, type JSX } from 'solid-js'
import { GitHubMark } from './Icon'
import { MilkMark } from './MilkMark'
import { ThemeSwitch } from '../theme'
import { awesome, repo, site } from '../site'

export function Layout(props: { children: JSX.Element }) {
  return (
    <>
      <Header />
      <main>{props.children}</main>
      <Footer />
    </>
  )
}

function Header() {
  // Hairline and frosted backing only once the page has scrolled under it.
  const [scrolled, setScrolled] = createSignal(false)
  onMount(() => {
    const on = () => setScrolled(window.scrollY > 8)
    on()
    window.addEventListener('scroll', on, { passive: true })
    onCleanup(() => window.removeEventListener('scroll', on))
  })
  return (
    <header class="nav" classList={{ scrolled: scrolled() }}>
      <div class="nav-inner">
        <Link to="/" class="brand" aria-label={site.name}>
          <MilkMark size={30} />
          <span>{site.name}</span>
        </Link>
        <nav class="nav-links" aria-label="页面">
          <Link to="/" hash="features">
            功能
          </Link>
          <Link to="/" hash="android">
            Android
          </Link>
          <Link to="/download" class="nav-download">
            下载
          </Link>
        </nav>
        <div class="nav-end">
          <ThemeSwitch class="nav-theme" />
          <a class="icon-link" href={repo} aria-label="GitHub 上的源代码">
            <GitHubMark size={19} />
          </a>
        </div>
      </div>
    </header>
  )
}

function Footer() {
  return (
    <footer class="footer">
      <div class="footer-inner">
        <span class="footer-brand">
          <MilkMark size={22} />
          {site.name} · {site.latin}
        </span>
        <span class="footer-note">
          以 <a href={`${repo}/blob/main/LICENSE`}>AGPL-3.0</a> 开源 · 收录于{' '}
          <a href={awesome}>Awesome MyGo</a> · 与网易云音乐官方无关 · 歌曲与封面来自你自己的账号
        </span>
        <a class="icon-link" href={repo} aria-label="GitHub 上的源代码">
          <GitHubMark size={17} />
        </a>
      </div>
    </footer>
  )
}
