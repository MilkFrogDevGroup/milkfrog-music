# AutoMix 开发计划（临时）

> 临时工作文档，三期做完后删掉。研究结论与社区对比见同目录外的说明页；这里只记要做什么、改哪里、怎么验收。

## 进度

- [x] T1 分析包：`internal/analysis`，BPM / 拍点 / 小节 / 乐句 / 调性 / 能量，加合成信号测试。
- [x] 设置项「智能过渡」（`settings.AutoMix`），已接到 `player.AutoMix`。
- [x] T7 后台预分析：播到一首时分析这一首和下一首，结果进 `PathCache/analysis/<id>.json`。
- [x] T8 双 deck 交叉：到乐句边界把下一首等功率混进来，`internal/player/mix.go`。
- [x] T9 低频换手：每首歌分低频/其余两条带，交叉时旧歌的低频在一小节内掉到 -10 dB（`internal/player/split.go`）。
- [x] T10 变速匹配：WSOLA 把旧歌拉到新歌的拍速上（`internal/player/stretch.go`），音高不变。
- [x] T11 和声：按 Camelot 距离决定交叉长度（`analysis.KeyGap`），差四度以上从 8 小节降到 4 小节。

## 目标与非目标

目标：队列连续播放时，在乐句边界做等功率交叉；第二期加变速匹配；第三期加低频换手与和声衔接。

非目标：

- 播客、节目、单曲循环不混音。
- 手动跳歌、拖动进度、切歌不混音。
- 不做分轨人声分离（Demucs 那类），成本太高。

## 现状（代码事实）

- `internal/player/player.go:150` `ended()` → `Next()` → `load()` → `stop()`：换歌是硬切。
- `internal/player/player.go:575` `stop()` 立刻 Pause，100ms 后 Close，没有交叉余地。
- `internal/player/fade.go:74` fader 是单 player 的余弦缓动，8ms tick，可直接复用曲线。
- `internal/player/stream.go` 已有自写 FFT、24 段频谱、`spectrum.at(frame)`。
- `internal/player/player.go:385` `OpenAudio()` 能开第二路解码（`openShared`），共用同一份 download。
- mygo 的 `audio` 包把多 voice 相加后硬削波到 ±1（`audio/mixer.go:365`），交叉必须留 headroom。
- `audio.SetSpeed` 是变调变速（像改唱片转速），不能用来 beatmatch。
- `netease.Track` 没有 bpm / key 字段，分析只能本地算。
- 缓存目录是 `PathCache/songs`，文件名 `<id>-<level>.mp3|.flac`，旁边一份 `.json`。

## 共用数据与接口（先定，三期都依赖）

```go
// internal/analysis
type Analysis struct {
	ID         int64     `json:"id"`
	BPM        float64   `json:"bpm"`
	Beat       float64   `json:"beat"`       // 第一拍相位，秒
	Confidence float64   `json:"confidence"` // 0..1，拍网格拟合的把握
	Downbeats  []float64 `json:"downbeats"`  // 小节线，秒
	Phrases    []float64 `json:"phrases"`    // 4 小节网格，秒
	Key        string    `json:"key"`        // "A minor"
	Camelot    int       `json:"camelot"`    // 1..12
	Energy     []float32 `json:"energy"`     // 每 0.5 秒一个值
	IntroEnd   float64   `json:"introEnd"`   // 满能量开始，秒
	OutroStart float64   `json:"outroStart"` // 尾奏开始，秒
	Loudness   float64   `json:"loudness"`   // LUFS 近似
}
```

存储：`PathCache/analysis/<id>.json`，按 `Track.ID` 命中，与歌曲缓存同级但独立目录。

分析入口：`analysis.Analyze(mono []float32, rate int) (Analysis, error)`，单声道、整首在内存里。
`Analyze` 会在 6 秒以下的歌上返回 `ErrShort`；`Version` 变了，旧的缓存结果作废重算。

Player 侧新增：

```go
// AutoMix 报告设置里是否开启过渡。
AutoMix func() bool
// Lookup 返回缓存的曲目分析，没有就 false。
Lookup func(id int64) (*analysis.Analysis, bool)
// Analyze 在后台分析一首，结果进缓存。
Analyze func(t netease.Track)
```

## 第一期：乐句对齐的等功率交叉（不变速）

### 任务

