import { For, Show, createSignal, onCleanup, onMount } from 'solid-js'
import { Icon } from './Icon'
import { MilkMark } from './MilkMark'
import { asset } from '../site'

type Act = { kicker: string; title: string; body: string }

const acts: Act[] = [
  {
    kicker: '一 · 找到',
    title: '每天六点，桌上多一张新的画',
    body: '每日推荐、推荐歌单、排行榜、私人 FM 与心动模式。扫码登录你的账号，喜欢过的、听过的、收藏的歌单都在原处，不用重新养一遍。',
  },
  {
    kicker: '二 · 听见',
    title: '边下边播，一路到 Hi-Res',
    body: '标准、较高、极高、无损（FLAC）与 Hi-Res，按耳朵和网速挑。网易云拿不到播放地址时，按 设置 → 音源 里的顺序去酷我与 YouTube 找同一首歌，试不出来就跳过。',
  },
  {
    kicker: '三 · 看见',
    title: '每个字，都跟着唱到的地方浮起来',
    body: '逐字歌词与翻译同屏。切到「律动」，字随演唱抬升、泛光、落定；句子换行时向中心折叠再展开。网易云缺歌词时去找 QQ 音乐，缺哪样补哪样。',
  },
  {
    kicker: '四 · 接住',
    title: '你想听的时候，它就在刘海那儿',
    body: '屏幕顶部一颗小小的奶蛙，指针移过去展开成迷你播放器；开「词岛」，它就只剩一行正在唱的歌词，不挡点击，鼠标一靠近就淡下去。',
  },
  {
    kicker: '五 · 留下',
    title: '下一首，是混进来的',
    body: '听过的存在本机，再放不用等；关掉再开，从上次的队列和进度接着走。开「智能过渡」，下一首会在乐句边界按速度与调性对齐混进来，低频先换手。',
  },
]

// The five acts of one song, told while the page scrolls: the stage holds
// still in the middle of the viewport and its contents swap as each step
// of the text comes up. Without JavaScript the first act stays, and the
// text below it still reads on its own.
// A blurred copy of the sleeve behind each act, the way the player itself
// tints its background with the cover.
function art(src: string) {
  return { '--art': `url(${asset(src)})` }
}

export function ScrollStory() {
  const [act, setAct] = createSignal(0)
  let steps: HTMLDivElement | undefined

  onMount(() => {
    const nodes = () => Array.from(steps?.querySelectorAll<HTMLElement>('.step') ?? [])
    const io = new IntersectionObserver(
      (entries) => {
        for (const e of entries) {
          if (e.isIntersecting) {
            const i = Number((e.target as HTMLElement).dataset.act)
            if (!Number.isNaN(i)) setAct(i)
          }
        }
      },
      { rootMargin: '-46% 0px -46% 0px', threshold: 0 },
    )
    nodes().forEach((n) => io.observe(n))
    onCleanup(() => io.disconnect())
  })

  return (
    <section class="story" id="story">
      <div class="section-head">
        <p class="eyebrow">一首歌的五幕</p>
        <h2 class="display">
          <span>从点开，</span>
          <span>到它在你耳朵里。</span>
        </h2>
        <p class="lede">往下滚，跟着一首歌走一遍。每一步都是这个客户端真的在做的事。</p>
      </div>

      <div class="story-body">
        <div class="story-stage">
          <div class="stage-frame" data-act={act()}>
            <div class="stage-act" classList={{ on: act() === 0 }} style={art('/art/lilies.jpg')}>
              <DailyCard />
            </div>
            <div class="stage-act" classList={{ on: act() === 1 }} style={art('/art/starry.jpg')}>
              <QualityCard />
            </div>
            <div class="stage-act" classList={{ on: act() === 2 }} style={art('/art/lilies.jpg')}>
              <LyricsCard />
            </div>
            <div class="stage-act" classList={{ on: act() === 3 }} style={art('/art/sunflower.jpg')}>
              <NotchCard />
            </div>
            <div class="stage-act" classList={{ on: act() === 4 }} style={art('/art/starry.jpg')}>
              <QueueCard />
            </div>
            <div class="stage-dots" aria-hidden="true">
              <For each={acts}>{(_, i) => <i classList={{ on: act() === i() }} />}</For>
            </div>
          </div>
        </div>

        <div class="story-steps" ref={steps}>
          <For each={acts}>
            {(a, i) => (
              <article class="step" classList={{ on: act() === i() }} data-act={i()}>
                <p class="eyebrow">{a.kicker}</p>
                <h3 class="display step-title">{a.title}</h3>
                <p class="lede">{a.body}</p>
              </article>
            )}
          </For>
        </div>
      </div>
    </section>
  )
}

