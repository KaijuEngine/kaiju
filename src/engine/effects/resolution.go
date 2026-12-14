package effects

import (
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

const (
	VFXFull     = rendering.VFXFull
	VFXHalf     = rendering.VFXHalf
	VFXQuarter  = rendering.VFXQuarter
	VFXAdaptive = rendering.VFXAdaptive
)

func weightedVFXMaterial(base *rendering.Material, p *vfx.Plan, i int, budget Budget, id string) string {
	if budget.Resolution == VFXFull || !p.CanReduceResolution(i) || !base.RenderPass().SupportsVFXReduction() {
		return id
	}
	return assets.MaterialDefinitionVFXReduced
}