- [x] T1 `internal/analysis` 包骨架，合成信号夹具（已知 BPM 的点击轨、C 大调终止式）。
- [x] T2 onset：谱通量（自写 FFT），自相关 + 对数正态先验出 BPM，半/倍速折算到 70–180。
- [x] T3 拍网格：对拍点做最小二乘拟合 `t_i = offset + i*interval`，残差换成 `Confidence`。
- [x] T4 downbeat：4 个候选相位里取低频能量最大的一个，`Downbeats` 与 `Phrases` 由此生成。
- [x] T5 段落：能量包络（0.5s 一格）找 `IntroEnd` / `OutroStart`。
- [x] T6 调性：色度向量 + Krumhansl-Kessler 模板，映射到 Camelot。
- [x] T7 缓存 store：读写 `<id>.json`，版本不符就作废；后台预分析 `hear.go`：这一首走 `OpenAudio`，下一首走 `open`（顺带把它下进缓存）。
- [x] 设置项「智能过渡」：`settings.AutoMix` + `player.AutoMix`，默认关。
- [x] T8 player 双 deck：`out` 之外加 `leaving`，`mix.go` 的 plan / prepare / watch / start。
- T8 player 双 deck：`out` 之外加 `next *audio.Player`，加 `crossfade` 状态机（见下）。
- T9 设置项「歌曲过渡」：关闭 / 智能 / 交叉淡入（固定 12 秒），默认智能。

### 交叉曲线

等功率，不是线性：

```go
// level 从 0 到 1，返回 outgoing 与 incoming 的增益。
func equalPower(k float64) (out, in float64) {
	return math.Cos(k * math.Pi / 2), math.Sin(k * math.Pi / 2)
}
```

两路各乘 0.7 留 headroom，避免 `mixer.go:365` 的硬削波。

### 选点规则

- outgoing 的落点：`min(OutroStart, Duration) - 交叉长度`，再按 `Phrases` 向下取整到 4 小节边界。
- incoming 的落点：`max(IntroEnd, 第一小节)` 的第一个乐句边界，向前推交叉长度。
- 交叉长度：默认 8 小节（`8 * 4 * 60/BPM` 秒），置信度 <0.45 时缩到 4 小节，<0.2 退化。

### 退化

以下任一成立就走 12 秒普通淡入，不留状态：

- 任一首没有分析结果，或 `Confidence < 0.2`。
- 当前曲剩余时间不足交叉长度 + 2 秒。
- 循环模式是 `RepeatOne`，或当前曲是播客节目（`ProgramID != 0`）。

### 验收

- 合成 120 BPM 点击轨：BPM 误差 <1%，拍点误差 <20ms，downbeat 相位全对。
- 一首 4 分钟 320k MP3 分析 <3s（M 系列），不阻塞 UI 帧。
- 过渡从乐句边界开始，两首之间无爆音，输出峰值 <0 dBFS。
- 分析失败、缓存损坏、置信度低三种情况都退化成淡入，不崩。

### 测试（按 AGENTS.md，只测能坏的）

- BPM / 拍点 / downbeat 的解析（合成信号，不依赖真实曲目），已写。
- 过渡状态机：arm → blend → done，以及中途 Seek/Next 的行为。
- 退化路径：没分析、置信度低、剩余时间不足。
- 位置换算：过渡期间 `Position()` 仍指向当前曲。

不测：设置页文案、默认值、行的顺序。

## 第二期：变速匹配

WSOLA 包装成 `audio.Decoder`，只作用于 outgoing——它反正要结束，位置漂移无所谓，也就避开了「过渡后滑回 1.0」的接缝问题。

```go
// internal/player/stretch.go
type stretch struct {
	inner audio.Decoder // 被拉伸的那一路
	ratio float64       // >1 变快
	// 40ms 窗口，24ms hop，±8ms 相似度搜索
}
```

规则：

- `ratio = outgoingBPM / incomingBPM`，先做半/倍速折算，取离 1 最近的。
- `|ratio - 1| > 0.08` 直接退化成不变速的交叉。
- `SetPosition` 按 `input = output * ratio` 线性映射，seek 后清空重叠缓冲。

风险：WSOLA 在鼓点上会出现 double-hit（SoundTouch 的已知问题）。窗口取 40ms、hop 取 24ms，必要时加瞬态检测跳过拉伸。

验收：`ratio = 1.04` 时主观无明显金属声；对齐后连续 8 小节拍点误差 <30ms。

## 第三期：低频换手与和声

- [x] bass swap：2 极点低通 450 Hz 分频，一小节内交叉（`split.go`，见下文）。
- [x] Camelot 距离：`analysis.KeyGap`，同调或关系大小调 0、相邻 1、隔一格 2、差四度以上 4。
- [ ] 按调性挑下一首：**不做**，理由见下。
- [ ] `tanh` 软限幅替掉 headroom：**不做**，理由见下。

