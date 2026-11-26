import { Show } from 'solid-js'

// The frog's face, in the two shapes the app already uses for it: a yellow
// oval with two dots for the mark, and the clock-face body it sits in on
// every play control. Both come from demos/lyrics-focus/milk_theme.go.
export function MilkMark(props: { size?: number; class?: string; belly?: boolean }) {
  return (
    <svg
      class={props.class}
      width={props.size ?? 28}
      height={props.size ? (props.size * 84) / 124 : 19}
      viewBox="0 0 124 84"
      aria-hidden="true"
    >
      <ellipse cx="62" cy="42" rx="62" ry="42" fill="var(--mark)" />
      <circle cx="50" cy="42" r="4.5" fill="var(--mark-ink)" />
      <circle cx="74" cy="42" r="4.5" fill="var(--mark-ink)" />
      <Show when={props.belly}>
        <ellipse cx="62" cy="64" rx="26" ry="14" fill="var(--mark-belly)" />
      </Show>
    </svg>
  )
}

// The play button as the app draws it: the frog's body, its belly holding
// whatever glyph goes in it.
export function MilkShell(props: { size?: number; class?: string; children?: import('solid-js').JSX.Element }) {
  return (
    <span class={`shell ${props.class ?? ''}`} style={{ width: `${props.size ?? 48}px`, height: `${props.size ?? 48}px` }}>
      <svg viewBox="0 0 48 48" aria-hidden="true">
        <path
          d="M10 16C10 7 15 2 24 2s14 5 14 14c0 7 6 11 6 19 0 7-7 11-20 11S4 42 4 35c0-8 6-12 6-19Z"
          fill="var(--mark)"
          stroke="var(--mark-line)"
          stroke-width="1.2"
        />
        <circle cx="17" cy="14" r="2" fill="var(--mark-ink)" />
        <circle cx="31" cy="14" r="2" fill="var(--mark-ink)" />
        <path d="M23 19h2" stroke="var(--mark-ink)" stroke-linecap="round" />
        <ellipse cx="24" cy="32" rx="12" ry="11" fill="var(--mark-belly)" />
      </svg>
      <span class="shell-glyph">{props.children}</span>
    </span>
  )
}
