package rendering

import (
	"encoding/json"
	"os"
	"testing"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func TestVFXPassAttachments(t *testing.T) {
	t.Setenv("KAIJU_HIZ_CURRENT", "")
	t.Setenv("KAIJU_HIZ", "")
	load := func(name string) *RenderPass {
		t.Helper()
		raw, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/passes/" + name + ".renderpass")
		if err != nil {
			t.Fatal(err)
		}
		data, err := NewRenderPassData(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		// Avoid querying a physical device for the preferred depth format.
		for i := range data.AttachmentDescriptions {
			if a := &data.AttachmentDescriptions[i]; a.Format == detectDepthFormatKey {
				a.Format = "D32Sfloat"
			}
		}
		return &RenderPass{construction: data.Compile(&GPUDevice{})}
	}
	opaque, transparent, additive := load("opaque"), load("transparent"), load("vfx_additive")
	var depthUsage gpu_types.ImageUsageFlags
	for _, a := range opaque.construction.AttachmentDescriptions {
		if a.Image.Name == "opaque.depth" {
			depthUsage = a.Image.Usage
		}
	}
	if depthUsage&gpu_types.ImageUsageInputAttachmentBit == 0 {
		t.Fatal("opaque.depth must support fragment inputs without the optional depth pyramid")
	}
	for _, pass := range []*RenderPass{transparent, additive} {
		p := &pass.construction
		s := &p.SubpassDescriptions[0]
		material := Material{renderPass: pass}
		if err := material.validateVFXDepth(); err != nil {
			t.Fatal(err)
		}
		refs := s.InputAttachmentReferences
		s.InputAttachmentReferences = nil
		if material.validateVFXDepth() == nil {
			t.Fatalf("%s accepted a custom pass missing depth input", p.Name)
		}
		s.InputAttachmentReferences = refs
		if !p.SkipCombine || len(s.InputAttachmentReferences) != 1 || len(s.DepthStencilAttachment) != 1 {
			t.Fatalf("%s must composite into the existing scene and share depth", p.Name)
		}
		ref := s.InputAttachmentReferences[0]
		depth := p.AttachmentDescriptions[ref.Attachment]
		if ref != s.DepthStencilAttachment[0] || ref.Layout != gpu_types.ImageLayoutDepthStencilReadOnlyOptimal ||
			depth.Image.ExistingImage != "opaque.depth" || depth.LoadOp != gpu_types.AttachmentLoadOpLoad ||
			depth.FinalLayout != gpu_types.ImageLayoutDepthStencilAttachmentOptimal {
			t.Fatalf("%s depth reference %+v, attachment %+v", p.Name, ref, depth)
		}
		views := make([]gpu_types.ImageView, len(p.AttachmentDescriptions))
		views[ref.Attachment].Handle = testReadyMeshID().vertexBuffer.Handle
		pass.setDrawInputs(views)
		if in := pass.drawInputs[0]; in.ImageView != vk.ImageView(views[ref.Attachment].Handle) ||
			in.ImageLayout != vc.ImageLayoutDepthStencilReadOnlyOptimal || in.Sampler != nil {
			t.Fatalf("%s bound the wrong input %+v", p.Name, in)
		}
	}
	if a := additive.construction.AttachmentDescriptions[0]; a.Image.ExistingImage != "opaque.color" || a.LoadOp != gpu_types.AttachmentLoadOpLoad {
		t.Fatal("additive pass must load opaque.color")
	}
	// The transparent resolve is optional, even when an additive layer was
	// the first material introduced into a scene.
	for _, passes := range [][]*RenderPass{{additive, opaque}, {additive, transparent, opaque}} {
		d := NewDrawings()
		for _, p := range passes {
			d.renderPassGroups = append(d.renderPassGroups, RenderPassGroup{renderPass: p})
		}
		d.compilePasses()
		for i, step := range d.plan {
			if got, want := passes[step.group], passes[len(passes)-1-i]; got != want {
				t.Fatalf("pass %d = %s, want %s", i, got.construction.Name, want.construction.Name)
			}
		}
	}
}

func TestVFXDrawInputBinding(t *testing.T) {
	for _, name := range []string{"vfx_transparent", "vfx_additive", "basic_transparent"} {
		src, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/shaders/" + name + ".shader")
		if err != nil {
			t.Fatal(err)
		}
		var shader ShaderData
		if err := json.Unmarshal(src, &shader); err != nil {
			t.Fatal(err)
		}
		data := shader.Compile()
		if name == "basic_transparent" {
			if len(data.drawInputs) != 0 {
				t.Fatal("non-VFX materials sharing the pass must not bind depth")
			}
			continue
		}
		if len(data.drawInputs) != 1 || data.drawInputs[0] != (shaderDrawInput{index: 0, binding: 2}) {
			t.Fatalf("%s unexpected draw bindings %+v", name, data.drawInputs)
		}
		found := false
		for _, binding := range data.ToDescriptorSetLayoutStructure().Types {
			if binding.Type == vc.DescriptorTypeInputAttachment && binding.Binding == 2 && binding.Count == 1 {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s missing depth descriptor", name)
		}
	}
}
