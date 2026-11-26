import { Show } from 'solid-js'

// A cover: one of the museum paintings when there is artwork, a soft
// gradient around a hue when there isn't.
export function Cover(props: {
  hue?: number
  src?: string
  alt?: string
  size: number
  radius?: number
  label?: string
  class?: string
  round?: boolean
}) {
  return (
    <div
      class={`cover ${props.class ?? ''}`}
      style={{
        '--h': props.hue ?? 45,
        width: `${props.size}px`,
        height: `${props.size}px`,
        'border-radius': props.round ? '50%' : `${props.radius ?? 8}px`,
      }}
    >
      <Show when={props.src}>
        {(src) => <img src={src()} alt={props.alt ?? ''} loading="lazy" decoding="async" />}
      </Show>
      <Show when={props.label}>
        <span class="cover-label">{props.label}</span>
      </Show>
    </div>
  )
}
