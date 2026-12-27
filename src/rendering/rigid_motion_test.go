package rendering

import (
	"testing"

	"kaijuengine.com/rendering/gpu_enums"
)

func rigidGroup() DrawInstanceGroup {
	mesh := NewMesh("motion", testVerts(), []uint32{0, 1, 2})
	group := NewDrawInstanceGroup(mesh, int(ShaderBaseDataSize)+16, nil)
	group.MaterialInstance = &Material{Shader: NewShader(ShaderDataCompiled{
		Vertex: "basic.vert.spv", Fragment: "basic.frag.spv",
	})}
	p := new(ShaderPipelineDataCompiled)
	p.InputAssembly.Topology = gpu_enums.PrimitiveTopologyTriangleList
	p.Rasterization.PolygonMode = gpu_enums.PolygonModeFill
	p.DepthStencil.DepthTestEnable, p.DepthStencil.DepthWriteEnable = true, true
	group.MaterialInstance.Shader.pipelineInfo = p
	return group
}

func TestRigidMotionTracksSubmittedVisibleInstances(t *testing.T) {
	var m rigidMotionFrame
	group := rigidGroup()
	a, b := newTestDrawInstance(), newTestDrawInstance()
	group.AddInstance(a)
	group.AddInstance(b)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	state := group.viewStateForView(view.Key())
	capture := func() {
		m.reset()
		group.CaptureDataForView(LightsForRender{}, view)
		m.capture(&group, state, true)
	}
	b.ModelPtr()[12] = 10
	capture()
	if !m.hasChanges() || len(m.draws) != 2 || !m.draws[0].fresh || !m.draws[1].fresh {
		t.Fatalf("missing new instances: %+v", m.draws)
	}
	m.submitted()
	capture()
	if m.hasChanges() {
		t.Fatal("stationary instances required a motion pass")
	}
	m.submitted()

	// The second instance becomes the first visible record. Simulate a
	// recording failure and a subsequent simulation update during render.
	a.Deactivate()
	b.ModelPtr()[12] = 11
	capture()
	m.reset()
	b.ModelPtr()[12] = 12
	group.CaptureDataForView(LightsForRender{}, view)
	b.ModelPtr()[12] = 13
	m.capture(&group, state, true)
	if len(m.draws) != 1 || m.draws[0].fresh || m.draws[0].previous[12] != 10 || m.draws[0].current[12] != 12 {
		t.Fatalf("used packed index, failed submission or live model: %+v", m.draws)
	}
	m.submitted()
	state.geometry.culled = true
	capture()
	if !m.hasChanges() || len(m.draws) != 0 {
		t.Fatal("departure must invalidate the stationary image without drawing hidden geometry")
	}
	m.submitted()
	state.geometry.culled = false
	capture()
	if len(m.draws) != 1 || !m.draws[0].fresh {
		t.Fatal("reappearing instance inherited stale motion")
	}
	m.submitted()
	if n := testing.AllocsPerRun(100, func() {
		b.ModelPtr()[12]++
		capture()
		m.submitted()
	}); n != 0 {
		t.Fatalf("steady-state capture allocated %g times", n)
	}
}

func TestRigidMotionEligibility(t *testing.T) {
	group := rigidGroup()
	group.AddInstance(newTestDrawInstance())
	view := newRenderViewFrame(newRenderView(RenderViewOptions{TemporalAA: true}, 0))
	group.CaptureDataForView(LightsForRender{}, view)
	state := group.viewStateForView(view.Key())
	var m rigidMotionFrame
	check := func(want bool) {
		t.Helper()
		m.reset()
		m.capture(&group, state, true)
		if m.hasChanges() != want {
			t.Fatalf("expected motion capture %t", want)
		}
	}
	check(true)
	s := &group.MaterialInstance.Shader.data
	s.Vertex = "pbr.vert.spv"
	s.Fragment = "pbr.frag.spv"
	check(true)
	s.Fragment = "pbr_opaque.frag.spv"
	check(true)
	s.Vertex = "pbr_skinned.vert.spv"
	check(false)
	s.Vertex = "pbr.vert.spv"
	group.static = &StaticInstances{}
	check(false)
	group.static = nil
	group.Mesh.dynamic = true
	check(true) // Still tracks model motion before the first vertex edit.
	s.Fragment = "pbr_masked.frag.spv"
	check(true)
	s.Vertex, s.Fragment = "surface.vert.spv", "surface.frag.spv"
	check(false) // No transform contract for arbitrary native shaders.
	group.MaterialInstance.programConfig = &materialProgramConfig{pass: "transparent.renderpass"}
	check(false)
	group.MaterialInstance.programConfig.pass = "opaque.renderpass"
	check(true)
	group.Mesh.dynamic = false
	group.Layer = RenderLayerEditor
	check(false)
	group.Layer = RenderLayerWorld
	group.MaterialInstance.Shader.pipelineInfo.DepthStencil.DepthWriteEnable = false
	check(false)
	group.MaterialInstance.Shader.pipelineInfo.DepthStencil.DepthWriteEnable = true
	state.frameData.raw = nil
	check(false)
}