验收：交叉处低频能量不出现 +3dB 凸起（用频谱测，不靠耳朵）——T9 的 `TestSplitCut` 守住分频后的增益，换手本身没做频谱测量。

### 为什么不去挑"调性合得来的下一首"

要知道第 3、4 首的调性，就得把它们也听一遍——而"听"意味着整首下载（NetEase 没有 bpm/key 字段）。队列里挑一首得听四首，带宽翻几倍，还拖慢第一首。

更要紧的是：队列顺序是用户或电台给的，按调性重排等于替用户选歌。用户点了"下一首是这首"，不该被换掉。

所以和声这一环改成**不换歌，改交叉长度**：歌还是那首，只是调性差太远时少重叠一会儿。

### 为什么没做软限幅

mygo 的 `audio` 在最后把多路相加后硬削波到 ±1，而我们在两路各自解码之后、进 mixer 之前，够不到那一步。要软限幅只能把双 deck 合成一个自写 decoder——那是把刚稳住的路径整个重写一遍，为的是只在两首歌同时到峰时才出现的失真。

现在靠等功率曲线：两条曲线平方和恒为 1，功率不凸起；峰值越界只在两首歌恰好在同一采样到峰时发生。先记在这里。

## 已经落地的行为

- 开关打开后，换歌时会在后台分析当前这首与队列里的下一首；同一时刻只跑一个分析（`hearing` 互斥）。
- 当前这首从正在播放的流里读（`OpenAudio`，共用同一份下载，不额外占带宽）。
- 下一首用 `p.open` 打开，会把它下进缓存：过渡时要用，也顺带预热。VIP 歌会走解锁路径，和真播时一样。
- 每首最多听 12 分钟（`heardFor`），读完降到 11 kHz 再进内存，一首 4 分钟的歌约 10 MB。
- 分析失败、歌太短（<6 秒）、播客节目都不留结果。

## 置信度（踩过的坑）

第一版用「拍点拟合残差 × 自相关突出度」算置信度，合成点击轨能到 0.7，但**真实歌曲全是 0**：残差容差只有 6% 拍长（约 30ms），真鼓点抖动比这大；再乘一个 0.2~0.5 的突出度，直接归零。

现在改成「落在拍网格上的 onset 能量占比，减去随机落点该有的占比」，再乘上……不乘了。另外发现 1% 的周期误差在 3 分钟的歌里会漂 1 个多拍，所以加了以 onGrid 为目标的周期搜索（±3% 粗搜 + ±0.3% 精搜），最后用最小二乘拟合斜率。

拿本机缓存的 11 首歌标定：置信度落在 0.14–0.38，阈值定 0.12（低于不混），0.25 以上才用 8 小节。

### 第二个坑：三连音把拍速带跑

用户报的《鼻炎咽炎》置信度 0.071，照样不混。拿它扫了一遍全速度区间：**168 BPM 的 onGrid 是 0.484**，而选中的 112 只有 0.067——112 正好是 168 的 2/3，Trap 的三连音 hi-hat 让它自相关更强。原来直接取「自相关峰值 × 速度先验」，先验把 120 附近的 112 顶了上来，而 168 被压掉了；后面的周期搜索只在 ±3% 里找，永远回不到 168。

现在不再信单个峰值：取自相关的所有局部极大值（前 8 个），每个再乘 1 / 2 / 0.5 / 1.5 / 2/3 展开（三连音、半速、附点都覆盖），折叠进 70–180，逐个做周期搜索 + 拟合，**谁让最多 onset 落在格上就用谁**；速度先验只留 `^0.25` 当平手时的倾向。

那首歌现在是 168.01 / 0.495。`Version` 升到 3，旧的 `bpm: 0` 和 112 的结果都作废重算。回归测试 `TestTripletHats`：168 的四四拍 + 三连音 hi-hat，必须听成 168 而不是 84 或 112。

## 混音怎么走

1. `HearAhead` 把当前这首和下一首分析完，结果进缓存。
2. `armMix` 用两份分析算计划：交叉长度 8 小节，置信度低降 4 小节，速度差超过 5% 再降到 2 小节，调性差四度以上降到 4 小节。
3. 起点取 `min(尾奏开始, 总长 - 交叉长度)` 之前最近的乐句；下一首从 `max(0, 前奏结束 - 交叉长度)` 之前的乐句进来。
4. `prepare` 预开下一首（走 `p.open`：缓存里有就用，没有就下），seek 到入口，音量 0 待播。
5. `watchMix` 每 200 ms 看一次位置，`startMix` 把旧 deck 交给 `fadeOutSong`（余弦），新 deck 用正弦淡入，两条曲线平方和恒为 1；同一刻旧 deck 的低频在一小节内压到 -10 dB（`split.cut`），并把它的速度在 300 ms 内滑到新歌的拍速（`stretch.to`），于是整个交叉期间两边的拍子是对齐的。
6. 旧 deck 播完自己的尾奏后关掉；`p.track`、进度条、系统 Now Playing 在交叉开始时就切到新歌。

