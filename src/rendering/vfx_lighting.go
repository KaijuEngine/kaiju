package rendering

import "kaijuengine.com/matrix"

// VFXLighting shares the density controller's priorities and floor but affects
// shading only. The variants never change after registration, so a captured
// frame can safely outlive a change of budget or a returned pool lease.
type VFXLighting struct {
	budget   VFXDensity
	percent  int
	variants [3]VFXSurface
}

func (s *VFXSurface) lit() bool {
	return s != nil && s.Optics[0] != 0 && s.Controls[3] == 0
}

// NewVFXLighting returns nil for layers that never adapt their lighting.
func NewVFXLighting(surface *VFXSurface, budget VFXDensity) *VFXLighting {
	if !surface.lit() || budget.Priority == "critical" {
		return nil
	}
	l := &VFXLighting{budget: budget, percent: 100}
	for i := range l.variants {
		// vfx_cinematic.glsl keeps the model in the low two bits.
		l.variants[i] = *surface
		l.variants[i].Optics[0] += matrix.Float((3 - i) * 4)
	}
	return l
}

// SetPercent applies the latest pool request before the next capture.
func (l *VFXLighting) SetPercent(request int) {
	l.percent = min(100, l.budget.Percent(request))
}

// LightingPercent returns the tier before per-view coverage, or zero for
// unlit and debug passes. Round up to preserve the artist's minimum.
func (b *SpriteBatch) LightingPercent() int {
	if !b.Surface.lit() {
		return 0
	}
	if b.Lighting == nil || b.Lighting.percent == 0 {
		return 100
	}
	return (b.Lighting.percent + 24) / 25 * 25
}

func (d *DrawInstanceGroup) captureLighting(state *DrawInstanceViewState, camera any) {
	l := d.spriteLighting
	state.litSurface = nil
	if l == nil || l.percent == 0 || state.visibleCount == 0 {
		return
	}
	percent := l.percent
	if proj := l.budget.projection(camera); proj.scaleSquared > 0 {
		if area := proj.estimatedArea(state); area > l.budget.TargetCoverage {
			percent = min(percent, l.budget.Percent(int(100*(l.budget.TargetCoverage/area))))
		}
	}
	if percent <= 75 {
		state.litSurface = &l.variants[(percent-1)/25]
	}
}
