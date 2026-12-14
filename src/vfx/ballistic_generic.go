//go:build !amd64 || F64 || purego

package vfx

func (sim *simulation) ballistic(life []lifetime, sprites []Sprite) int {
	return sim.updateScalar(life, sprites)
}
