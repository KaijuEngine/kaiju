package rendering

import (
	"log/slog"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type rigidMotionInstance struct {
	model, previousMVP matrix.Mat4
}

// Keep each upload alive until its frame fence signals. Views share the
// attachment in queue order, but their uploads must not alias one another.
func (g *GPUDevice) motionUpload(slots *[maxFramesInFlight]*geometryBlock, size int, usage gpu_types.BufferUsageFlags) *geometryBlock {
	frame := g.Painter.currentFrame
	slot := slots[frame]
	if slot == nil || slot.capacity < size {
		capacity := max(4096, size)
		if slot != nil {
			capacity = max(capacity, 2*slot.capacity)
		}
		b := allocateGeometryBlock(g, capacity, usage,
			gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
		if b == nil {
			return nil
		}
		if slot != nil {
			g.LogicalDevice.retireGeometryBlock(slot)
		}
		slot = b
		slots[frame] = b
	}
	return slot
}

func (t *gpuTemporal) uploadRigidMotion(g *GPUDevice) *geometryBlock {
	draws := t.rigid.draws
	size := len(draws) * int(unsafe.Sizeof(rigidMotionInstance{}))
	slot := g.motionUpload(&t.rigidInstances, size, gpu_types.BufferUsageVertexBufferBit)
	if slot == nil {
		return nil
	}
	dst := unsafe.Slice((*rigidMotionInstance)(unsafe.Pointer(&slot.mapped[0])), len(draws))
	for i := range draws {
		d := &draws[i]
		dst[i] = rigidMotionInstance{model: d.current}
		if !d.fresh {
			dst[i].previousMVP = matrix.Mat4Multiply(d.previous, t.push.previous)
		}
	}
	return slot
}

func (t *gpuTemporal) drawRigidMotion(g *GPUDevice, view RenderViewFrame, u *GlobalShaderData) {
	if t.push.valid == 0 || !t.rigid.hasChanges() {
		return
	}
	// Even a pure departure needs depth rejection on newly exposed pixels.
	// If the optional pass is unavailable, restart history for this frame.
	if t.rigid.custom.invalid {
		t.push.valid = 0
		return
	}
	if len(t.rigid.draws) > 0 || len(t.rigid.skin.draws) > 0 || len(t.rigid.custom.draws) > 0 {
		t.rigidTexture = t.recordRigidMotion(g, view, u)
		if t.rigidTexture == nil {
			t.push.valid = 0
			return
		}
	}
	// Mode 3 keeps the stationary camera's pixel grid on the background.
	t.push.valid |= 1
	if u.SceneSky[3] > 0 {
		u.SceneSky[3] = 2
	}
}

func (g *GPUDevice) motionMaterial(name string) *Material {
	mat, err := g.Painter.caches.MaterialCache().Material(name)
	if err != nil {
		slog.Warn("unable to load motion material", "name", name, "error", err)
		return nil
	}
	if mat.Shader != nil && !mat.Shader.RenderId.graphicsPipeline.IsValid() {
		g.Painter.caches.ShaderCache().CreatePending()
	}
	r := mat.renderPass
	if r == nil || !r.Buffer.IsValid() || len(r.textures) == 0 || mat.Shader == nil || !mat.Shader.RenderId.graphicsPipeline.IsValid() {
		return nil
	}
	return mat
}

func (t *gpuTemporal) recordRigidMotion(g *GPUDevice, view RenderViewFrame, u *GlobalShaderData) *Texture {
	opaque := g.LogicalDevice.renderPassCache["opaque"]
	depth := false
	for _, a := range opaque.construction.AttachmentDescriptions {
		if a.Image.Name == "opaque.depth" && a.storedOpaqueDepth() {
			depth = true
			break
		}
	}
	if !depth {
		return nil
	}
	// Prepare all batches before clearing the shared motion attachment.
	var r *RenderPass
	var rigid, skin *Material
	var rigidData, skinData *geometryBlock
	draws, skins := t.rigid.draws, t.rigid.skin.draws
	if len(draws) > 0 {
		rigid = g.motionMaterial("rigid_motion.material")
		if rigid == nil {
			return nil
		}
		rigidData = t.uploadRigidMotion(g)
		if rigidData == nil {
			return nil
		}
		r = rigid.renderPass
	}
	if len(skins) > 0 {
		skin = g.motionMaterial("skinned_motion.material")
		if skin == nil || (r != nil && r != skin.renderPass) {
			return nil
		}
		skinData = t.uploadSkinnedMotion(g, skin)
		if skinData == nil {
			return nil
		}
		r = skin.renderPass
	}
	if len(t.rigid.custom.batches) != 0 {
		r = t.prepareShaderMotion(g, view, r)
		if r == nil {
			return nil
		}
	}
	if view.Target() != nil {
		if err := r.useViewCommandSet(g, g.Painter.currentFrame); err != nil {
			return nil
		}
		defer r.useDefaultCommandSet()
	} else {
		r.useDefaultCommandSet()
	}
	scratch := &g.Painter.drawScratch
	scratch.begin(0, len(r.construction.ImageClears))
	r.beginNextSubpass(g, vk.Extent2D{Width: uint32(t.width), Height: uint32(t.height)}, scratch.clears, nil)
	cmd := r.activeSecondaryCommand().buffer
	drawBatch := func(mat *Material, b *geometryBlock, offset vk.DeviceSize, n int, meshAt func(int) *Mesh) {
		id := &mat.Shader.RenderId
		vk.CmdBindPipeline(cmd, vc.PipelineBindPointGraphics, vk.Pipeline(id.graphicsPipeline.Handle))
		if mat == skin {
			vk.CmdBindDescriptorSets(cmd, vc.PipelineBindPointGraphics, vk.PipelineLayout(id.pipelineLayout.Handle), 0, 1, &t.skin.set, 0, nil)
		}
		push := [2]matrix.Mat4{u.View, u.Projection}
		vk.CmdPushConstants(cmd, vk.PipelineLayout(id.pipelineLayout.Handle), vk.ShaderStageFlags(vc.ShaderStageVertexBit), 0, uint32(unsafe.Sizeof(push)), unsafe.Pointer(&push))
		for i := 0; i < n; {
			m := meshAt(i)
			end := i + 1
			for end < n && meshAt(end) == m {
				end++
			}
			mesh := &m.MeshId
			scratch.buffers[0], scratch.buffers[1] = vk.Buffer(mesh.vertexBuffer.Handle), vk.Buffer(b.buffer.Handle)
			scratch.offsets[0], scratch.offsets[1] = 0, offset
			vk.CmdBindVertexBuffers(cmd, 0, 2, &scratch.buffers[0], &scratch.offsets[0])
			vk.CmdBindIndexBuffer(cmd, vk.Buffer(mesh.indexBuffer.Handle), 0, vc.IndexTypeUint32)
			vk.CmdDrawIndexed(cmd, mesh.indexCount, uint32(end-i), 0, 0, uint32(i))
			i = end
		}
	}
	if rigid != nil {
		drawBatch(rigid, rigidData, 0, len(draws), func(i int) *Mesh { return draws[i].mesh })
	}
	if skin != nil {
		drawBatch(skin, skinData, vk.DeviceSize(len(skins)*jointHeaderSize), len(skins), func(i int) *Mesh { return skins[i].mesh })
	}
	t.drawShaderMotion(cmd, g.Painter.currentFrame)
	r.ExecuteSecondaryCommands()
	r.endSubpasses(g, view)
	g.Painter.forceQueueCommand(*r.activePrimaryCommand(), false)
	return &r.textures[0]
}
