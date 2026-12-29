package rendering

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Both geometry selectors share a primary frustum and, for diagonal
// scrolls, a second strip with the same normals and depth planes.
type casterFrusta struct {
	frustum    geometry.Frustum
	otherSides [4]matrix.Float
	twoStrips  bool
}

func (k *casterFrusta) shadowFrusta(m matrix.Mat4, update shadowUpdate) {
	*k = casterFrusta{frustum: shadowCasterFrustum(m, update)}
	if second := update.second(); second.w > 0 {
		k.twoStrips = true
		other := shadowCasterFrustum(m, second)
		for i := range k.otherSides {
			k.otherSides[i] = other.Planes[i].Dot
		}
	}
}

func (k *casterFrusta) otherFrustum() geometry.Frustum {
	f := k.frustum
	for i, dot := range k.otherSides {
		f.Planes[i].Dot = dot
	}
	return f
}

// Both GPU selectors use AABB support points against these planes. Move the
// sides of the orthographic light volume inward to the exposed strip, leaving
// two guard texels for rounding at boundaries. Depth and LOD scale retain the
// full cascade's values, including the region upstream of visible receivers.
func shadowCasterFrustum(m matrix.Mat4, update shadowUpdate) geometry.Frustum {
	var f geometry.Frustum
	f.ExtractPlanes(m)
	if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
		return f
	}
	// Keep an extra cascade depth upstream for depth-clamped shaders
	// and card overhang. For shaders with known clipping rules,
	// limitShadowDepth tightens this plane.
	f.Planes[4].Dot++
	if update.w <= 0 || update.h <= 0 || update.x < 0 || update.y < 0 ||
		update.w > lightDepthMapWidth-update.x || update.h > lightDepthMapHeight-update.y {
		return f
	}
	// Clip coordinates already account for Vulkan's Y convention. The
	// viewport has positive height, so framebuffer Y increases with clip Y.
	const guard = 2
	const sx, sy = 2.0 / lightDepthMapWidth, 2.0 / lightDepthMapHeight
	f.Planes[0].Dot -= sx * matrix.Float(max(0, update.x-guard))
	f.Planes[1].Dot -= sx * matrix.Float(max(0, lightDepthMapWidth-update.x-update.w-guard))
	f.Planes[2].Dot -= sy * matrix.Float(max(0, update.y-guard))
	f.Planes[3].Dot -= sy * matrix.Float(max(0, lightDepthMapHeight-update.y-update.h-guard))
	return f
}

// The compacted stream has one indirect command and a coherent count per
// chunk. Track only fresh GPU dispatches, not draws reusing earlier streams.
type shadowCasterFrame struct {
	frame      uint64
	dispatches []shadowCasterDispatch
}

type shadowCasterDispatch struct {
	view   *RenderView
	stream *staticInstanceFrame
	strip  bool
}

type shadowCasterCounts struct {
	frame                         uint64
	stripCandidates, stripVisible int
	fullCandidates, fullVisible   int
}

func (s *shadowCasterFrame) track(view *RenderView, stream *staticInstanceFrame, strip bool) {
	s.dispatches = append(s.dispatches, shadowCasterDispatch{view, stream, strip})
}

// The slot fence has completed. Read prior counts before PrepareDetail clears
// the command or ensureFrame replaces the upload buffer. Skip retired groups.
func (s *shadowCasterFrame) begin(next uint64, submitted bool) uint64 {
	var completed uint64
	if submitted {
		completed = s.frame
		for _, d := range s.dispatches {
			b := &d.stream.batch
			if d.view == nil || b.Words == nil {
				continue
			}
			c := &d.view.geometry.casters
			if c.frame != completed {
				*c = shadowCasterCounts{frame: completed}
			}
			n := int(b.PlacementCount())
			visible := int(b.Words[b.CommandOffset(0)+1])
			if d.strip {
				c.stripCandidates += n
				c.stripVisible += visible
			} else {
				c.fullCandidates += n
				c.fullVisible += visible
			}
		}
	}
	clear(s.dispatches)
	s.dispatches = s.dispatches[:0]
	s.frame = next
	return completed
}

func (g *GPUDevice) collectShadowFeedback(view *RenderView, stats *GeometryStats) {
	stats.ShadowFrame = g.geometry.frame
	stats.ShadowFeedbackFrame = g.static.feedbackFrame
	if view != nil && g.static.feedbackFrame != 0 {
		c := &view.geometry.casters
		if c.frame == g.static.feedbackFrame {
			stats.ShadowStripCandidates, stats.ShadowStripVisible = c.stripCandidates, c.stripVisible
			stats.ShadowFullCandidates, stats.ShadowFullVisible = c.fullCandidates, c.fullVisible
		}
	}
}
