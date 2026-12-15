package rendering

import (
	"kaijuengine.com/rendering/gpu_types"
	"kaijuengine.com/rendering/spirv"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// The transparent accumulation subpass borrows depth first (also used by
// VFX), then color. Neither attachment is writable until composition.
var sceneInputNames = [...]string{"opaque.depth", "opaque.color"}

func sceneInputIndex(l ShaderLayout) (int, bool) {
	if l.Kind != spirv.CombinedImageSampler || l.Set != 0 || l.Count != 1 || l.Image == nil ||
		l.Image.Dim != "2D" || l.Image.Arrayed || l.Image.Multisampled {
		return 0, false
	}
	switch l.Binding {
	case 10:
		return 1, true
	case 11:
		return 0, true
	}
	return 0, false
}

// Keep sampled descriptors separate. Soft particles use the same views as
// input attachments with no sampler. Rebuild both on framebuffer recreation.
func (p *RenderPass) setSceneInputs(opaque *RenderPass) {
	clear(p.sceneInputs[:])
	if opaque == nil {
		return
	}
	for i, name := range sceneInputNames {
		if i >= len(p.drawInputs) {
			continue
		}
		in := p.drawInputs[i]
		if i == 0 && (!opaque.SupportsVFXReduction() || in.ImageLayout != vc.ImageLayoutDepthStencilReadOnlyOptimal) {
			continue
		}
		if i == 1 && in.ImageLayout != vc.ImageLayoutShaderReadOnlyOptimal {
			continue
		}
		tex, ok := opaque.findTextureByName(name)
		if !ok || !tex.Sampler.IsValid() || in.ImageView != vk.ImageView(tex.View.Handle) {
			continue
		}
		for _, a := range opaque.construction.AttachmentDescriptions {
			if a.Image.Name == name && a.Image.Usage&gpu_types.ImageUsageSampledBit != 0 {
				in.Sampler = vk.Sampler(tex.Sampler.Handle)
				p.sceneInputs[i] = in
				break
			}
		}
	}
}
