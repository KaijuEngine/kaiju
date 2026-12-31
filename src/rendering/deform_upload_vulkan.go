package rendering

import (
	"log/slog"
	"math"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

type deformUpload struct {
	mesh  *Mesh
	verts []Vertex
}

// Mesh cache drains precede ReadyFrame and can also happen without a
// presentation. Retire command buffers by their own fences, independently
// of the swapchain. Never overwrite vertices from the host while an older
// submission can still read them for the opaque or motion pass.
type deformUploadQueue struct {
	morphShader *Shader
	packed      []gpuVertex // scratch for narrowing CPU vertices before vkCmdUpdateBuffer
	pending     []deformUpload
	slots       [maxFramesInFlight]CommandRecorder
	next        int
}

func (q *deformUploadQueue) destroy(g *GPUDevice) {
	for i := range q.slots {
		if q.slots[i].buffer != vk.NullCommandBuffer {
			q.slots[i].Destroy(g)
		}
	}
	if q.morphShader != nil {
		g.destroyShaderHandleImpl(q.morphShader.RenderId)
	}
	*q = deformUploadQueue{}
}

func (q *deformUploadQueue) submit(g *GPUDevice, updates []deformUpload) {
	cmd := &q.slots[q.next]
	if cmd.buffer == vk.NullCommandBuffer {
		var err error
		*cmd, err = NewCommandRecorder(g)
		if err != nil {
			slog.Error("failed to create vertex upload commands", "error", err)
			return
		}
	} else {
		device := vk.Device(g.LogicalDevice.Handle)
		if res := vk.WaitForFences(device, 1, &cmd.fence, vc.True, math.MaxUint64); res != vc.Success {
			slog.Error("failed to retire vertex upload", "result", res)
			return
		}
		if res := vk.ResetFences(device, 1, &cmd.fence); res != vc.Success {
			slog.Error("failed to reset vertex upload fence", "result", res)
			return
		}
	}
	// A failed recording cannot signal this slot's fence. Drop it so
	// the next upload creates a new recorder instead of waiting forever.
	discard := func() {
		cmd.Destroy(g)
		*cmd = CommandRecorder{}
	}
	if cmd.fence == vk.Fence(vk.NullHandle) || vk.ResetCommandBuffer(cmd.buffer, 0) != vc.Success ||
		vk.BeginCommandBuffer(cmd.buffer, &primaryBeginInfo) != vc.Success {
		slog.Error("failed to begin vertex upload commands")
		discard()
		return
	}
	all, transfer := vk.PipelineStageFlags(vc.PipelineStageAllCommandsBit), vk.PipelineStageFlags(vc.PipelineStageTransferBit)
	writes := vk.AccessFlags(vc.AccessTransferWriteBit)
	for _, u := range updates {
		if u.verts == nil && u.mesh.MeshId.morph != nil {
			transfer |= vk.PipelineStageFlags(vc.PipelineStageComputeShaderBit)
			writes |= vk.AccessFlags(vc.AccessShaderWriteBit)
			break
		}
	}
	// Order earlier vertex fetches and copies before overwriting the mesh.
	vk.CmdPipelineBarrier(cmd.buffer, all, transfer, 0, 0, nil, 0, nil, 0, nil)
	for _, u := range updates {
		if gpu := u.mesh.MeshId.morph; gpu != nil && u.verts == nil {
			gpu.record(cmd.buffer, q.morphShader, u.mesh)
			continue
		}
		dst := vk.Buffer(u.mesh.MeshId.vertexBuffer.Handle)
		// vkCmdUpdateBuffer copies the source during recording, in 4-byte
		// units with a maximum of 64 KiB per command.
		const chunk = 64 << 10
		verts := q.packVertices(u.verts)
		size := len(verts) * geometryStride
		for off := 0; off < size; off += chunk {
			src := (*uint32)(unsafe.Add(unsafe.Pointer(&verts[0]), off))
			vk.CmdUpdateBuffer(cmd.buffer, dst, vk.DeviceSize(off), vk.DeviceSize(min(chunk, size-off)), src)
		}
	}
	barrier := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier,
		SrcAccessMask: writes, DstAccessMask: vk.AccessFlags(vc.AccessMemoryReadBit | vc.AccessTransferWriteBit)}
	vk.CmdPipelineBarrier(cmd.buffer, transfer, all, 0, 1, &barrier, 0, nil, 0, nil)
	if res := vk.EndCommandBuffer(cmd.buffer); res != vc.Success {
		slog.Error("failed to record vertex uploads", "result", res)
		discard()
		return
	}
	info := vk.SubmitInfo{SType: vc.StructureTypeSubmitInfo, CommandBufferCount: 1, PCommandBuffers: &cmd.buffer}
	if res := vk.QueueSubmit(vk.Queue(g.LogicalDevice.graphicsQueue), 1, &info, cmd.fence); res != vc.Success {
		slog.Error("failed to submit vertex uploads", "result", res)
		discard()
		return
	}
	q.next = (q.next + 1) % len(q.slots)
	for _, u := range updates {
		if u.verts == nil && u.mesh.MeshId.morph != nil {
			g.morphComplete(u.mesh)
		} else {
			g.vertexUploadComplete(u.mesh, u.verts)
		}
	}
}
