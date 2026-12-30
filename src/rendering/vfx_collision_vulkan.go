package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
	"kaijuengine.com/vfx"
)

// Use the two spare components of each GPUStyle. Style 0 already holds
// the lifetime range. No extra descriptors or upload for primitive contacts.
// See vfx_collision.glsl and vfx_depth.glsl for the std430 offsets.
func (h *vfxLayerHeader) packCollision(c vfx.Collision) {
	var kind, bounce matrix.Float
	a := c.HalfExtents
	switch c.Shape {
	case "plane":
		kind, a = 1, c.Normal
		if a == (matrix.Vec3{}) {
			a = matrix.Vec3Up()
		}
	case "sphere":
		kind = 2
	case "box":
		kind = 3
	}
	if c.Response == "bounce" {
		bounce = 1
	}
	h.curve[1].Reserved = [2]float32{float32(kind), float32(bounce)}
	h.curve[2].Reserved = [2]float32{float32(c.Restitution), float32(1 - c.Friction)}
	h.curve[3].Reserved = [2]float32{float32(c.Center[0]), float32(c.Center[1])}
	h.curve[4].Reserved = [2]float32{float32(c.Center[2]), float32(c.Radius)}
	h.curve[5].Reserved = [2]float32{float32(a[0]), float32(a[1])}
	h.curve[6].Reserved = [2]float32{float32(a[2]), 0}
}

func (g *GPUDevice) vfxDepthTexture() *Texture {
	r := g.LogicalDevice.renderPassCache["opaque"]
	if !r.SupportsVFXReduction() {
		return nil
	}
	tex, ok := r.findTextureByName("opaque.depth")
	if !ok || !tex.TextureId.IsValid() || !tex.Sampler.IsValid() || !tex.View.IsValid() {
		return nil
	}
	return tex
}

// Refresh the borrowed image on every fenced write. Resizing the viewport
// can replace opaque.depth independently of an effect's simulation storage.
func (c *vfxCompute) bindVFXDepth(g *GPUDevice, view RenderViewFrame, set vk.DescriptorSet, words []uint32) error {
	tex := g.vfxDepthTexture()
	u := g.globalUniformsForView(view.Key())
	frame := g.Painter.currentFrame
	if tex == nil || u == nil || u.mapped[frame] == nil {
		return errors.New("VFX depth collision needs sampleable opaque depth and camera uniforms")
	}
	globals := (*GlobalShaderData)(u.mapped[frame])
	vp := matrix.Mat4Multiply(globals.View, globals.Projection)
	h := (*vfxLayerHeader)(unsafe.Pointer(unsafe.SliceData(words)))
	for i := range 8 {
		h.curve[7+i].Reserved = [2]float32{float32(vp[2*i]), float32(vp[2*i+1])}
	}
	// Match the viewport used to rasterize this projection. A pane's
	// display size can differ from both the attachment and raster sizes.
	w, height := tex.Width, tex.Height
	if u.temporal.upscaling() {
		w, height = u.temporal.rasterSize()
	}
	if g.reversedZ {
		w = -w // vfx_depth.glsl: signed width selects reversed depth.
	}
	h.curve[15].Reserved = [2]float32{float32(w), float32(height)}
	batch := &g.Painter.drawScratch.descriptors
	batch.addImages(set, 3, vc.DescriptorTypeCombinedImageSampler, 1)[0] =
		imageInfoVk(vk.ImageView(tex.View.Handle), vk.Sampler(tex.Sampler.Handle))
	aspects := vk.ImageAspectFlags(vc.ImageAspectDepthBit)
	if formatHasStencil(tex.Format) {
		aspects |= vk.ImageAspectFlags(vc.ImageAspectStencilBit)
	}
	c.depth = vk.ImageMemoryBarrier{
		SType: vc.StructureTypeImageMemoryBarrier, Image: vk.Image(tex.Image.Handle),
		SrcQueueFamilyIndex: vc.QueueFamilyIgnored, DstQueueFamilyIndex: vc.QueueFamilyIgnored,
		SubresourceRange: vk.ImageSubresourceRange{AspectMask: aspects, LevelCount: 1, LayerCount: 1},
		OldLayout:        vc.ImageLayoutDepthStencilAttachmentOptimal, NewLayout: vc.ImageLayoutShaderReadOnlyOptimal,
		SrcAccessMask: vk.AccessFlags(vc.AccessDepthStencilAttachmentReadBit | vc.AccessDepthStencilAttachmentWriteBit | vc.AccessInputAttachmentReadBit),
		DstAccessMask: vk.AccessFlags(vc.AccessShaderReadBit),
	}
	return nil
}

// One transition pair around all compute jobs for this pass. Opaque depth
// is restored before the next graphics pass loads it as an attachment.
func (c *vfxCompute) transitionDepth(cmd vk.CommandBuffer, read bool) {
	src := vk.PipelineStageFlags(vc.PipelineStageEarlyFragmentTestsBit | vc.PipelineStageLateFragmentTestsBit | vc.PipelineStageFragmentShaderBit)
	dst := vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
	b := &c.depth
	if !read {
		src, dst = dst, src
		b.OldLayout, b.NewLayout = b.NewLayout, b.OldLayout
		b.SrcAccessMask, b.DstAccessMask = b.DstAccessMask, b.SrcAccessMask
	}
	vk.CmdPipelineBarrier(cmd, src, dst, 0, 0, nil, 0, nil, 1, b)
}
