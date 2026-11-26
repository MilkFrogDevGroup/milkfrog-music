import { For, createSignal, onMount } from 'solid-js'
import { Icon, Transport, type IconName } from './Icon'
import { Cover } from './Cover'
import { Like } from './Like'
import { MilkMark } from './MilkMark'
import { clock, playing, position, seek, toggle, track } from '../player'

const weekdays = ['星期日', '星期一', '星期二', '星期三', '星期四', '星期五', '星期六']

// The greeting over the home page, as the app words it by the hour.
function greeting(h: number) {
  if (h < 5) return '夜深了'
  if (h < 11) return '早上好'
  if (h < 13) return '中午好'
  if (h < 18) return '下午好'
  if (h < 23) return '晚上好'
  return '夜深了'
}

const nav: { icon: IconName; label: string }[] = [
  { icon: 'home', label: '发现' },
  { icon: 'calendar', label: '每日推荐' },
  { icon: 'radio', label: '私人 FM' },
  { icon: 'chart', label: '排行榜' },
]

const playlists = [
  { name: '我喜欢的音乐', src: '/art/sunflower.jpg' },
  { name: '睡莲池边', src: '/art/lilies.jpg' },
  { name: '星夜散步', src: '/art/starry.jpg' },
  { name: '深夜写作', src: '/art/starry.jpg' },
]

const picks = [
  { name: '奶蛙博物馆', src: '/art/lilies.jpg' },
  { name: '一个人的展览', src: '/art/starry.jpg' },
  { name: '午后三点', src: '/art/sunflower.jpg' },
  { name: '安静的现场', src: '/art/lilies.jpg' },
  { name: '循环到天亮', src: '/art/starry.jpg' },
]

const charts = [
  { name: '飙升榜', src: '/art/lilies.jpg', songs: ['睡莲', '水面的光', '午后三点'] },
  { name: '新歌榜', src: '/art/starry.jpg', songs: ['星夜散步', '麦田的风', '晚风'] },
  { name: '馆藏榜', src: '/art/sunflower.jpg', songs: ['向日葵', '黄色的房间', '夏天的信'] },
]

