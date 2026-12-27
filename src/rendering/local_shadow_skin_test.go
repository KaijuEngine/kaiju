// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"testing"

	"kaijuengine.com/matrix"
)

func TestLocalShadowAnimatedPose(t *testing.T) {
	f := newLocalShadowFixture(2, LightTypeSpot)
	for i := range f.lights.Lights {
		l := &f.lights.Lights[i]
		l.SetPosition(matrix.Vec3{matrix.Float(i * 40), 0, 4})
		l.SetDirection(matrix.Vec3{0, 0, -1})
		l.SetOuterCutoff(.7)
		l.SetRange(10)
	}
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	skin := &SkinnedShaderDataHeader{}
	caster := WithSkinning(&LightShadowShaderData{ShaderDataBase: NewShaderDataBase()}, skin)
	g := shadowDamageGroup(caster)
	g.Mesh.MeshId.native = new(countingBackendResource)
	g.MaterialInstance.Shader = &Shader{}
	g.MaterialInstance.Shader.data.Vertex = "depth_skinned.vert.spv"
	vertices := []Vertex{
		{Position: matrix.Vec3{-.5, -.5, -.5}, JointWeights: matrix.Vec4{1}},
		{Position: matrix.Vec3{.5, .5, .5}, JointWeights: matrix.Vec4{.25, .75}, JointIds: matrix.Vec4i{0, 1}},
	}
	g.Mesh.resetVertexHistory(vertices)
	state := g.viewStateForView(view.Key())
	frame := &state.frameData
	frame.ready, frame.visibleCount = true, 1
	frame.bound = make([][]byte, jointBinding+1)
	frame.bound[jointBinding] = make([]byte, jointHeaderSize+2*mat4Size)
	pass := &RenderPassGroup{draws: []ShaderDraw{{instanceGroups: []DrawInstanceGroup{g}}}}
	world := []matrix.Mat4{matrix.Mat4Identity(), matrix.Mat4Identity()}
	step := func(x matrix.Float, joints int) int {
		world[0][12], world[1][12] = x, x+.25
		skin.SetSkinPalette(world[:joints])
		if !packJointBuffer(frame.bound[jointBinding], g.Instances) {
			t.Fatal("invalid joint buffer")
		}
		return len(f.step(f.a.damage(view, pass)))
	}
	if step(0, 2) != 2 || step(0, 2) != 0 || step(.5, 2) != 1 {
		t.Fatal("motion in the first room should leave the other cached")
	}
	if step(40, 2) != 2 || step(40.5, 2) != 1 {
		t.Fatal("expected both old and new rooms to update on crossing")
	}
	if n := testing.AllocsPerRun(40, func() { step(40, 2); step(40.25, 2) }); n != 0 {
		t.Fatalf("moving skeleton allocated %g times", n)
	}
	if step(40.25, 1) != 2 || step(40.25, 2) != 2 || step(40.25, 2) != 0 {
		t.Fatal("incomplete rig did not invalidate and recover")
	}
	vertices[1].JointWeights[0] = -.1
	if newShadowSkinBounds(vertices) != nil {
		t.Fatal("negative skin weight accepted for bounded damage")
	}
}
