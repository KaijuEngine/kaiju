// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"strings"

	"kaijuengine.com/rendering/gpu_enums"
	"kaijuengine.com/rendering/gpu_types"
)

// selectionClearPass proves the scene position attachment starts with no
// selection and has just one producer in this view. The caller must also
// verify the recorded draw extent, no continuation and every fragment writer.
func selectionClearPass(p *RenderPass, passes []*RenderPass) bool {
	if p == nil || p.Handle == nil || !p.Buffer.IsValid() || len(p.subpasses) != 0 {
		return false
	}
	r := &p.construction
	if r.Name != "opaque" || r.SkipCombine || r.Width != 0 || r.Height != 0 ||
		len(r.SubpassDescriptions) != 1 || len(r.Subpass) != 0 ||
		len(r.AttachmentDescriptions) != 4 || len(r.ImageClears) != 4 || len(p.textures) != 4 {
		return false
	}
	s := &r.SubpassDescriptions[0]
	if s.PipelineBindPoint != gpu_enums.PipelineBindPointGraphics || len(s.ColorAttachmentReferences) != 3 ||
		len(s.ResolveAttachments)+len(s.PreserveAttachments) != 0 ||
		len(s.DepthStencilAttachment) != 1 || s.DepthStencilAttachment[0].Attachment != 3 ||
		s.DepthStencilAttachment[0].Layout != gpu_types.ImageLayoutDepthStencilAttachmentOptimal {
		return false
	}
	if r.opaqueTile {
		if !opaqueTileAttachments(p) {
			return false
		}
	} else if len(s.InputAttachmentReferences) != 0 {
		return false
	}
	for i, ref := range s.ColorAttachmentReferences {
		layout := gpu_types.ImageLayoutColorAttachmentOptimal
		if r.opaqueTile && i == 0 {
			layout = gpu_types.ImageLayoutGeneral
		}
		if ref.Attachment != uint32(i) || ref.Layout != layout {
			return false
		}
	}
	pos := &p.textures[1]
	for i, name := range [...]string{"opaque.color", "opaque.position", "opaque.normal", "opaque.depth"} {
		a, t := &r.AttachmentDescriptions[i], &p.textures[i]
		if a.Image.Name != name || t.Key != name || a.Image.ExistingImage != "" || a.Image.IsInvalid() ||
			a.LoadOp != gpu_types.AttachmentLoadOpClear || a.StoreOp != gpu_types.AttachmentStoreOpStore ||
			a.Samples != gpu_types.SampleCount1Bit || a.Format != t.Format || a.Samples != t.Samples ||
			t.Width != pos.Width || t.Height != pos.Height || r.ImageClears[i].IsDepth != (i == 3) {
			return false
		}
	}
	a := &r.AttachmentDescriptions[1]
	const usage = gpu_types.ImageUsageSampledBit | gpu_types.ImageUsageColorAttachmentBit
	if r.ImageClears[1].A != 0 || a.Format != gpu_types.FormatR32g32b32a32Sfloat ||
		a.InitialLayout != gpu_types.ImageLayoutColorAttachmentOptimal || a.FinalLayout != a.InitialLayout ||
		a.Image.Aspect != gpu_types.ImageAspectColorBit || a.Image.Usage&usage != usage ||
		a.Image.Usage&^(usage|gpu_types.ImageUsageTransferSrcBit) != 0 ||
		a.Image.MipLevels != 1 || a.Image.LayerCount != 1 || pos.MipLevels != 1 || pos.LayerCount != 1 ||
		pos.Width <= 0 || pos.Height <= 0 || !textureDescriptorReady(pos) || !pos.Memory.IsValid() {
		return false
	}

	// Passes omitted from combine can still write a borrowed attachment.
	// Inspect both the import names and the realized resources.
	found := false
	for _, other := range passes {
		if other == nil || other.construction.Name == "editor_selection" {
			return false
		}
		if other == p {
			if found {
				return false
			}
			found = true
		} else if other.construction.Name == "opaque" || other.Buffer == p.Buffer {
			return false
		}
		for i := range other.construction.AttachmentDescriptions {
			img := &other.construction.AttachmentDescriptions[i].Image
			if other == p && i == 1 {
				continue
			}
			if strings.HasSuffix(img.Name, ".position") || strings.HasSuffix(img.ExistingImage, ".position") {
				return false
			}
		}
		for i := range other.textures {
			t := &other.textures[i]
			if other == p && i == 1 {
				continue
			}
			if strings.HasSuffix(t.Key, ".position") || t.Image == pos.Image || t.View == pos.View || t.Memory == pos.Memory {
				return false
			}
		}
	}
	return found
}
