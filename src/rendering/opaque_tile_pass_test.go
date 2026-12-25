// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"os"
	"testing"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

func tilePassOptions(t *testing.T) {
	t.Helper()
	t.Setenv("KAIJU_HIZ_CURRENT", "")
	tile, depth := opaqueTileRequested, opaqueDepthRequested
	t.Cleanup(func() { opaqueTileRequested, opaqueDepthRequested = tile, depth })
	opaqueTileRequested, opaqueDepthRequested = true, true
}

func TestOpaqueTileSource(t *testing.T) {
	tilePassOptions(t)
	raw, err := os.ReadFile("../editor/editor_embedded_content/editor_content/renderer/passes/opaque.renderpass")
	if err != nil {
		t.Fatal(err)
	}
	source := func() *RenderPassData {
		r, err := NewRenderPassData(string(raw))
		if err != nil {
			t.Fatal(err)
		}
		return &r
	}
	r := source()
	if !opaqueTileSource(r) || opaqueTileSource(nil) {
		t.Fatal("expected the ordinary opaque source only")
	}
	for _, flags := range [][2]bool{{false, false}, {true, false}, {false, true}} {
		opaqueTileRequested, opaqueDepthRequested = flags[0], flags[1]
		if opaqueTileSource(r) {
			t.Fatal("accepted missing opt-in", flags)
		}
	}
	opaqueTileRequested, opaqueDepthRequested = true, true
	g := GPUDevice{}
	g.LogicalDevice.backend = &struct{ frameBackend }{}
	c := r.Compile(&g)
	if c.opaqueTile || len(c.SubpassDescriptions[0].InputAttachmentReferences) != 0 ||
		c.SubpassDescriptions[0].ColorAttachmentReferences[0].Layout != gpu_types.ImageLayoutColorAttachmentOptimal {
		t.Fatal("modified a non-Vulkan pass")
	}
	for name, change := range map[string]func(*RenderPassData){
		"resize":             func(r *RenderPassData) { r.Width = 32 },
		"other":              func(r *RenderPassData) { r.Name = "other" },
		"missing attachment": func(r *RenderPassData) { r.AttachmentDescriptions = r.AttachmentDescriptions[:3] },
		"remapped":           func(r *RenderPassData) { r.SubpassDescriptions[0].ColorAttachmentReferences[0].Attachment = 2 },
		"borrowed":           func(r *RenderPassData) { r.AttachmentDescriptions[0].Image.ExistingImage = "opaque.color" },
		"format":             func(r *RenderPassData) { r.AttachmentDescriptions[0].Format = "R32g32b32a32Sfloat" },
		"existing input": func(r *RenderPassData) {
			r.SubpassDescriptions[0].InputAttachmentReferences = []RenderPassAttachmentReference{{}}
		},
		"stencil":   func(r *RenderPassData) { r.AttachmentDescriptions[3].Image.Clear.Stencil = 1 },
		"selection": func(r *RenderPassData) { r.AttachmentDescriptions[1].Image.Clear.A = 1 },
	} {
		r := source()
		change(r)
		if opaqueTileSource(r) {
			t.Errorf("accepted %s", name)
		}
	}
	t.Setenv("KAIJU_HIZ_CURRENT", "1")
	if opaqueTileSource(r) {
		t.Fatal("accepted depth continuation")
	}
}

func tilePassFixture(t *testing.T) *RenderPass {
	t.Helper()
	p := selectionPassFixture(t, "opaque")
	r := &p.construction
	// Simulate Vulkan depth selection without querying a physical device.
	z := &r.AttachmentDescriptions[3]
	z.Format = opaqueStencilFormat(z.Format)
	z.StencilLoadOp = gpu_types.AttachmentLoadOpClear
	p.textures[3].Format = z.Format
	configureOpaqueTile(r)
	p.setDrawInputs([]gpu_types.ImageView{p.textures[0].View})
	return p
}

