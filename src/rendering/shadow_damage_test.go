package rendering

import (
	"testing"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_enums"
)

func shadowDamageGroup(s DrawInstance) DrawInstanceGroup {
	mesh := &Mesh{bounds: geometry.NewAABB(matrix.Vec3{2, 0, 0}, matrix.Vec3{1, 2, 1})}
	group := NewDrawInstanceGroup(mesh, s.Size(), nil)
	group.MaterialInstance = &Material{renderPass: &RenderPass{construction: RenderPassDataCompiled{Name: "light_offscreen"}}}
	group.AddInstance(s)
	return group
}

func TestStudioShadowDamage(t *testing.T) {
	group := rigidGroup()
	s := group.MaterialInstance.Shader
	s.data = ShaderDataCompiled{modules: &materialModules{rigidShadow: true}}
	s.pipelineInfo.DepthStencil.DepthCompareOp = gpu_enums.CompareOpLess
	group.MaterialInstance.renderPass = &RenderPass{construction: RenderPassDataCompiled{Name: "light_offscreen"}}
	instance := newTestDrawInstance()
	group.AddInstance(instance)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	frame := &group.viewStateForView(view.Key()).frameData
	group.CaptureDataForView(LightsForRender{}, view)
	instance.ModelPtr()[12] = 10
	group.CaptureDataForView(LightsForRender{}, view)
	old := group.Mesh.bounds
	if !frame.damage.valid || frame.damage.bounds != geometry.AABBUnion(old, old.Transform(*instance.ModelPtr())) {
		t.Fatalf("expected only the old and new Studio caster footprints: %+v", frame.damage)
	}
	s.data.modules.rigidShadow = false
	instance.ModelPtr()[12] = 20
	group.CaptureDataForView(LightsForRender{}, view)
	if frame.damage.valid || s.clipsShadowDepth() {
		t.Fatal("localized a programmable vertex displacement using unmodified mesh bounds")
	}
}

func TestShadowDamagePackedModelsAndOpacity(t *testing.T) {
	source := matrix.Mat4Identity()
	s := &maskedShadowShaderData{ShaderDataBase: NewShaderDataBase(), Opacity: 1, modelSource: &source}
	group := shadowDamageGroup(s)
	other := &maskedShadowShaderData{ShaderDataBase: NewShaderDataBase(), Opacity: 1}
	other.ModelPtr().Translate(matrix.Vec3{500, 0, 0})
	group.AddInstance(other)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	frame := &group.viewStateForView(view.Key()).frameData
	capture := func() { group.CaptureDataForView(LightsForRender{}, view) }
	capture()
	if frame.damage.valid {
		t.Fatal("initial capture has no predecessor")
	}
	prev := frame.revision
	old := group.Mesh.bounds
	source[0], source[5], source[12] = -2, 3, 20
	capture()
	current := old.Transform(source)
	if !frame.damage.valid || frame.damage.from != prev || frame.revision != prev+1 || frame.damage.bounds != geometry.AABBUnion(old, current) {
		t.Fatalf("motion should cover both poses and exclude the distant unchanged caster: %+v", frame.damage)
	}
	s.Opacity = .25
	capture()
	if !frame.damage.valid || frame.damage.from != prev+1 || frame.damage.bounds != current {
		t.Fatalf("opacity change did not cover the current pose: %+v", frame.damage)
	}
	capture()
	if frame.damage.valid || frame.revision != prev+2 {
		t.Fatal("unchanged capture repeated a prior change")
	}
	if n := testing.AllocsPerRun(100, func() {
		source[12] = -source[12]
		capture()
	}); n != 0 {
		t.Fatalf("moving shadow caster allocated %g times", n)
	}
}

func TestShadowDamageMembership(t *testing.T) {
	a := &LightShadowShaderData{ShaderDataBase: NewShaderDataBase()}
	group := shadowDamageGroup(a)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
	frame := &group.viewStateForView(view.Key()).frameData
	capture := func() { group.CaptureDataForView(LightsForRender{}, view) }
	capture()
	b := &LightShadowShaderData{ShaderDataBase: NewShaderDataBase()}
	b.ModelPtr().Translate(matrix.Vec3{0, 8, 0})
	bounds := group.Mesh.bounds.Transform(b.Model())
	for _, step := range []struct {
		name string
		edit func()
		want geometry.AABB
	}{
		{"append", func() { group.AddInstance(b) }, bounds},
		{"hide", b.Deactivate, bounds},
		{"show", b.Activate, bounds},
		{"remove", b.Destroy, bounds},
		{"empty", a.Destroy, group.Mesh.bounds},
	} {
		prev := frame.revision
		step.edit()
		capture()
		if !frame.damage.valid || frame.damage.bounds != step.want || frame.damage.from != prev || frame.revision != prev+1 {
			t.Fatalf("%s: %+v, want %+v from %d", step.name, frame.damage, step.want, prev)
		}
	}
}

func TestShadowDamageUnsafeFallback(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*DrawInstanceGroup, *LightShadowShaderData)
	}{
		{"static stream", func(g *DrawInstanceGroup, _ *LightShadowShaderData) { g.static = &StaticInstances{} }},
		{"dynamic vertices", func(g *DrawInstanceGroup, _ *LightShadowShaderData) { g.Mesh.dynamic = true }},
		{"perspective", func(_ *DrawInstanceGroup, s *LightShadowShaderData) { s.ModelPtr()[3] = .25 }},
		{"infinite", func(_ *DrawInstanceGroup, s *LightShadowShaderData) { s.ModelPtr()[12] = matrix.Inf(1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &LightShadowShaderData{ShaderDataBase: NewShaderDataBase()}
			group := shadowDamageGroup(s)
			view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 0))
			group.CaptureDataForView(LightsForRender{}, view)
			s.ModelPtr()[12] = 1
			tc.edit(&group, s)
			group.CaptureDataForView(LightsForRender{}, view)
			if group.viewStateForView(view.Key()).frameData.damage.valid {
				t.Fatal("unsafe partial refresh")
			}
		})
	}
}
