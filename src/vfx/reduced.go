package vfx

// CanReduceResolution restricts low resolution shading to soft billboards.
// Keep geometry, thin streaks, trails and sharp procedural shapes crisp.
func (p *Plan) CanReduceResolution(i int) bool {
	switch int(p.layers[i].shape) & 15 {
	case smokeShape, glowShape, flameShape, spriteShape:
		return !p.layers[i].additive
	}
	return false
}