func TestOpaqueTilePass(t *testing.T) {
	tilePassOptions(t)
	p := tilePassFixture(t)
	if !opaqueTilePass(p) || opaqueTilePass(nil) || !selectionClearPass(p, []*RenderPass{p, selectionPassFixture(t, "transparent")}) {
		t.Fatal("tile shape must preserve position ownership")
	}
	d := tileIncidentDependency()
	if d.SrcSubpass != 0 || d.DstSubpass != 0 ||
		d.SrcStageMask.ToVulkan() != vk.PipelineStageFlags(vc.PipelineStageColorAttachmentOutputBit) ||
		d.DstStageMask.ToVulkan() != vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit) ||
		d.SrcAccessMask.ToVulkan() != vk.AccessFlags(vc.AccessColorAttachmentWriteBit) ||
		d.DstAccessMask.ToVulkan() != vk.AccessFlags(vc.AccessInputAttachmentReadBit) ||
		d.DependencyFlags.ToVulkan() != vk.DependencyFlags(vc.DependencyByRegionBit) {
		t.Fatal("wrong Vulkan barrier scope")
	}
	old := p.drawInputs[0].ImageView
	p.textures[0].View.Handle = unsafe.Pointer(new(int))
	if opaqueTilePass(p) {
		t.Fatal("accepted stale descriptor")
	}
	p.setDrawInputs([]gpu_types.ImageView{p.textures[0].View})
	if !opaqueTilePass(p) || p.drawInputs[0].ImageView == old {
		t.Fatal("descriptor not refreshed")
	}
	ordinary := selectionPassFixture(t, "opaque")
	configureOpaqueTile(&ordinary.construction)
	if opaqueTilePass(ordinary) || !selectionClearPass(ordinary, []*RenderPass{ordinary}) {
		t.Fatal("changed non-stencil control")
	}
	for name, change := range map[string]func(*RenderPass){
		"opt-in":              func(p *RenderPass) { p.construction.opaqueTile = false },
		"missing input":       func(p *RenderPass) { p.drawInputs = nil },
		"sampled":             func(p *RenderPass) { p.drawInputs[0].Sampler = vk.Sampler(p.textures[0].Sampler.Handle) },
		"descriptor layout":   func(p *RenderPass) { p.drawInputs[0].ImageLayout = vc.ImageLayoutShaderReadOnlyOptimal },
		"descriptor identity": func(p *RenderPass) { p.drawInputs[0].ImageView = vk.ImageView(p.textures[1].View.Handle) },
		"input layout": func(p *RenderPass) {
			p.construction.SubpassDescriptions[0].InputAttachmentReferences[0].Layout = gpu_types.ImageLayoutShaderReadOnlyOptimal
		},
		"input index": func(p *RenderPass) { p.construction.SubpassDescriptions[0].InputAttachmentReferences[0].Attachment = 2 },
		"output layout": func(p *RenderPass) {
			p.construction.SubpassDescriptions[0].ColorAttachmentReferences[0].Layout = gpu_types.ImageLayoutColorAttachmentOptimal
		},
		"final layout": func(p *RenderPass) {
			p.construction.AttachmentDescriptions[0].FinalLayout = gpu_types.ImageLayoutGeneral
		},
		"usage": func(p *RenderPass) {
			p.construction.AttachmentDescriptions[0].Image.Usage &^= gpu_types.ImageUsageInputAttachmentBit
		},
		"alias":           func(p *RenderPass) { p.textures[2].Memory = p.textures[0].Memory },
		"self dependency": func(p *RenderPass) { d := p.construction.SubpassDependencies; d[len(d)-1].DstSubpass = 1 },
		"access": func(p *RenderPass) {
			d := p.construction.SubpassDependencies
			d[len(d)-1].DstAccessMask = gpu_types.AccessShaderReadBit
		},
		"regional scope": func(p *RenderPass) { d := p.construction.SubpassDependencies; d[len(d)-1].DependencyFlags = 0 },
	} {
		p := tilePassFixture(t)
		change(p)
		if opaqueTilePass(p) || selectionClearPass(p, []*RenderPass{p}) {
			t.Errorf("accepted %s", name)
		}
	}
}
