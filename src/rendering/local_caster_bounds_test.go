// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
)

func TestLocalCasterBounds(t *testing.T) {
	model := matrix.Mat4Identity()
	model[12] = 10
	group := shadowDamageGroup(&maskedShadowShaderData{ShaderDataBase: NewShaderDataBase(), Opacity: 1, modelSource: &model})
	group.Mesh.bounds = geometry.AABBFromWidth(matrix.Vec3Zero(), .1)
	shader := &Shader{pipelineInfo: &ShaderPipelineDataCompiled{}}
	shader.pipelineInfo.DepthStencil = ShaderPipelineDepthStencilCompiled{DepthTestEnable: true, DepthWriteEnable: true, DepthCompareOp: gpu_enums.CompareOpLess}
	shader.data.Vertex, shader.data.Fragment = "depth_masked.vert.spv", "depth_masked.frag.spv"
	group.MaterialInstance.Shader = shader
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	state := group.viewStateForView(view.Key())
	var face geometry.Frustum
	face.ExtractPlanes(matrix.Mat4Identity())
	group.CaptureDataForView(LightsForRender{}, view)
	if state.localShadowVisible(&group, face) {
		t.Fatal("distant caster survived a disjoint face")
	}
	strips := casterFrusta{frustum: face}
	if state.directionalShadowVisible(&group, &strips) {
		t.Fatal("disjoint directional update drew a caster")
	}
	other := matrix.Mat4Identity()
	other[12] = -10
	var second geometry.Frustum
	second.ExtractPlanes(other)
	strips.twoStrips = true
	for i := range strips.otherSides {
		strips.otherSides[i] = second.Planes[i].Dot
	}
	if !state.directionalShadowVisible(&group, &strips) {
		t.Fatal("diagonal update dropped a caster in its second strip")
	}
	group.AddInstance(&maskedShadowShaderData{ShaderDataBase: NewShaderDataBase(), Opacity: 1, modelSource: &other})
	group.CaptureDataForView(LightsForRender{}, view)
	if state.localShadowVisible(&group, face) {
		t.Fatal("the empty gap between two casters should not draw the group")
	}
	model[12] = 0
	group.CaptureDataForView(LightsForRender{}, view)
	if !state.localShadowVisible(&group, face) {
		t.Fatal("stale bounds hid a moved caster")
	}
	group.Mesh.geometryRevision++
	group.Mesh.bounds.Center[1] = 10
	if state.localShadowVisible(&group, face) {
		t.Fatal("stale bounds after mesh update")
	}
	shader.data.Vertex = "custom.vert.spv"
	if !state.localShadowVisible(&group, face) {
		t.Fatal("custom vertex displacement must stay conservative")
	}
}

func TestPositionOnlyShadow(t *testing.T) {
	shader := &Shader{pipelineInfo: &ShaderPipelineDataCompiled{}}
	shader.pipelineInfo.DepthStencil = ShaderPipelineDepthStencilCompiled{
		DepthTestEnable: true, DepthWriteEnable: true, DepthCompareOp: gpu_enums.CompareOpLess,
	}
	shader.data.modules = &materialModules{rigidShadow: true}
	if shader.positionOnlyShadow() {
		t.Fatal("missing vertex reflection must not enable position welding")
	}
	shader.data.LayoutGroups = []ShaderLayoutGroup{{Type: "Vertex", Layouts: []ShaderLayout{
		{Location: 0, Type: "vec3", Source: "in"},
		{Location: baseVertexAttributeCount, Type: "mat4", Source: "in"},
	}}}
	if !shader.positionOnlyShadow() {
		t.Fatal("expected rigid position-only shadow")
	}
	vertex := shader.data.SelectLayout("Vertex")
	vertex.Layouts = append(vertex.Layouts, ShaderLayout{Location: 3, Type: "vec2", Source: "in"})
	if shader.positionOnlyShadow() {
		t.Fatal("welding would discard UV seams of a masked caster")
	}
}
