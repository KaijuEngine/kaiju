/******************************************************************************/
/* gpu_device_drawing.go                                                      */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package rendering

import (
	"errors"
	"fmt"
	"log/slog"
	"unsafe"

	"kaijuengine.com/platform/profiler/tracing"
	"kaijuengine.com/rendering/gpu_types"
)

func (g *GPUDevice) Draw(renderPass *RenderPass, drawings []ShaderDraw, lights LightsForRender, shadows []TextureId, layerMask RenderLayerMask) {
	g.DrawView(renderPass, drawings, lights, shadows, RenderViewFrame{}, layerMask)
}

func (g *GPUDevice) DrawView(renderPass *RenderPass, drawings []ShaderDraw, lights LightsForRender, shadows []TextureId, view RenderViewFrame, layerMask RenderLayerMask) {
	defer tracing.NewRegion("GPUDevice.Draw").End()
	if renderPass == nil || !renderPass.Buffer.IsValid() {
		if renderPass != nil {
			slog.Error("skipping draw for render pass with invalid framebuffer", "renderPass", renderPass.construction.Name)
		}
		return
	}
	// Moving the final material to another pass still requires clears
	// for consumers of this pass's color, depth or shadow attachments.
	if !g.LogicalDevice.SwapChain.IsValid() {
		return
	}
	layerMask = normalizeRenderLayerMask(layerMask)
	g.drawImpl(renderPass, drawings, lights, shadows, view, layerMask)
}

func (g *GPUDevice) BlitTargets(passes []*RenderPass) {
	g.blitViewTargets(passes, RenderViewFrame{})
}

func (g *GPUDevice) blitViewTargets(passes []*RenderPass, view RenderViewFrame) {
	defer tracing.NewRegion("GPUDevice.BlitTargets").End()
	if !g.LogicalDevice.SwapChain.IsValid() {
		return
	}
	g.blitTargetsImpl(passes, view)
}

func (g *GPUDevice) BlitTargetsToRenderTarget(passes []*RenderPass, target *RenderTarget, view RenderViewFrame) {
	defer tracing.NewRegion("GPUDevice.BlitTargetsToRenderTarget").End()
	if target == nil || !g.LogicalDevice.SwapChain.IsValid() {
		return
	}
	g.blitTargetsToRenderTargetImpl(passes, target, view)
}

func (g *GPUDevice) PrepareRenderTarget(target *RenderTarget) error {
	defer tracing.NewRegion("GPUDevice.PrepareRenderTarget").End()
	if target == nil {
		return nil
	}
	return target.ensureRealized(g)
}

func (g *GPUDevice) FlushQueuedCommands() bool {
	defer tracing.NewRegion("GPUDevice.FlushQueuedCommands").End()
	return g.FlushForReadback()
}

func (g *GPUDevice) FlushForReadback() bool {
	defer tracing.NewRegion("GPUDevice.FlushForReadback").End()
	if g.FrameError() != nil {
		return false
	}
	if len(g.Painter.writtenCommands) == 0 && len(g.rvtRaster.pending) == 0 {
		return true
	}
	if !g.LogicalDevice.SwapChain.IsValid() {
		return false
	}
	return g.flushQueuedCommandsImpl()
}

// VFX and motion records use tightly packed instance attributes. Binding 1
// must match the upload even on devices with larger uniform alignment.
func (g *GPUPhysicalDevice) instanceVertexStride(shader *Shader) uintptr {
	stride := uintptr(shader.DriverData.Stride)
	vertex := shader.data.Vertex
	if isVFXVertex(vertex) || vertex == "rigid_motion.vert.spv" || vertex == "skinned_motion.vert.spv" {
		return stride
	}
	return g.PadBufferSize(stride)
}

