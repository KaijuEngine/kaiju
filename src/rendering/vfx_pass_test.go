package rendering

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
	"kaijuengine.com/vfx"
)

func TestVFXPreviewRequiresOpaquePassWithoutWorldGeometry(t *testing.T) {
	d := NewDrawings()
	mat := &Material{renderPass: &RenderPass{}}
	d.RequireWorldPassForLayer(mat, RenderLayerVFXPreview)
	g := &d.renderPassGroups[0]
	if !g.MatchesLayer(RenderLayerVFXPreview) || g.MatchesLayer(RenderLayerAll) {
		t.Fatal("an isolated preview should schedule its own attachment clears")
	}
	d.RequireWorldPass(mat)
	// Recycling an instance slot recomputes the layers that have geometry.
	g.rebuildLayers()
	if !g.MatchesLayer(RenderLayerVFXPreview) || !g.MatchesLayer(RenderLayerWorld) || g.MatchesLayer(RenderLayerUI) {
		t.Fatal("rebuilding the shared opaque pass lost its required layers")
	}
}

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
	distortion, reduced := load(distortionPass), load(reducedPass)
	var depthUsage gpu_types.ImageUsageFlags
	for _, a := range opaque.construction.AttachmentDescriptions {
		if a.Image.Name == "opaque.depth" {
			depthUsage = a.Image.Usage
			if !a.storedOpaqueDepth() {
				t.Fatal("opaque.depth must support VFX compute transitions")
			}
			a.FinalLayout = gpu_types.ImageLayoutDepthStencilReadOnlyOptimal
			if a.storedOpaqueDepth() {
				t.Fatal("custom depth layout would violate the compute image barrier")
			}
		}
	}
	if depthUsage&gpu_types.ImageUsageInputAttachmentBit == 0 {
		t.Fatal("opaque.depth must support fragment inputs without the optional depth pyramid")
	}
	for _, pass := range []*RenderPass{transparent, additive, distortion, reduced, load("vfx_motion")} {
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
		inputs := 1
		if pass == transparent {
			inputs = 2
		}
		if !p.SkipCombine || len(s.InputAttachmentReferences) != inputs || len(s.DepthStencilAttachment) != 1 {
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
			in.ImageLayout != vc.ImageLayoutDepthStencilReadOnlyOptimal || in.Sampler != 0 {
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
	for _, passes := range [][]*RenderPass{{additive, opaque}, {additive, transparent, opaque}, {distortion, opaque}, {distortion, additive, transparent, reduced, opaque}} {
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
	var shared []DescriptorSetLayoutStructureType
	for _, name := range []string{"vfx_transparent", "vfx_additive", "vfx_distortion", "vfx_reduced_transparent", "basic_transparent",
		"vfx_cinematic_transparent", "vfx_cinematic_additive", "vfx_cinematic_distortion", "vfx_motion"} {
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
		kind := vc.DescriptorTypeInputAttachment
		if name == "vfx_reduced_transparent" {
			kind = vc.DescriptorTypeCombinedImageSampler
		}
		found := false
		samplers := 1
		if data.Vertex != "vfx.vert.spv" {
			samplers = 4
		}
		layout := data.ToDescriptorSetLayoutStructure().Types
		// Motion binds the color draw's descriptor set directly.
		switch name {
		case "vfx_cinematic_transparent", "vfx_cinematic_additive", "vfx_motion":
			if shared != nil && !slices.Equal(layout, shared) {
				t.Fatalf("%s descriptors %+v, want %+v", name, layout, shared)
			}
			shared = layout
		}
		for _, binding := range layout {
			if binding.Binding == 1 && binding.Type == vc.DescriptorTypeCombinedImageSampler {
				samplers -= int(binding.Count)
			}
			if binding.Type == kind && binding.Binding == 2 && binding.Count == 1 {
				found = true
			}
		}
		if !found || samplers != 0 {
			t.Fatalf("%s invalid depth or texture descriptors", name)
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
	if !pass.hasVisibleSprites(view, &device) || pass.hasVisibleSprites(other, &device) {
		t.Fatal("a hidden distortion field leaked between views")
	}
	if n := testing.AllocsPerRun(100, func() { pass.hasVisibleSprites(view, &device) }); n != 0 {
		t.Fatalf("distortion visibility allocated %v times", n)
	}
	batch.Destroy()
	g.CaptureDataForView(LightsForRender{}, view)
	if pass.hasVisibleSprites(view, &device) || len(g.viewStates) != 0 {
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
