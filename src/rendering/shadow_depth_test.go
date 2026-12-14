package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
)

func TestShadowDepthRepair(t *testing.T) {
	s, pass, e := shadowLODFixture(t, 0, 0)
	s.mesh.bounds = s.bounds
	s.IncludePages(0, 96, true)
	shader := &Shader{pipelineInfo: &ShaderPipelineDataCompiled{}}
	shader.data.Vertex, shader.data.Fragment = "depth.vert.spv", "depth.frag.spv"
	shader.pipelineInfo.DepthStencil = ShaderPipelineDepthStencilCompiled{DepthTestEnable: true, DepthWriteEnable: true, DepthCompareOp: gpu_enums.CompareOpLess}
	pass.draws[0].instanceGroups[0].MaterialInstance = &Material{Shader: shader}
	full := shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight}
	e.coverage = full
	var r shadowResidency
	for _, tc := range []struct {
		before, after matrix.Float
		dirty         bool
	}{
		{.75, .4, true}, // same caster at a different D16 value
		{-.1, .1, true}, // entering through Vulkan's near plane
		{.9, 1.1, true}, // leaving through the far plane
		{1.2, 1.1, false},
		{-.2, -.1, false},
	} {
		e.key.matrix[14] = tc.before
		next := e.key
		next.matrix[14] = tc.after
		next.projection.eye[0] += 4
		check := func() {
			a, ok := e.depthRepair(next, 11, pass, full, &r)
			if !ok || (a.w > 0) != tc.dirty {
				t.Fatalf("%+v: area %+v accepted %v", tc, a, ok)
			}
			if !tc.dirty {
				return
			}
			for _, i := range []uint32{0, 95} {
				_, b := shadowBoundsUpdate(next.matrix, s.shadowPlacementBounds(i))
				if a.x > b.x || a.x+a.w < b.x+b.w || a.y > b.y || a.y+a.h < b.y+b.h {
					t.Fatalf("missed %+v in %+v", b, a)
				}
			}
		}
		if testing.AllocsPerRun(100, check) != 0 {
			t.Fatal("allocated on a depth change")
		}
	}
	next := e.key
	next.matrix[14] = .4
	next.matrix[12] += 2.0 * shadowPageSize / lightDepthMapWidth
	if a, ok := e.depthRepair(next, 11, pass, full, &r); !ok || a.dx != shadowPageSize || a.x != 0 || a.h != lightDepthMapHeight {
		t.Fatalf("lost scroll edge %+v", a)
	}
	for i := range 8 {
		k, prev, res := next, e, r
		switch i {
		case 0:
			k.matrix[13] += 2.0 * shadowPageSize / lightDepthMapHeight
		case 1:
			k.matrix[0] *= 2
		case 2:
			prev.frame--
		case 3:
			res.uploaded = true
		case 4:
			prev.fullCut = false
		case 5:
			k.revision++
		case 6:
			prev.coverage.w /= 2
		case 7:
			shader.pipelineInfo.Rasterization.DepthClampEnable = true
		}
		if _, ok := prev.depthRepair(k, 11, pass, full, &res); ok {
			t.Fatalf("accepted unsafe transition %d", i)
		}
	}
}
