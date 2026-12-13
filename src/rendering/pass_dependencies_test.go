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
