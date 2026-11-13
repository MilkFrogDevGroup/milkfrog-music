package island

import (
	"testing"
	"time"
)

// Resuming uses actual transport progress and reconstructs only active word waves, never suspended particles.
func TestResumeClearsSuspendedEffects(t *testing.T) {
	now := time.Unix(1000, 0)
	m := NewModel(now)
	m.SetLines(testLines(), 70*time.Second, true, now)
	m.Update(70100*time.Millisecond, true, false, now.Add(100*time.Millisecond))
	if len(m.trails) == 0 {
		t.Fatal("fixture did not emit particles")
	}
	m.Update(70100*time.Millisecond, false, false, now.Add(110*time.Millisecond))
	resumed := now.Add(5 * time.Second)
	m.Resume(71200*time.Millisecond, resumed)
	if !m.Playing || m.Index != 0 || m.Position(resumed) != 71200*time.Millisecond || len(m.trails) != 0 || m.particles != nil || m.transition {
		t.Fatal("resume replayed suspended animation")
	}
	start, ok := m.waves[wordID{0, 1}]
	if !ok || start != resumed.Add(-200*time.Millisecond) {
		t.Fatalf("active wave reconstructed at wrong progress: %v %v", start, ok)
	}
	if _, ok := m.waves[wordID{0, 0}]; ok {
		t.Fatal("completed word wave resurrected")
	}
	m.Update(71201*time.Millisecond, true, false, resumed.Add(time.Millisecond))
	if len(m.trails) > 1 {
		t.Fatal("first resumed frame caught up old particle emissions")
	}
	for _, particle := range m.trails {
		if particle.word != 1 || particle.born.Before(resumed) {
			t.Fatal("first resumed frame emitted suspended particles")
		}
	}
}
