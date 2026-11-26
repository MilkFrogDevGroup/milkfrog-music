import { createSignal } from 'solid-js'

// The song the window in the hero plays. It is a demo of the interface, so
// the page carries no audio: pressing play moves the progress bar, turns
// the record and lights the lyrics, which is what the window is showing.
export const track = {
  title: '睡莲',
  artist: 'MilkFrog Ensemble',
  album: '奶蛙博物馆',
  duration: 214,
}

const [playing, setPlaying] = createSignal(false)
const [position, setPosition] = createSignal(62)
const [liked, setLiked] = createSignal(false)
export { playing, position, liked, setLiked }

let frame = 0
let last = 0

// The clock runs only while playing, and stops when the tab is hidden, so
// an idle page asks for no frames.
function tick(now: number) {
  if (!playing()) return
  const dt = last ? (now - last) / 1000 : 0
  last = now
  setPosition((p) => (p + dt >= track.duration ? 0 : p + dt))
  frame = requestAnimationFrame(tick)
}

export function play() {
  if (playing()) return
  setPlaying(true)
  last = 0
  cancelAnimationFrame(frame)
  frame = requestAnimationFrame(tick)
}

export function pause() {
  setPlaying(false)
  cancelAnimationFrame(frame)
}

export function toggle() {
  playing() ? pause() : play()
}

export function seek(fraction: number) {
  setPosition(Math.max(0, Math.min(1, fraction)) * track.duration)
}

export function clock(seconds: number) {
  const s = Math.floor(seconds)
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
}
