import { Link, createFileRoute } from '@tanstack/solid-router'
import { For, createSignal, type JSX } from 'solid-js'
import { Layout } from '../components/Layout'
import { ScrollStory } from '../components/ScrollStory'
import { Cover } from '../components/Cover'
import { GitHubMark, Icon, type IconName } from '../components/Icon'
import { MilkMark } from '../components/MilkMark'
import { ThemeSwitch } from '../theme'
import { apk, asset, awesome, downloadUrl, edition, mygo, release, repo } from '../site'

export const Route = createFileRoute('/')({
  component: Home,
})

function Home() {
  return (
    <Layout>
      <Hero />
      <Museum />
      <ScrollStory />
      <Desktop />
      <Features />
      <Mobile />
      <Look />
      <Get />
    </Layout>
  )
}

function Hero() {
  return (
    <section class="hero">
      <div class="hero-glow" aria-hidden="true" />
      <div class="hero-text">
        <p class="eyebrow">
          <span class="pill">开源</span>网易云音乐客户端 · 桌面与 Android
        </p>
        <h1 class="display hero-title">
          <span>把一首歌，</span>
          <span>听成一幅画。</span>
        </h1>
        <p class="lede">
          <b>奶蛙音乐</b>是用 Go 与 <a href={mygo}>MyGo</a> 写的第三方客户端：原生界面，没有 WebView；边下边播，无损与 Hi-Res；
          逐字歌词与「律动」；刘海上的迷你播放器。桌面上安静，手机上是它自己的样子。
        </p>
        <div class="actions">
          <Link class="btn btn-primary" to="/download">
            <Icon name="download" size={17} />
            下载 {release.tag_name}
          </Link>
          <a class="btn btn-ghost" href={repo}>
            <GitHubMark size={17} />
            查看源代码
          </a>
        </div>
        <a class="listed" href={awesome}>
          <img src={asset('awesome-mygo.svg')} alt="Listed on Awesome MyGo" width="200" height="28" />
        </a>
        <p class="fine">
          <MilkMark size={16} />
          免费 · 以 AGPL-3.0 开源 · 扫码登录你的网易云账号
        </p>
      </div>

      <div class="hero-visual">
        <div class="frame" aria-hidden="true">
          <img src={asset('milkfrog.webp')} alt="" width="1200" height="1200" fetchpriority="high" />
        </div>
        <div class="now-card" aria-hidden="true">
          <Cover src={asset('art/lilies.jpg')} size={38} radius={9} />
          <span class="now-text">
            <b>睡莲</b>
            <i>MilkFrog Ensemble</i>
          </span>
          <span class="now-bars">
            <i />
            <i />
            <i />
          </span>
        </div>
        <p class="hero-note">戴耳机的奶蛙，画于某个安静的下午。</p>
      </div>
    </section>
  )
}

// The three paintings the demo of the app hangs on its walls. They come
// from the club site the app's artwork was drawn for, and are shown here as
// the app shows them, not as site illustrations of their own.
function Museum() {
  const works = [
    { src: asset('/art/lilies.jpg'), title: '睡莲池边', note: '莫奈的光，停在水面上', w: 523, h: 700 },
    { src: asset('/art/starry.jpg'), title: '星夜散步', note: '梵高的旋涡，卷着蛙的叫', w: 900, h: 672 },
    { src: asset('/art/sunflower.jpg'), title: '向日葵', note: '一整块夏天的黄', w: 527, h: 700 },
  ]
  return (
    <section class="museum" aria-label="奶蛙博物馆">
      <div class="museum-rail">
        <For each={works}>
          {(w, i) => (
            <figure class={`work w${i()}`}>
              <img src={w.src} alt={`${w.title}：${w.note}`} width={w.w} height={w.h} loading="lazy" />
              <figcaption>
                <b>{w.title}</b>
                <span>{w.note}</span>
              </figcaption>
            </figure>
          )}
        </For>
      </div>
      <p class="museum-note">
        <MilkMark size={18} />
        应用/官网部分美术资源来源为「奶蛙博物馆」
      </p>
    </section>
  )
}

