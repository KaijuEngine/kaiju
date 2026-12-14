package rendering

import (
	"testing"
	"weak"
)

func TestPassDependencies(t *testing.T) {
	attachment := func(name, existing string) RenderPassAttachmentDescriptionCompiled {
		return RenderPassAttachmentDescriptionCompiled{Image: RenderPassAttachmentImageCompiled{Name: name, ExistingImage: existing}}
	}
	makePass := func(name string, desc ...RenderPassAttachmentDescriptionCompiled) *RenderPass {
		return &RenderPass{construction: RenderPassDataCompiled{Name: name, AttachmentDescriptions: desc}}
	}
	depth := &Material{renderPass: makePass("depth")}
	opaque := &Material{renderPass: makePass("opaque", attachment("scene", "")), ReceivesShadows: true, PrepassMaterial: weak.Make(depth)}
	trans := &Material{renderPass: makePass("transparent", attachment("", "scene"), attachment("", "external"))}
	shadow := &Material{renderPass: makePass("light_offscreen")}
	var d Drawings
	for _, m := range []*Material{trans, opaque, depth, shadow} {
		d.renderPassGroups = append(d.renderPassGroups, RenderPassGroup{renderPass: m.renderPass, draws: []ShaderDraw{NewShaderDraw(m)}})
	}
	d.compilePasses()
	for i, want := range []int{2, 3, 1, 0} {
		if d.plan[i].group != want {
			t.Fatalf("unexpected order %+v", d.plan)
		}
	}
	depth.renderPass.construction.AttachmentDescriptions = []RenderPassAttachmentDescriptionCompiled{attachment("", "scene")}
	if err := orderPassDependencies(d.plan, d.renderPassGroups); err == nil {
		t.Fatal("missed cycle through material prepass")
	}
}

func TestPassLayerBindingsTrackGrowthAndReuse(t *testing.T) {
	d := NewDrawings()
	mat := &Material{renderPass: &RenderPass{construction: RenderPassDataCompiled{Name: "opaque"}}}
	mesh := NewMesh("mesh", testVerts(), []uint32{0, 1})
	add := func(layer RenderLayerMask, static bool) {
		draw := Drawing{Material: mat, Mesh: mesh, ShaderData: &ShaderDataCombine{}, Layer: layer}
		if static {
			draw.Static = &StaticInstances{mesh: mesh}
		}
		d.AddDrawing(draw)
		d.PreparePending(0)
	}
	add(RenderLayerWorld, false)
	group := &d.renderPassGroups[0]
	if group.MatchesLayer(RenderLayerEditor) {
		t.Fatal("world pass active in editor-only view")
	}
	add(RenderLayerEditor, true)
	if !group.MatchesLayer(RenderLayerEditor) {
		t.Fatal("new layer missing from existing pass")
	}
	for i := range group.draws[0].instanceGroups {
		g := &group.draws[0].instanceGroups[i]
		if g.static != nil {
			g.destroyed = true
		}
	}
	add(RenderLayerEditorPicking, true)
	if group.layers != RenderLayerWorld|RenderLayerEditorPicking {
		t.Fatalf("reused static slot retained old layers %b", group.layers)
	}
	add(RenderLayerUI, false)
	view := newRenderViewFrame(newRenderView(RenderViewOptions{LayerMask: RenderLayerUI, UIIsolation: true}, 0))
	d.CaptureFrameData(LightsForRender{}, []RenderViewFrame{view})
	for _, g := range group.draws[0].instanceGroups {
		if g.viewStates[view.Key()] != nil {
			t.Fatal("isolated UI captured data for a skipped pass")
		}
	}
}