### 日志（`NM_MIX=1`）

| 行 | 意思 |
| --- | --- |
| `heard <id>: 168 bpm, sure 0.49, 28 phrases, intro 41.5s, outro 2m40s of 2m40s` | 分析成功，这就是全部结果 |
| `could not open <id> to hear it: …` | 下载/解锁失败，下一首永远听不到 |
| `could not read <id> to hear it: …` | 下到一半断了（或超过 2 分钟被判超时） |
| `could not hear <id>: …` / `could not keep what <id> is: …` | 分析失败 / 写缓存失败 |
| `planned into <id> at 2m3s over 11.6s, it comes in at 0s` | 计划成立，开始倒计时 |
| `crossing into <id> at … over …, it comes in at …` | 交叉真的开始了 |
| `<id> is still coming in` | 下一首正在为分析而下载，等它 |
| `the next song was not heard yet` | 下一首还没听过，且没有在听 |
| `the beats are too unsure to mix on` | 置信度低于 0.12 |
| `the phrase to begin on has passed: 3m10s in, phrase at 3m5s, 4m20s long` | 打点太晚，尾奏那个乐句已经过去 |
| `no room left to cross over 2.1s late` | 迟到太多，歌里放不下这段交叉 |
| `2.1s late, crossing over anyway` | 主线程忙，迟到了但照样混 |
| `plan kept into <id> at 2m24s, 30s in` | 倒带/拖动后计划还在（位置是当时的播放点） |
| `<id> is not ready, opening it again` | 到点了但下一首没开出来，重开一次（最多 3 次） |
| `<id> did not begin to come in within 30s` | 服务器 30 秒没吐字节，放弃这一首 |
| `could not open <id> for the mix: …` | 为交叉开下一首失败 |
| `<id> has been coming in for 30s: letting it go` | 开了 30 秒还没开出来，放弃这次打开 |
| `<id> is the next song now, not the one opened` | 队列变了，按新的下一首重新计划 |
| `waiting to cross into <id>: still being heard, 2m10s in` | 每 5 秒一次：还没准备好，原因是正在分析 / 正在开 / 还没开 |
| `<id> is not ready, opening it again` | 到点前重开下一首（最多 6 次；等了 10 秒后不再让路给分析） |
| `the keys are 4 apart, C major into F# major: crossing over 8s rather than 16s` | 调性差四度以上，交叉缩短 |
| `the queue has no song after this one now` | 队列缩了，计划作废 |

`NM_MIX` 不打时这些都静默。

### 为什么是每 200 ms 看一眼，而不是睡到点

第一版是 `mixWait` 算出 `when - Position` 睡过去，醒一次就开始。只要那一次判断有任何偏差（位置、队列、deck 是否开好），就再没有第二次机会——而且是静默的，日志里什么都不留。

现在 `watchMix` 是个 200 ms 的 ticker，每次醒来都把完整状态重看一遍：计划还在不在、下一首是不是还是那一首、deck 开好没有、到点没有。哪一步没准备好就在那一步等，下一 tick 继续。迟到 200 ms 在乐句（5–11 秒）尺度上听不出来。

配套的 `mixAlive`：以前只要 `mixStop != nil` 就认为"还有人在等"，但 goroutine 可能已经退出（gen 变了、disarm 的 post 被吞），于是 `armMix` 一直走"计划没变、不管"的早退分支，再没人看这个计划。现在只有 `mixAlive` 为真才算在等，否则重新 arm。

### 低频换手（T9）

`split` 是套在解码器外面的一层：一路 2 极点低通（拐点 450 Hz）分出低频，`其余 = 原信号 - 低频`，两者相加恒等于原信号，所以不混音时逐位不变。

拐点不能低：两条带是"原信号减去低频"，拐点太低时低频带在底鼓那里有相位滞后，减回去只能压掉几个 dB。450 Hz 时 55 Hz 的底鼓掉到 0.33（约 -10 dB），4 kHz 的军鼓几乎不动（0.99）。

换手长度 = 旧歌的一小节（`min(4 * 周期, 交叉长度/2)`，至少 0.8 秒），所以快歌也在一小节内换完。