function Desktop() {
  return (
    <section class="section" id="desktop">
      <div class="section-head">
        <p class="eyebrow">桌面</p>
        <h2 class="display">
          <span>一个窗口，</span>
          <span>整座音乐厅。</span>
        </h2>
        <p class="lede">
          左边是你的歌单，中间是今天该听什么，底下是播放条。原生控件，滚起来跟手，闲下来不占显卡。
        </p>
      </div>
      <div class="desk-window">
        <figure class="shot shot-main">
          <img
            src={asset('shots/desktop-home.webp')}
            alt="奶蛙音乐桌面版的首页：左边是歌单，中间是每日推荐和推荐歌单，底下是播放条"
            width={1600}
            height={1003}
          />
        </figure>
        <figure class="shot shot-side">
          <img
            src={asset('shots/desktop-queue.webp')}
            alt="正在播放的队列：封面铺成整页的底色，曲目一条条排下去"
            width={1600}
            height={1003}
            loading="lazy"
          />
        </figure>
        <p class="hint">真实界面，截自 macOS 版 0.2.1。</p>
      </div>
    </section>
  )
}

type Feature = { icon: IconName; title: string; body: string; wide?: boolean; extra?: () => JSX.Element }

const features: Feature[] = [
  {
    icon: 'wave',
    title: '五档音质，边下边播',
    body: '标准、较高、极高、无损（FLAC）与 Hi-Res，按耳朵和网速挑，不用等整首下完。',
    wide: true,
    extra: () => <Quality />,
  },
  {
    icon: 'qr',
    title: '扫码登录',
    body: '用网易云音乐 App 扫一扫。登录态保存在系统凭据存储里，不进配置文件。',
  },
  {
    icon: 'calendar',
    title: '每天六点的新歌',
    body: '每日推荐、推荐歌单、排行榜、我的歌单，一处看完。',
  },
  {
    icon: 'search',
    title: '搜得到，也找得回',
    body: '单曲、歌手、专辑、用户与播客，输入时给建议，搜索历史留着。',
  },
  {
    icon: 'radio',
    title: '私人 FM 与心动',
    body: '推荐、熟悉、探索三种口味；也可以从一首喜欢的歌出发，一路心动下去。',
  },
  {
    icon: 'sparkle',
    title: '拿不到，就再找一条路',
    body: '网易云没有播放地址时，依次试酷我与 YouTube；酷我无损优先 FLAC。',
  },
  {
    icon: 'disk',
    title: '听过的，就在本机',
    body: '播放过的缓存在磁盘上，下一次不用再等那几秒。',
  },
  {
    icon: 'volume',
    title: '温柔的音量',
    body: '整首提前测好响度，发声前定好增益；暂停与继续淡出淡入，拖进度没有杂音。',
    extra: () => <Fade />,
  },
  {
    icon: 'history',
    title: '从上次停下的地方',
    body: '退出再打开，队列与进度都在原处，不会重头来。',
  },
  {
    icon: 'queue',
    title: '下一首，混进来',
    body: '在乐句边界按速度与调性对齐，低频先换手，像 DJ 换碟——设置里可以打开。',
  },
  {
    icon: 'lyrics',
    title: '逐字歌词与「律动」',
    body: '逐字高亮与翻译同屏；网易云缺歌词时去 QQ 音乐补，缺哪样补哪样。还有歌曲评论。',
    wide: true,
  },
  {
    icon: 'notch',
    title: '刘海上的播放器',
    body: '顶部一颗小奶蛙，移过去展开；开「词岛」只剩一行歌词，不挡点击。',
  },
  {
    icon: 'heart',
    title: '喜欢、队列、随机循环',
    body: '该有的都有，待播清单可以拖动改顺序，右键还能「下一首播放」。',
  },
  {
    icon: 'sun',
    title: '浅色、深色、跟随系统',
    body: '和这个网站一样。',
    extra: () => <ThemeSwitch labels class="feature-theme" />,
  },
]

