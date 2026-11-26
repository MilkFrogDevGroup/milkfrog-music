import { For } from 'solid-js'
import { Icon, Transport } from './Icon'
import { Cover } from './Cover'
import { MilkMark } from './MilkMark'

// Three screens of the Android build, drawn in HTML: the discovery tab with
// the bar over the tabs, the player page on its cover side, and the queue.
export function PhoneMock() {
  return (
    <div class="phones" aria-hidden="true">
      <Phone label="发现">
        <div class="ph-status">
          <span>9:41</span>
          <span class="ph-notch" />
          <span>▮▮▮</span>
        </div>
        <div class="ph-head">
          <MilkMark size={22} />
          <span>发现</span>
          <Icon name="search" size={16} />
        </div>
        <div class="ph-chips">
          <span class="on">每日推荐</span>
          <span>排行榜</span>
          <span>播客</span>
        </div>
        <div class="ph-cover">
          <img src="/art/lilies.jpg" alt="" loading="lazy" />
        </div>
        <div class="ph-rows">
          <For each={['奶蛙博物馆', '一个人的展览', '午后三点']}>
            {(t, i) => (
              <div class="ph-row">
                <Cover src={i() === 1 ? '/art/starry.jpg' : i() === 2 ? '/art/sunflower.jpg' : '/art/lilies.jpg'} size={34} radius={7} />
                <span>{t}</span>
              </div>
            )}
          </For>
        </div>
        <div class="ph-bar">
          <span class="ph-line">
            <i />
          </span>
          <Cover src="/art/lilies.jpg" size={28} radius={6} />
          <span class="ph-bar-text">
            <b>睡莲</b>
            <i>MilkFrog Ensemble</i>
          </span>
          <span class="ph-play">
            <Transport name="play" size={14} />
          </span>
          <span class="ph-next">
            <Transport name="next" size={14} />
          </span>
        </div>
        <div class="ph-tabs">
          <span class="on">
            <Icon name="home" size={15} />发现
          </span>
          <span>
            <Icon name="radio" size={15} />播客
          </span>
          <span>
            <Icon name="user" size={15} />我的
          </span>
        </div>
      </Phone>

      <Phone label="播放页">
        <div class="ph-status">
          <span>9:41</span>
          <span class="ph-notch" />
          <span>▮▮▮</span>
        </div>
        <div class="ph-head">
          <Icon name="arrow" size={16} class="ph-back" />
          <span>正在播放</span>
          <Icon name="queue" size={16} />
        </div>
        <div class="ph-big">
          <img src="/art/lilies.jpg" alt="" loading="lazy" />
        </div>
        <div class="ph-title">
          <b>睡莲</b>
          <span>MilkFrog Ensemble · 奶蛙博物馆</span>
        </div>
        <div class="ph-progress">
          <i />
          <span>0:42 / 3:34</span>
        </div>
        <div class="ph-controls">
          <Icon name="shuffle" size={16} />
          <Transport name="prev" size={18} />
          <span class="ph-play big">
            <Transport name="pause" size={20} />
          </span>
          <Transport name="next" size={18} />
          <Icon name="repeat" size={16} />
        </div>
      </Phone>

      <Phone label="我的">
        <div class="ph-status">
          <span>9:41</span>
          <span class="ph-notch" />
          <span>▮▮▮</span>
        </div>
        <div class="ph-head">
          <MilkMark size={22} />
          <span>我的</span>
          <Icon name="user" size={16} />
        </div>
        <div class="ph-me">
          <span class="ph-avatar">
            <MilkMark size={30} belly />
          </span>
          <span>
            <b>奶蛙</b>
            <i>扫码登录后显示你的歌单</i>
          </span>
        </div>
        <div class="ph-list">
          <For each={['我喜欢的音乐', '睡莲池边', '星夜散步', '本地与下载']}>
            {(t) => (
              <div class="ph-row">
                <Icon name="music" size={15} />
                <span>{t}</span>
                <Icon name="arrow" size={13} />
              </div>
            )}
          </For>
        </div>
        <div class="ph-tabs">
          <span>
            <Icon name="home" size={15} />发现
          </span>
          <span>
            <Icon name="radio" size={15} />播客
          </span>
          <span class="on">
            <Icon name="user" size={15} />我的
          </span>
        </div>
      </Phone>
    </div>
  )
}

function Phone(props: { label: string; children: import('solid-js').JSX.Element }) {
  return (
    <figure class="phone">
      <div class="phone-body">{props.children}</div>
      <figcaption>{props.label}</figcaption>
    </figure>
  )
}
