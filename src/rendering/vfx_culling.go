package rendering

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/vfx"
)

// Rebuild once per capture so size overrides take effect immediately. A
// batched layer shares the same curve, spawn radius and spread on every lease.
type vfxCullBounds struct {
	ready  bool
	radius matrix.Float
	spread matrix.Vec3
}

// Skip the entire dispatch only when every surviving cohort is outside.
// This never changes the birth ring. Re-entering a view can reconstruct
// analytical particles directly, including births during the render gap.
func (b *vfxCullBounds) outside(s *vfx.GPUStream, planes []geometry.Plane) bool {
	p := s.Plan
	if len(planes) == 0 || !p.Analytical || p.RibbonSegments != 0 || p.Event {
		return false
	}
	if !b.ready {
		// Variable lifetimes can sample many different styles within one
		// birth tick. Bound every orientation with the largest half-diagonal.
		var diagonal2 matrix.Float
		for i := range p.Curve {
			c := &p.Curve[i]
			diagonal2 = max(diagonal2, c.Width*c.Width+c.Height*c.Height)
		}
		b.radius = p.Radius + .5*matrix.Sqrt(diagonal2)
		b.spread = p.Spread.Abs()
		b.ready = true
	}
	older, newer := s.History()
	if len(older) == 0 {
		return false
	}
	// Match the analytical branch of vfx_simulation.glsl. Empty ticks still
	// advance the clock. Check newest first for a cheap in-view early exit.
	if len(newer) == 0 {
		newer, older = older, nil
	}
	acceleration := newer[len(newer)-1].Acceleration
	age := 0
	for _, ticks := range [2][]vfx.GPUTick{newer, older} {
		for i := len(ticks) - 1; i >= 0; i-- {
			tick := &ticks[i]
			t := matrix.Float(age) * vfx.Tick
			age++
			// A device-scheduled source only uploads transforms and forces.
			// Conservatively include every tick in that case.
			if tick.Count == 0 && len(p.Schedule) == 0 {
				continue
			}
			// Leave room for fused GPU arithmetic, including cancellation
			// between a large origin and the ballistic displacement.
			const guard = 4e-6
			var center, extent matrix.Vec3
			for k := range 3 {
				dv := acceleration[k] * (.5 * t)
				center[k] = tick.Origin[k] + (p.Velocity[k]+dv)*t
				scale := matrix.Abs(tick.Origin[k]) + (matrix.Abs(p.Velocity[k])+matrix.Abs(dv))*t
				extent[k] = b.spread[k]*t + guard*scale
			}
			outside := false
			for j := range planes {
				plane := &planes[j]
				d := plane.Normal.Dot(center) + plane.Dot
				if d < 0 {
					r := b.radius + plane.Normal.Abs().Dot(extent)
					if d < -r-guard*(1+r+matrix.Abs(plane.Dot)) {
						outside = true
						break
					}
				}
			}
			if !outside {
				return false
			}
		}
	}
	return true
}