function Features() {
  return (
    <section id="features" class="section">
      <div class="section-head">
        <p class="eyebrow">功能</p>
        <h2 class="display">
          <span>该有的，</span>
          <span>都在。</span>
        </h2>
        <p class="lede">从发现到播放，每一处都为桌面重新做过；不放进网页壳子，也就不必迁就网页。</p>
      </div>
      <div class="features">
        <For each={features}>
          {(f) => (
            <article class="feature" classList={{ wide: f.wide }}>
              <div class="feature-icon">
                <Icon name={f.icon} size={20} />
              </div>
              <h3>{f.title}</h3>
              <p>{f.body}</p>
              {f.extra?.()}
            </article>
          )}
        </For>
      </div>
    </section>
  )
}

const qualities = [
  { name: '标准', spec: '128 kbps · MP3' },
  { name: '较高', spec: '192 kbps · MP3' },
  { name: '极高', spec: '320 kbps · MP3' },
  { name: '无损', spec: '最高 48 kHz / 16 bit · FLAC' },
  { name: 'Hi-Res', spec: '最高 192 kHz / 24 bit · FLAC' },
]

// The settings' choice of quality, as the app shows it.
function Quality() {
  const [q, setQ] = createSignal(3)
  return (
    <div class="quality">
      <div class="segmented" role="radiogroup" aria-label="音质">
        <For each={qualities}>
          {(item, i) => (
            <button
              type="button"
              role="radio"
              aria-checked={q() === i()}
              classList={{ on: q() === i() }}
              onClick={() => setQ(i())}
            >
              <span>{item.name}</span>
            </button>
          )}
        </For>
      </div>
      <p class="quality-spec">{qualities[q()].spec}</p>
    </div>
  )
}

// A wave fading out at a pause and back in, drawn.
function Fade() {
  const bars = Array.from({ length: 44 }, (_, i) => {
    const env = i < 16 ? 1 : i < 22 ? 1 - (i - 16) / 6 : i < 26 ? 0 : Math.min((i - 26) / 6, 1)
    return Math.max(0.06, env * (0.45 + 0.55 * Math.abs(Math.sin(i * 1.7) * Math.cos(i * 0.6))))
  })
  return (
    <div class="fade" aria-hidden="true">
      <For each={bars}>{(h) => <i style={{ height: `${h * 100}%` }} />}</For>
      <span class="fade-mark">暂停</span>
    </div>
  )
}

