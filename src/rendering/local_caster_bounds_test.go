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
