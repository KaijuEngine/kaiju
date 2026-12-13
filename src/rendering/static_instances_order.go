package rendering

import (
	"cmp"
	"slices"

	"kaijuengine.com/matrix"
)

// The field may stretch over the entire scene. Estimate its nearest visible
// placement using only samples in the active radial LOD band and frustum.
// Retain the result per view so stationary cameras skip projection work.
type maskedFieldDepth struct {
	projection geometryProjection
	depth      matrix.Float
}

func (d *maskedFieldDepth) update(src *StaticInstances, p geometryProjection) {
	if d.projection == p {
		return
	}
	d.projection = p
	d.depth = matrix.FloatMax
	for i := range src.depthSamples {
		box := &src.depthSamples[i]
		delta := box.Center.Subtract(p.eye)
		d2 := delta.LengthSquared()
		r2 := box.Extent.LengthSquared() * p.pixelScale * p.pixelScale
		if r2 < src.minPixels*src.minPixels*d2 ||
			(src.maxPixels != 0 && r2 >= src.maxPixels*src.maxPixels*d2) {
			continue
		}
		z := max(p.near, delta.Dot(p.forward))
		if z < d.depth && box.IntersectsFrustum(p.frustum) {
			d.depth = z
		}
	}
}

type maskedFieldKey struct {
	index   int
	depth   matrix.Float
	ordered bool
}

func (g *DrawInstanceGroup) maskedFieldDepth(view *RenderView) *maskedFieldDepth {
	if g.static == nil || len(g.static.depthSamples) == 0 || g.shadowCaster ||
		g.EffectiveLayer() != RenderLayerWorld || g.Mesh == nil || g.Mesh.dynamic {
		return nil
	}
	if state := g.viewStates[view]; state != nil && state.static != nil {
		return state.static.order
	}
	return nil
}

// Sort an index permutation only. Never mutate scene groups, move across
// explicit sort priorities or unmarked draws, or cross the current Hi-Z split.
// Ties and fields with no matching sample retain their original relative order.
func (c *staticInstanceCompute) maskedOrder(groups []DrawInstanceGroup, capacity int, view *RenderView) []maskedFieldKey {
	// Reserve the whole shader's group count, even when drawing a smaller
	// split phase. Adaptive Hi-Z can later switch back to an unsplit pass.
	c.order = slices.Grow(c.order[:0], capacity)[:len(groups)]
	for i := range groups {
		c.order[i] = maskedFieldKey{index: i}
		if d := groups[i].maskedFieldDepth(view); d != nil {
			c.order[i].depth, c.order[i].ordered = d.depth, true
		}
	}
	for start := 0; start < len(groups); {
		end := start + 1
		for end < len(groups) && c.order[start].ordered && c.order[end].ordered && groups[end].sort == groups[start].sort {
			end++
		}
		if end == start+1 {
			c.order[start].ordered = false
		} else {
			slices.SortFunc(c.order[start:end], func(a, b maskedFieldKey) int {
				if byDepth := cmp.Compare(a.depth, b.depth); byDepth != 0 {
					return byDepth
				}
				return cmp.Compare(a.index, b.index)
			})
		}
		start = end
	}
	return c.order
}
