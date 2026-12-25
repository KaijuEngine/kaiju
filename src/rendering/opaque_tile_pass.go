// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"os"
	"slices"

	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

var opaqueTileOption string
var opaqueTileRequested = opaqueTileOption == "1" || os.Getenv("KAIJU_OPAQUE_TILE") == "1"

// Research players can separate final depth election from the local
// color write. Keep this fixed for both pipeline creation and recording.
var opaqueTileWinnerOption string
var opaqueTileWinner = opaqueTileWinnerOption == "1"

// The storage relay always needs a completed depth pass. The original
// local writer can run on each successively closer fragment instead.
func separateIncidentPass(tile, winner bool) bool { return !tile || winner }

// Validate the unmodified pass before material validation or Vulkan compilation.
// The diagnostic changes the compiled subpass only, on both off and live.
func opaqueTileSource(r *RenderPassData) bool {
	if !opaqueTileRequested || !opaqueDepthRequested || r == nil || r.Name != "opaque" ||
		r.SkipCombine || r.Width != 0 || r.Height != 0 || len(r.SubpassDescriptions) != 1 ||
		len(r.AttachmentDescriptions) != 4 || currentDepthEnabled() {
		return false
	}
	s := &r.SubpassDescriptions[0]
	if s.PipelineBindPoint != "Graphics" || len(s.ColorAttachmentReferences) != 3 ||
		len(s.InputAttachmentReferences)+len(s.ResolveAttachments)+len(s.PreserveAttachments) != 0 ||
		len(s.DepthStencilAttachment) != 1 {
		return false
	}
	formats := [...]string{"R16g16b16a16Sfloat", "R32g32b32a32Sfloat", "R16g16b16a16Sfloat", detectDepthFormatKey}
	for i, name := range [...]string{"opaque.color", "opaque.position", "opaque.normal", "opaque.depth"} {
		a := &r.AttachmentDescriptions[i]
		layout, ref := "DepthStencilAttachmentOptimal", s.DepthStencilAttachment[0]
		usage, aspect := "DepthStencilAttachmentBit", "DepthBit"
		if i < 3 {
			layout, ref, usage = "ColorAttachmentOptimal", s.ColorAttachmentReferences[i], "ColorAttachmentBit"
			aspect = "ColorBit"
		}
		if a.Image.Name != name || a.Image.ExistingImage != "" || a.Image.MipLevels != 1 ||
			a.Image.LayerCount != 1 || a.Image.Tiling != "Optimal" || !slices.Contains(a.Image.Usage, usage) ||
			len(a.Image.Aspect) != 1 || a.Image.Aspect[0] != aspect ||
			a.Format != formats[i] || a.Samples != "1Bit" || a.LoadOp != "Clear" || a.StoreOp != "Store" ||
			a.InitialLayout != layout || a.FinalLayout != layout || ref.Layout != layout || ref.Attachment != uint32(i) {
			return false
		}
	}
	z := &r.AttachmentDescriptions[3]
	return r.AttachmentDescriptions[1].Image.Clear.A == 0 && z.Image.Clear.Depth == 1 && z.Image.Clear.Stencil == 0 &&
		z.StencilLoadOp == "DontCare" && z.StencilStoreOp == "DontCare"
}

func tileIncidentDependency() RenderPassSubpassDependencyCompiled {
	return RenderPassSubpassDependencyCompiled{
		SrcStageMask:    gpu_types.PipelineStageColorAttachmentOutputBit,
		DstStageMask:    gpu_types.PipelineStageFragmentShaderBit,
		SrcAccessMask:   gpu_types.AccessColorAttachmentWriteBit,
		DstAccessMask:   gpu_types.AccessInputAttachmentReadBit,
		DependencyFlags: gpu_enums.DependencyByRegionBit,
	}
}

// A self-dependency defines the scope available to this in-subpass barrier.
// No cross-pixel reads, sampled images, or layout transitions are involved.
func tileIncidentBarrier(cmd vk.CommandBuffer) {
	d := tileIncidentDependency()
	b := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier,
		SrcAccessMask: d.SrcAccessMask.ToVulkan(), DstAccessMask: d.DstAccessMask.ToVulkan()}
	vk.CmdPipelineBarrier(cmd, d.SrcStageMask.ToVulkan(), d.DstStageMask.ToVulkan(),
		d.DependencyFlags.ToVulkan(), 1, &b, 0, nil, 0, nil)
}

