package app

import "time"

// islandPresence is independent of lyric line folding. Retargeting samples the
// current value, so rapid pause/resume reverses immediately, without callbacks.
type islandPresence struct {
	initialized bool
	shown       bool
	from, to    float32
	at          time.Time
	duration    time.Duration
}

func (v *islandPresence) value(now time.Time) (float32, bool) {
	if v.duration <= 0 || now.Sub(v.at) >= v.duration {
		return v.to, false
	}
	u := max(float32(0), float32(now.Sub(v.at))/float32(v.duration))
	e := u * u * (3 - 2*u)
	return v.from + (v.to-v.from)*e, true
}
func (v *islandPresence) update(shown bool, now time.Time) (float32, bool) {
	if !v.initialized {
		v.initialized, v.shown = true, shown
		if shown {
			v.to = 1
		}
		return v.to, false
	}
	if shown != v.shown {
		v.from, _ = v.value(now)
		v.shown, v.at = shown, now
		v.to, v.duration = 0, 220*time.Millisecond
		if shown {
			v.to, v.duration = 1, 300*time.Millisecond
		}
	}
	return v.value(now)
}
