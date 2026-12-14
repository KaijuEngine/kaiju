package rendering

import (
	"encoding/json"
	"os"
	"testing"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
	"kaijuengine.com/vfx"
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
	distortion := load(distortionPass)
	var depthUsage gpu_types.ImageUsageFlags
	for _, a := range opaque.construction.AttachmentDescriptions {
		if a.Image.Name == "opaque.depth" {
			depthUsage = a.Image.Usage
		}
	}
	if depthUsage&gpu_types.ImageUsageInputAttachmentBit == 0 {
		t.Fatal("opaque.depth must support fragment inputs without the optional depth pyramid")
	}
	for _, pass := range []*RenderPass{transparent, additive, distortion} {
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
	a := distortion.construction.AttachmentDescriptions[0]
	usage := gpu_types.ImageUsageSampledBit | gpu_types.ImageUsageColorAttachmentBit
	if a.Format != gpu_types.FormatR16g16Sfloat || a.Image.Usage&usage != usage ||
		a.LoadOp != gpu_types.AttachmentLoadOpClear || a.StoreOp != gpu_types.AttachmentStoreOpStore ||
		a.Image.ExistingImage != "" || distortion.construction.ImageClears[0].R != 0 || distortion.construction.ImageClears[0].G != 0 {
		t.Fatalf("distortion needs an independent, zero-cleared signed offset texture, got %+v", a)
	}
	distortion.textures = make([]Texture, 1)
	if distortionOffsets([]*RenderPass{opaque, distortion}) != &distortion.textures[0] ||
		distortionOffsets([]*RenderPass{opaque}) != nil {
		t.Fatal("offset lookup must be scoped to this view's submitted passes")
	}
	// The transparent resolve is optional, even when an additive layer was
	// the first material introduced into a scene.
	for _, passes := range [][]*RenderPass{{additive, opaque}, {additive, transparent, opaque}, {distortion, opaque}, {distortion, additive, transparent, opaque}} {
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
	for _, name := range []string{"vfx_transparent", "vfx_additive", "vfx_distortion", "basic_transparent"} {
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

func TestDistortionVisibility(t *testing.T) {
	var device GPUDevice
	batch := &SpriteBatch{Sprites: []vfx.Sprite{testSprite(0, 0, 0)}}
	group := NewDrawInstanceGroup(nil, batch.Size(), nil)
	group.MaterialInstance = &Material{}
	group.AddInstance(batch)
	pass := RenderPassGroup{draws: []ShaderDraw{{instanceGroups: []DrawInstanceGroup{group}}}}
	g := &pass.draws[0].instanceGroups[0]
	view := newRenderViewFrame(newRenderView(RenderViewOptions{}, 1))
	other := newRenderViewFrame(newRenderView(RenderViewOptions{}, 2))
	g.CaptureDataForView(LightsForRender{}, view)
	batch.Deactivate()
	g.CaptureDataForView(LightsForRender{}, other)
	if !pass.hasDistortion(view, &device) || pass.hasDistortion(other, &device) {
		t.Fatal("a hidden distortion field leaked between views")
	}
	if n := testing.AllocsPerRun(100, func() { pass.hasDistortion(view, &device) }); n != 0 {
		t.Fatalf("distortion visibility allocated %v times", n)
	}
	batch.Destroy()
	g.CaptureDataForView(LightsForRender{}, view)
	if pass.hasDistortion(view, &device) || len(g.viewStates) != 0 {
		t.Fatal("empty distortion pass retained a destroyed batch")
	}
}

func TestDistortionCompositorBinding(t *testing.T) {
	for _, name := range []string{"combine", "combine_distortion"} {
		src, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/shaders/" + name + ".shader")
		if err != nil {
			t.Fatal(err)
		}
		var shader ShaderData
		if err := json.Unmarshal(src, &shader); err != nil {
			t.Fatal(err)
		}
		want := 3
		if name == "combine_distortion" {
			want++
		}
		data := shader.Compile()
		found := false
		for _, b := range data.ToDescriptorSetLayoutStructure().Types {
			if b.Binding == 1 && b.Type == vc.DescriptorTypeCombinedImageSampler && int(b.Count) == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s must bind %d scene samplers", name, want)
		}
	}
}
