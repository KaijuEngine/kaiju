package meshgi

import "unsafe"

// Material response to a unit source. Apply the lamp spectrum after
// unpacking to avoid quantization changing the response to RGB edits.
// A misplaced corner in an adjacent room loses real signal when masked.
// Contract the source cell until the whole stencil is connected.
type sharedBasis struct {
	tier  *sharedTier
	power vec
	level int
}

func newSharedBasis(w *Scene, s Screen, n int) sharedWorld {
	return &sharedBasis{tier: newSharedTier(w, s, n).(*sharedTier)}
}
func (b *sharedBasis) Stats() sharedStats {
	st := b.tier.Stats()
	st.Bytes += int(unsafe.Sizeof(*b))
	st.Checks += 8 * b.level
	return st
}
func (b *sharedBasis) Relight(l Light) {
	b.power = l.Power
	l.Power = vec{1, 1, 1}
	b.tier.scale = 8
	for b.level = 0; ; b.level++ {
		b.tier.Relight(l)
		var weight scalar
		for _, a := range b.tier.weights {
			weight += a
		}
		if weight >= .999999 || b.level == 10 {
			return
		}
		b.tier.scale *= 2
	}
}
func (b *sharedBasis) Query(h Hit) vec { v, _ := b.QueryCost(h); return v }
func (b *sharedBasis) QueryCost(h Hit) (vec, int) {
	v, n := b.tier.QueryCost(h)
	return v.Multiply(b.power), n
}