// Act one: the daily card, as it arrives.
function DailyCard() {
  const rows = ['睡莲 · MilkFrog Ensemble', '水面的光 · Cicada', 'Near Light · Ólafur Arnalds']
  return (
    <div class="stage-paper">
      <div class="stage-head">
        <MilkMark size={26} />
        <span>11月26日 · 每日推荐</span>
      </div>
      <div class="stage-daily">
        <div class="stage-art">
          <img src={asset('art/lilies.jpg')} alt="奶蛙在睡莲池上，莫奈笔触的油画" loading="lazy" />
        </div>
        <div class="stage-daily-text">
          <b>今天有 30 首</b>
          <ul>
            <For each={rows}>{(r) => <li>{r}</li>}</For>
          </ul>
        </div>
      </div>
    </div>
  )
}

// Act two: the quality control, a wave and the buffer filling behind it.
function QualityCard() {
  const bars = Array.from({ length: 46 }, (_, i) => 0.3 + 0.7 * Math.abs(Math.sin(i * 0.9) * Math.cos(i * 0.31)))
  return (
    <div class="stage-paper">
      <div class="stage-head">
        <Icon name="wave" size={18} />
        <span>边下边播</span>
      </div>
      <div class="quality">
        <div class="segmented" role="radiogroup" aria-label="音质">
          <For each={['标准', '较高', '极高', '无损', 'Hi-Res']}>
            {(q, i) => (
              <span class="seg" classList={{ on: i() === 4 }}>
                {q}
              </span>
            )}
          </For>
        </div>
        <p class="quality-spec">最高 192 kHz / 24 bit · FLAC</p>
      </div>
      <div class="stage-wave" aria-hidden="true">
        <For each={bars}>{(h) => <i style={{ height: `${h * 100}%` }} />}</For>
        <span class="stage-wave-fill" />
      </div>
    </div>
  )
}

// Act three: a line of lyrics, the sung part lit, the rest waiting.
function LyricsCard() {
  return (
    <div class="stage-paper stage-lyrics">
      <p class="ly-now">
        <span class="sung">水面上开着</span>
        <span class="waiting">一朵不会谢的</span>
      </p>
      <p class="ly-trans">Upon the water blooms a flower that never fades</p>
      <p class="ly-next">而我坐着，等夏天再来</p>
    </div>
  )
}

// Act four: the notch player, with the island lyric under it.
function NotchCard() {
  return (
    <div class="stage-paper stage-notch">
      <div class="notch">
        <span class="notch-pip" aria-hidden="true">
          <MilkMark size={22} />
        </span>
        <span class="notch-text">
          <b>睡莲</b>
          <span>MilkFrog Ensemble</span>
        </span>
        <span class="notch-wave" aria-hidden="true">
          <i />
          <i />
          <i />
        </span>
        <span class="notch-line" aria-hidden="true" />
      </div>
      <div class="island">
        <p>
          <span class="sung">水面上开着</span>一朵不会谢的
        </p>
        <p class="island-tr">Upon the water blooms a flower that never fades</p>
      </div>
    </div>
  )
}

// Act five: the queue, and the crossfade into the next song.
function QueueCard() {
  const queue = [
    { t: '睡莲', a: 'MilkFrog Ensemble', now: true },
    { t: '星夜散步', a: 'MilkFrog Ensemble' },
    { t: '向日葵', a: 'MilkFrog Ensemble' },
    { t: '麦田的风', a: 'Cicada' },
  ]
  const bars = Array.from({ length: 60 }, (_, i) => {
    const a = 0.9 * Math.max(0, 1 - i / 34)
    const b = 0.9 * Math.max(0, (i - 26) / 34)
    return Math.max(0.05, Math.max(a, b) * (0.55 + 0.45 * Math.abs(Math.sin(i * 1.3))))
  })
  return (
    <div class="stage-paper">
      <div class="stage-head">
        <Icon name="queue" size={18} />
        <span>待播清单</span>
      </div>
      <ul class="stage-queue">
        <For each={queue}>
          {(q) => (
            <li classList={{ now: q.now }}>
              <span class="q-dot" aria-hidden="true" />
              <b>{q.t}</b>
              <span>{q.a}</span>
            </li>
          )}
        </For>
      </ul>
      <div class="stage-xfade" aria-hidden="true">
        <For each={bars}>{(h) => <i style={{ height: `${h * 100}%` }} />}</For>
      </div>
      <p class="stage-foot">
        <Show when={true}>
          <span>智能过渡 · 低频先换手</span>
        </Show>
      </p>
    </div>
  )
}