function Mobile() {
  const points = [
    '底部三个标签：发现、播客、我的，每个标签记着自己走过的页面',
    '返回键一层层退，退到根再交还给系统',
    '播放条缩在标签栏上方，两像素的进度线，点开就是播放页',
    '播放页两页：封面与歌词，左右滑动或者点封面',
    '页面通到状态栏与手势条底下，底色调成封面主色',
    '歌手、专辑、歌单、每日推荐在手机上都改成竖排，按钮更短',
  ]
  return (
    <section class="section mobile" id="android">
      <div class="mobile-text">
        <p class="eyebrow">
          <span class="pill">0.2.1 首发</span>Android
        </p>
        <h2 class="display">
          <span>手机上，</span>
          <span>它长成手机的样子。</span>
        </h2>
        <p class="lede">不是把一个桌面窗口塞进屏幕，而是重新排过：竖排的卡片、滑动换页、贴着拇指的控件。</p>
        <ul class="ticks">
          <For each={points}>{(p) => <li>{p}</li>}</For>
        </ul>
        <div class="actions">
          <a class="btn btn-primary" href={downloadUrl(apk('arm64-v8a'))}>
            <Icon name="download" size={17} />
            下载 APK（ARM64）
          </a>
          <a class="btn btn-ghost" href={downloadUrl(apk('armeabi-v7a'))}>
            32 位版本
          </a>
        </div>
        <p class="fine">Google Play 用 .aab 上传；包名 bond.naiwagroup.music</p>
      </div>
      <div class="phones">
        <For
          each={[
            {
              src: asset('/shots/phone-discover.webp'),
              alt: 'Android 版的发现页：每日推荐、私人 FM 和推荐歌单',
              cap: '发现',
            },
            {
              src: asset('/shots/phone-player.webp'),
              alt: '播放页：封面占满上半屏，底下是进度条和控件',
              cap: '播放',
            },
            {
              src: asset('/shots/phone-lyrics.webp'),
              alt: '歌词页：中英双语歌词浮在封面颜色的底上',
              cap: '歌词',
            },
          ]}
        >
          {(p) => (
            <figure class="phone">
              <div class="phone-shot">
                <img src={p.src} alt={p.alt} width={720} height={1616} loading="lazy" />
              </div>
              <figcaption>{p.cap}</figcaption>
            </figure>
          )}
        </For>
      </div>
    </section>
  )
}

function Look() {
  const notes = [
    { t: '日光', d: '米白的纸，阳光的黄，字是深褐的墨' },
    { t: '夜色', d: '深棕的底，黄油一样亮的主色' },
    { t: '跟随系统', d: '电脑换，它跟着换，不闪' },
  ]
  return (
    <section class="section look" id="look">
      <div class="section-head">
        <p class="eyebrow">外观</p>
        <h2 class="display">
          <span>两面，</span>
          <span>一副颜色。</span>
        </h2>
        <p class="lede">奶蛙的黄是同一支颜料，白天摊在纸上，晚上点成灯。主题记在本机，下次打开还是那一面。</p>
      </div>
      <div class="look-row">
        <div class="look-swatches" aria-hidden="true">
          <span style={{ background: '#faf6e9' }} />
          <span style={{ background: '#f4ebd0' }} />
          <span style={{ background: '#f2cc48' }} />
          <span style={{ background: '#526c3c' }} />
          <span style={{ background: '#423520' }} />
          <span style={{ background: '#1f1c13' }} />
        </div>
        <For each={notes}>
          {(n) => (
            <div class="look-note">
              <b>{n.t}</b>
              <span>{n.d}</span>
            </div>
          )}
        </For>
        <ThemeSwitch labels class="look-switch" />
      </div>
    </section>
  )
}

function Get() {
  return (
    <section class="section get" id="get">
      <div class="section-head">
        <p class="eyebrow">下载</p>
        <h2 class="display">
          <span>装上一个，</span>
          <span>慢慢听。</span>
        </h2>
        <p class="lede">
          {release.tag_name.replace(/^v/, '')} 版，桌面三个系统与 Android，一个安装包，或者一行命令。装完自动更新。
        </p>
      </div>
      <div class="get-row">
        <Link class="get-tile" to="/download">
          <Icon name="monitor" size={22} />
          <b>macOS · Windows · Linux</b>
          <span>.dmg / .exe / .deb / .rpm / .pkg.tar.zst / .tar.gz</span>
        </Link>
        <a class="get-tile" href={downloadUrl(apk('arm64-v8a'))}>
          <Icon name="download" size={22} />
          <b>Android</b>
          <span>APK，ARM64 与 armeabi-v7a</span>
        </a>
        <a class="get-tile" href={edition}>
          <GitHubMark size={22} />
          <b>所有版本</b>
          <span>更新说明、校验值与旧版</span>
        </a>
      </div>
      <p class="fine">
        需要 macOS 13 或更新 · Windows 10 或更新 · 与网易云音乐官方无关 · 数据只走你自己的账号
      </p>
    </section>
  )
}