### 变速匹配（T10）

`stretch` 是套在 `split` 里面的一层：分段（2048 帧，约 45 ms）重叠相加，段与段之间留 `hop = 1024`，取段的间隔是 `hop / ratio`。

每段取之前，在 ±5 ms 里搜一个和上一段尾巴最相关的落点，不然接缝处相位对不上，有音高的东西会"发飘"。搜索只挪这一段，**不挪时间轴**——第一版把搜索偏移累加进了下一段的起点，结果搜索每次都把差值补回去，5% 的拉伸被完全抵消（真歌实测：拉 1.05 之后还是 168 BPM、时长不变）。时间轴锚定之后：

```
ratio 1.00 → 168.01 bpm, conf 0.496, 160.1s
ratio 1.05 → 160.01 bpm, conf 0.491, 168.1s
ratio 0.95 → 176.85 bpm, conf 0.516, 152.1s
```

置信度几乎不变，说明拍点结构没被拉坏。音高用 FFT 峰值验过（440 Hz 拉 1.06 还是 440）。

换速只作用于**旧歌**（要走的那个），新歌按原速进来：`ratio = 新歌周期 / 旧歌周期`，先按半速/倍速折叠到 0.75–1.5，超过 8% 就不拉（听得出被拖），改用短交叉。换速用 300 ms 滑过去，不是一步跳。

### 和声（T11）

`analysis.KeyGap` 把 Camelot 距离算成 0 往上：同一个号（含 8A / 8B 这种关系大小调）是 0，同调式相邻是 1，跨调式相邻是 2，往后依次加；绕到 12 之外按环上另一侧算。`Keyness < 0.3` 或者根本没有 Camelot 的一律当 1——听不清调性的歌不该因为"听不清"被惩罚。

只有 `gap >= 4`（差四度以上）才动交叉长度：8 小节降到 4 小节。不降得更狠，是因为短过 4 小节就接近硬切，而"混了没有"和"混得好不好"是两件事，不能为了后者牺牲前者。

本机 30 首缓存的分析两两配对（435 对）：距离 0 占 26%，1 占 9%，2 占 13%，3 占 8%，4 以上占 45%。也就是说随机配对里将近一半会缩到 4 小节——这是随机选歌的代价，不是阈值定得太严。

### 第三个坑：只认"更高级别"的缓存

日志 `3312623223 is not in the cache yet` 一直刷，但歌其实已经下好了——缓存里是 `3312623223-standard.mp3`，而 `prepare` 按设置要 `exhigh`。`Cache.lookup` 只往**更高级别**找（播放时不该降级，这本身没错），于是"服务器只有 standard"的歌永远算没缓存。

两处修：

- `p.open` 在缓存里找不到请求级别时，先用 `songURL` 问服务器这首歌到底有什么级别，再按**那个级别**查一次缓存。命中就用，不再重复下载同一个文件（以前这种歌每次播放都会重下一遍）。
- `prepare` 不再拿缓存当门槛：直接走 `p.open`，缓存有就用、没有就下；只有"正在为分析而下载同一首"时才让路（新字段 `fetching`，在 `hearNext` 里同步置位），避免同一首下两遍。

`TestOpenKeepsItsOwnLevel` 和 `TestPrepareFetches` 各守一条。

## 状态机与互斥

```
idle ──arm──> armed ──到点──> blending ──结束──> idle
  ^             |                |
  └──取消───────┴────────────────┘
```

过渡期间这些方法的行为要定死，逐条写测试：

| 方法 | blending 时的行为 |
| Seek | 先取消过渡（outgoing 停），再照常 seek 当前曲 |
| Next / Prev / Jump | 取消过渡，直接切 |
| TogglePlay | 暂停时两路一起淡出，继续时一起淡入 |
| EndRadio | 取消过渡，保留当前曲 |
| Restore | 恢复时状态一律回 idle |
| RepeatOne | 不进 armed |

## 整体验收

- `go test ./internal/...` 全绿，新 UI 测试跑 `-count=5`。
- 手测 5 组：同 BPM 电子、BPM 差 4%、BPM 差 20%（应退化）、无人声纯音乐、播客。
- 和声：调性相近的一对与差四度以上的一对，日志里要出现 / 不出现 `the keys are … apart`，交叉长度 16s / 8s。
- 冷启动首次播放不因分析卡顿；第二次播放同一首直接命中缓存。

## 暂不做

- 分轨与人声检测。
- 云端分析结果复用（NetEase 没有 bpm/key 字段）。
- 手动 beatmatch UI（双 deck 可视化）。