// The app's main window, built in HTML: the sidebar, the home page with its
// daily card and charts, and the player bar. It plays the page's song.
export function AppWindow() {
  // Rendered at build time, the date is fixed; the visitor's own fills in.
  const [now, setNow] = createSignal(new Date(2026, 10, 26, 23, 30))
  onMount(() => setNow(new Date()))
  const date = () => `${now().getMonth() + 1}月${now().getDate()}日 ${weekdays[now().getDay()]}`

  return (
    <div class="window" classList={{ playing: playing() }}>
      <aside class="win-side">
        <div class="lights" aria-hidden="true">
          <i />
          <i />
          <i />
        </div>
        <div class="win-search">
          <Icon name="search" size={13} />
          搜索歌曲、歌手
        </div>
        <For each={nav}>
          {(n, i) => (
            <div class="win-nav" classList={{ on: i() === 0 }}>
              <Icon name={n.icon} size={16} />
              {n.label}
            </div>
          )}
        </For>
        <div class="win-heading">我的歌单</div>
        <For each={playlists}>
          {(p) => (
            <div class="win-list">
              <Cover src={p.src} size={22} radius={5} />
              {p.name}
            </div>
          )}
        </For>
        <div class="win-side-foot">
          <div class="win-now">
            <Cover src="/art/lilies.jpg" size={36} radius={8} />
            <div>
              <b>{track.title}</b>
              <span>{track.artist}</span>
            </div>
          </div>
        </div>
      </aside>

      <section class="win-main">
        <div class="win-page">
          <div class="win-date">{date()}</div>
          <div class="win-greet">{greeting(now().getHours())}</div>

          <div class="daily">
            <div class="daily-day" aria-hidden="true">
              {now().getDate()}
            </div>
            <div class="daily-text">
              <div class="daily-note">{date()} · 每天 6:00 更新</div>
              <div class="daily-title">每日推荐</div>
              <div class="daily-artists">奶蛙博物馆、Cicada、Ólafur Arnalds、坂本龍一 等</div>
              <button type="button" class="daily-play" onClick={toggle}>
                <span class="bars" aria-hidden="true">
                  <i />
                  <i />
                  <i />
                </span>
                {playing() ? '正在播放' : '播放'}
              </button>
            </div>
            <div class="daily-stack" aria-hidden="true">
              <Cover src="/art/starry.jpg" size={88} radius={14} class="sleeve s3" />
              <Cover src="/art/sunflower.jpg" size={96} radius={14} class="sleeve s2" />
              <div class="daily-record">
                <div class="vinyl" />
              </div>
              <Cover src="/art/lilies.jpg" size={104} radius={14} class="sleeve s1" />
            </div>
          </div>

          <div class="win-section">官方榜单</div>
          <div class="win-charts">
            <For each={charts}>
              {(c) => (
                <div class="chart">
                  <span class="chart-head">
                    <Cover src={c.src} size={22} radius={5} />
                    {c.name}
                  </span>
                  <ol>
                    <For each={c.songs}>{(s) => <li>{s}</li>}</For>
                  </ol>
                </div>
              )}
            </For>
          </div>

          <div class="win-section">推荐歌单</div>
          <div class="win-picks">
            <For each={picks}>
              {(p) => (
                <div class="pick">
                  <Cover src={p.src} size={120} radius={12} class="pick-cover" />
                  <span>{p.name}</span>
                </div>
              )}
            </For>
          </div>
        </div>

        <div class="win-bar">
          <div class="bar-song">
            <Cover src="/art/lilies.jpg" size={44} radius={8} />
            <div>
              <b>{track.title}</b>
              <span>{track.artist}</span>
            </div>
            <Like />
          </div>
          <div class="bar-center">
            <div class="bar-controls">
              <span class="ctl" aria-hidden="true">
                <Icon name="shuffle" size={14} />
              </span>
              <span class="ctl" aria-hidden="true">
                <Transport name="prev" size={16} />
              </span>
              <button type="button" class="ctl play" aria-label={playing() ? '暂停' : '播放'} onClick={toggle}>
                <Transport name={playing() ? 'pause' : 'play'} size={20} />
              </button>
              <span class="ctl" aria-hidden="true">
                <Transport name="next" size={16} />
              </span>
              <span class="ctl" aria-hidden="true">
                <Icon name="repeat" size={14} />
              </span>
            </div>
            <div class="bar-progress">
              <span>{clock(position())}</span>
              <Progress />
              <span>{clock(track.duration)}</span>
            </div>
          </div>
          <div class="bar-end" aria-hidden="true">
            <Icon name="lyrics" size={16} />
            <Icon name="queue" size={16} />
            <Icon name="volume" size={16} />
          </div>
        </div>
      </section>
    </div>
  )
}

// The progress bar: click or drag to seek.
function Progress() {
  let el!: HTMLDivElement
  const at = (e: PointerEvent) => {
    const r = el.getBoundingClientRect()
    seek((e.clientX - r.left) / r.width)
  }
  return (
    <div
      ref={el}
      class="progress"
      role="slider"
      aria-label="播放进度"
      aria-valuemin={0}
      aria-valuemax={Math.round(track.duration)}
      aria-valuenow={Math.round(position())}
      aria-valuetext={clock(position())}
      tabindex="0"
      onPointerDown={(e) => {
        el.setPointerCapture(e.pointerId)
        at(e)
      }}
      onPointerMove={(e) => el.hasPointerCapture(e.pointerId) && at(e)}
      onKeyDown={(e) => {
        const step = e.key === 'ArrowRight' ? 5 : e.key === 'ArrowLeft' ? -5 : 0
        if (step) {
          e.preventDefault()
          seek((position() + step) / track.duration)
        }
      }}
    >
      <div class="progress-fill" style={{ width: `${(position() / track.duration) * 100}%` }} />
    </div>
  )
}
