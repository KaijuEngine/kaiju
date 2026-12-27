package rendering

import (
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
)

// A full raster populates the receiver footprint through this normalized
// light-space depth. A zero limit means the complete depth interval.
type shadowDepthVolume struct {
	end matrix.Float
}

// PCF subtracts a positive bias before comparing. Include two D16 levels
// plus transform roundoff, then round out to a stable depth interval.
func (s *shadowReceiverSlice) requiredDepth(m matrix.Mat4) matrix.Float {
	lo, hi := s.span(2)
	if !(lo < hi && hi > 0 && hi <= matrix.FloatMax) {
		return 0
	}
	guard := 2.0/65535 + .00001*(1+matrix.Abs(m[14]))
	return matrix.Ceil(min(1, hi+guard)*32) / 32
}

func (s *shadowReceiverSlice) volume(m matrix.Mat4, discontinuity bool) shadowDepthVolume {
	d := s.requiredDepth(m)
	if d == 0 {
		return shadowDepthVolume{}
	}
	// A guard band amortizes small changes of the receiver envelope.
	if discontinuity {
		return shadowDepthVolume{d}
	}
	return shadowDepthVolume{min(1, d+2.0/32)}
}

func (v shadowDepthVolume) covers(s *shadowReceiverSlice, m matrix.Mat4) bool {
	if v.end == 0 || v.end == 1 {
		return true
	}
	d := s.requiredDepth(m)
	return d > 0 && d <= v.end
}

func (v shadowDepthVolume) clip(k *casterFrusta, m matrix.Mat4, pad matrix.Float) {
	k.limitShadowDepth(m, v.end, pad)
}

// Standard directional shadows clip geometry to Vulkan's 0 <= z <= w
// range. Custom pipelines may clamp vertices or change fragment depth.
func (s *Shader) clipsShadowDepth() bool {
	if s == nil || s.pipelineInfo == nil {
		return false
	}
	d, p := &s.data, s.pipelineInfo
	return ((d.modules != nil && d.modules.rigidShadow) ||
		(d.Vertex == "depth.vert.spv" && d.Fragment == "depth.frag.spv") ||
		(d.Vertex == "depth_masked.vert.spv" && d.Fragment == "depth_masked.frag.spv")) &&
		d.Geometry == "" && d.TessellationControl == "" && d.TessellationEvaluation == "" &&
		!p.Rasterization.DepthClampEnable && !p.Rasterization.DepthBiasEnable &&
		p.DepthStencil.DepthTestEnable && p.DepthStencil.DepthWriteEnable &&
		p.DepthStencil.DepthCompareOp == gpu_enums.CompareOpLess && !p.DepthStencil.StencilTestEnable
}

// The cascade depth matrix and PCF comparisons stay unchanged. Exclude
// only boxes entirely before Vulkan's clipping plane or behind the last
// possible receiver. Widen both cuts for card overhang and roundoff.
func (k *casterFrusta) limitShadowDepth(m matrix.Mat4, limit, pad matrix.Float) {
	if !(limit > 0 && limit <= 1) {
		return
	}
	near, far := &k.frustum.Planes[4], &k.frustum.Planes[5]
	n := near.Normal.Abs()
	margin := pad*(n[0]+n[1]+n[2]) + .00001*(1+matrix.Abs(m[14]))
	near.Dot = min(near.Dot, m[14]+margin)
	far.Dot = min(far.Dot, limit-m[14]+margin)
}