// The external color layout is unchanged. Both references to attachment
// zero use GENERAL inside the single subpass. setDrawInputs copies this
// layout and the current framebuffer view on creation and on every resize.
func configureOpaqueTile(r *RenderPassDataCompiled) {
	z := &r.AttachmentDescriptions[3]
	if r.opaqueTile || r.currentDepth || !formatHasStencil(z.Format) || z.StencilLoadOp != gpu_types.AttachmentLoadOpClear {
		return
	}
	s := &r.SubpassDescriptions[0]
	s.ColorAttachmentReferences[0].Layout = gpu_types.ImageLayoutGeneral
	s.InputAttachmentReferences = []RenderPassAttachmentReferenceCompiled{s.ColorAttachmentReferences[0]}
	r.SubpassDependencies = append(r.SubpassDependencies, tileIncidentDependency())
	r.opaqueTile = true
}

// Called after selectionClearPass verifies attachment and reference counts.
// Keep its ordinary no-input proof separate from this single approved read.
func opaqueTileAttachments(p *RenderPass) bool {
	r := &p.construction
	s := &r.SubpassDescriptions[0]
	a, z := &r.AttachmentDescriptions[0], &r.AttachmentDescriptions[3]
	const usage = gpu_types.ImageUsageColorAttachmentBit | gpu_types.ImageUsageInputAttachmentBit | gpu_types.ImageUsageSampledBit
	if !opaqueTileRequested || !opaqueDepthRequested || r.currentDepth || p.continuation != nil ||
		len(s.InputAttachmentReferences) != 1 || s.InputAttachmentReferences[0] != s.ColorAttachmentReferences[0] ||
		!slices.Contains(r.SubpassDependencies, tileIncidentDependency()) ||
		a.Format != gpu_types.FormatR16g16b16a16Sfloat || a.InitialLayout != gpu_types.ImageLayoutColorAttachmentOptimal ||
		a.FinalLayout != a.InitialLayout || a.Image.Aspect != gpu_types.ImageAspectColorBit ||
		a.Image.Usage&usage != usage || a.Image.Usage&^(usage|gpu_types.ImageUsageTransferSrcBit|gpu_types.ImageUsageTransferDstBit) != 0 ||
		r.AttachmentDescriptions[2].Format != gpu_types.FormatR16g16b16a16Sfloat ||
		!formatHasStencil(z.Format) || z.StencilLoadOp != gpu_types.AttachmentLoadOpClear ||
		z.StencilStoreOp != gpu_types.AttachmentStoreOpDontCare || r.ImageClears[3].Stencil != 0 || r.ImageClears[3].Depth != 1 ||
		z.InitialLayout != gpu_types.ImageLayoutDepthStencilAttachmentOptimal || z.FinalLayout != z.InitialLayout {
		return false
	}
	color := &p.textures[0]
	if len(p.drawInputs) != 1 || p.drawInputs[0].ImageView != vk.ImageView(color.View.Handle) ||
		p.drawInputs[0].Sampler != nil || p.drawInputs[0].ImageLayout != vc.ImageLayoutGeneral {
		return false
	}
	for i := range p.textures {
		t := &p.textures[i]
		img := &r.AttachmentDescriptions[i].Image
		usage, aspect := gpu_types.ImageUsageColorAttachmentBit, gpu_types.ImageAspectColorBit
		if i == 3 {
			usage, aspect = gpu_types.ImageUsageDepthStencilAttachmentBit, gpu_types.ImageAspectDepthBit
		}
		if img.MipLevels != 1 || img.LayerCount != 1 || img.Tiling != gpu_types.ImageTilingOptimal ||
			img.Usage&usage == 0 || img.Aspect != aspect ||
			t.MipLevels != 1 || t.LayerCount != 1 || !textureDescriptorReady(t) || !t.Memory.IsValid() {
			return false
		}
		for j := range i {
			other := &p.textures[j]
			if t.Image == other.Image || t.View == other.View || t.Memory == other.Memory {
				return false
			}
		}
	}
	return true
}

func opaqueTilePass(p *RenderPass) bool {
	return p != nil && p.construction.opaqueTile && selectionClearPass(p, []*RenderPass{p})
}
