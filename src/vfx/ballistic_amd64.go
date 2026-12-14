//go:build !F64 && !purego

package vfx

//go:noescape
func ballisticSSE2(sprites *Sprite, life *lifetime, n int, curve *[samples]sample, sim *simulation, now uint32) int

func (sim *simulation) ballistic(life []lifetime, sprites []Sprite) int {
	return ballisticSSE2(&sprites[0], &life[0], len(life), &sim.layer.curve, sim, uint32(sim.stream.tickIndex))
}