func (g *GPUDevice) allocateInstanceStream(state *DrawInstanceViewState, frameBytes uintptr) error {
	// Keep oversized streams on dedicated buffers. A large transient UI or
	// sprite batch should not leave a giant spare slab in the arena.
	const slabBytes = 4 << 20
	if frameBytes <= slabBytes/(2*maxFramesInFlight) {
		ld := &g.LogicalDevice
		span := ld.instanceArena.reserveBlock(g, int(frameBytes)*maxFramesInFlight, true, slabBytes, &ld.instanceArenaBytes)
		if span.block != nil {
			state.instanceStream = span
			for i := range maxFramesInFlight {
				offset := uintptr(span.offset) + uintptr(i)*frameBytes
				state.instanceBuffer.buffers[i] = span.block.buffer
				state.rawData.byteMapping[i] = unsafe.Pointer(&span.block.mapped[offset])
			}
			return nil
		}
	}
	for i := range maxFramesInFlight {
		buf, mem, err := g.CreateBuffer(frameBytes,
			gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageTransferDstBit,
			gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
		if err != nil {
			return err
		}
		state.instanceBuffer.buffers[i], state.instanceBuffer.memories[i] = buf, mem
		var data unsafe.Pointer
		if err := g.MapMemory(mem, 0, GPUWholeSize, 0, &data); err != nil {
			return err
		} else if data == nil {
			return errors.New("instance buffer mapping returned nil")
		}
		state.rawData.byteMapping[i] = data
	}
	return nil
}

// Retained draws outlive their swap chain. Their sets are allocated for
// the previous image count, which can grow when an Android device rotates.
func (state *DrawInstanceViewState) missingDescriptorSlots(images int) bool {
	return state.generatedSets && images > 0 &&
		(images > len(state.descriptorSets) || !state.descriptorSets[images-1].IsValid())
}

func (g *GPUDevice) resizeBuffers(material *Material, group *DrawInstanceGroup, state *DrawInstanceViewState) error {
	defer tracing.NewRegion("GPUDevice.resizeUniformBuffer").End()
	currentCount := len(group.Instances)
	if group.spriteBatch && !group.gpuSprites {
		currentCount = group.spriteCapacity
	}
	if currentCount > 0 && (group.instanceDescriptorLayoutChanged(material, state) ||
		state.missingDescriptorSlots(len(g.LogicalDevice.SwapChain.Images))) {
		g.LogicalDevice.destroyGroupDescriptorSets(state)
		state.instanceCapacity.Reset()
	}
	if group.gpuSprites {
		if err := group.generateInstanceDriverData(g, material, state); err != nil {
			return err
		}
		if !state.descriptorSets[g.Painter.currentFrame].IsValid() {
			g.LogicalDevice.destroyGroupDescriptorSets(state)
			return errors.New("VFX graphics descriptor allocation failed")
		}
		return nil
	}
	capacity, shouldResize := state.InstanceDriverData.instanceCapacity.Next(currentCount)
	jointBytes, growJoints, err := state.jointAllocation(group.Instances, g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)
	if err != nil {
		return err
	}
	if !shouldResize && !growJoints {
		return nil
	}
	defer tracing.NewRegion("Vulkan.resizeUniformBuffer.DoResize").End()
	// The new buffers hold nothing captured yet: every slot is rewritten
	// whole, at the new stride, before it draws again.
	state.upload.invalidate()
	state.instanceCapacity.Reset()
	for i := range maxFramesInFlight {
		if state.instanceBuffer.memories[i].IsValid() && state.rawData.byteMapping[i] != nil {
			g.UnmapMemory(state.instanceBuffer.memories[i])
		}
		state.rawData.byteMapping[i] = nil
	}
	for k := range state.boundBuffers {
		nid := state.boundInstanceData[k]
		for i := range maxFramesInFlight {
			if state.boundBuffers[k].memories[i].IsValid() && nid.byteMapping[i] != nil {
				g.UnmapMemory(state.boundBuffers[k].memories[i])
			}
			nid.byteMapping[i] = nil
		}
		state.boundInstanceData[k] = nid
	}
	if state.instanceBuffer.buffers[0].IsValid() {
		g.LogicalDevice.retireInstanceStream(state)
		pd := bufferTrash{delay: maxFramesInFlight}
		for i := 0; i < maxFramesInFlight; i++ {
			pd.buffers[i] = state.instanceBuffer.buffers[i]
			pd.memories[i] = state.instanceBuffer.memories[i]
			state.instanceBuffer.buffers[i].Reset()
			state.instanceBuffer.memories[i].Reset()
			for j := range state.boundBuffers {
				nb := state.boundBuffers[j]
				pd.namedBuffers[i] = append(pd.namedBuffers[i], nb.buffers[i])
				pd.namedMemories[i] = append(pd.namedMemories[i], nb.memories[i])
				nb.buffers[i].Reset()
				nb.memories[i].Reset()
				state.boundBuffers[j] = nb
			}
		}
		g.LogicalDevice.bufferTrash.Add(pd)
	}
	if currentCount > 0 {
		if err := group.generateInstanceDriverData(g, material, state); err != nil {
			return err
		}
		iSize := g.PhysicalDevice.instanceVertexStride(material.Shader)
		if iSize == 0 || iSize < uintptr(group.instanceSize) {
			return fmt.Errorf("shader %s has instance stride %d, need %d", material.Shader.data.Name, iSize, group.instanceSize)
		}
		for _, b := range material.drawBuffers() {
			stride := b.Stride()
			if b.Binding >= len(state.boundInstanceData) || stride <= 0 || state.boundInstanceData[b.Binding].length != stride ||
				(!packedJoints(b.Binding, stride) && uint64(capacity) > uint64(g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange)/uint64(stride)) {
				return fmt.Errorf("invalid storage binding %d for %d records of %d bytes", b.Binding, capacity, stride)
			}
		}
		state.instanceBuffer.size = iSize
		if group.static != nil {
			// Only the compacted stream is bound to the GPU. Keep one small
			// CPU material template per slot for the capture/upload cache.
			for i := range state.rawData.byteMapping {
				state.rawData.byteMapping[i] = unsafe.Pointer(&make([]byte, iSize)[0])
			}
			group.AlterPadding(int(iSize))
			group.syncViewStateTemplates()
			state.rawData.padding = group.rawData.padding
			state.rawData.length = group.rawData.length
			state.InstanceDriverData.instanceCapacity.Commit(capacity)
			state.InstanceDriverData.descriptorCache.Invalidate()
			return nil
		}
		if err := g.allocateInstanceStream(state, iSize*uintptr(capacity)); err != nil {
			return err
		}
		for binding := range state.boundBuffers {
			buff := &state.boundBuffers[binding]
			if buff.stride == 0 {
				continue
			}
			nid := &state.boundInstanceData[binding]
			buff.capacity = capacity
			buff.size = uintptr(buff.stride * capacity)
			if packedJoints(binding, buff.stride) {
				buff.size = jointBytes
			}
			for j := range maxFramesInFlight {
				buff.buffers[j], buff.memories[j], err = g.CreateBuffer(buff.size,
					gpu_types.BufferUsageStorageBufferBit,
					gpu_types.MemoryPropertyHostVisibleBit|gpu_types.MemoryPropertyHostCoherentBit)
				if err != nil {
					return err
				}
				var data unsafe.Pointer
				if err = g.MapMemory(buff.memories[j], 0, buff.size, 0, &data); err != nil {
					return fmt.Errorf("map storage binding %d: %w", binding, err)
				} else if data == nil {
					return errors.New("storage buffer mapping returned nil")
				}
				nid.byteMapping[j] = data
			}
		}
		group.AlterPadding(int(iSize))
		group.syncViewStateTemplates()
		state.rawData.padding = group.rawData.padding
		state.rawData.length = group.rawData.length
	}
	state.InstanceDriverData.instanceCapacity.Commit(capacity)
	state.InstanceDriverData.descriptorCache.Invalidate()
	return nil
}
