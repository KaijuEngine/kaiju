package rendering

import (
	"encoding/binary"
	"sync"

	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

// The fragment shader hashes a packed [id:10, mip:4, y:9, x:9] into this
// fixed-size table using atomicExchange. Equal requests coalesce. Collisions
// only delay refinement, as the cache can always sample the resident tail.
const (
	virtualFeedbackBytes = 16384 * 4
	virtualFeedbackIDs   = 1023
)

type VirtualTexturePage struct{ Mip, X, Y int }

type virtualTextureStream struct {
	registered uint64
	requests   []VirtualTexturePage
}

// A slot is exclusively owned by the render thread. Only the decoded CPU
// requests cross threads. The frame fence retires the writes before reuse.
type virtualFeedbackSlot struct {
	block *geometryBlock
	cmd   CommandRecorder
	epoch uint64
	used  bool
}

type virtualFeedback struct {
	slots   [maxFramesInFlight]virtualFeedbackSlot
	mu      sync.Mutex
	streams map[uint16]*virtualTextureStream
	next    uint16
	epoch   uint64
}

func (g *GPUDevice) SupportsVirtualTextureFeedback() bool {
	return g != nil && g.LogicalDevice.backend == nil &&
		g.PhysicalDevice.Features.FragmentStoresAndAtomics &&
		g.PhysicalDevice.Properties.Limits.MaxStorageBufferRange >= virtualFeedbackBytes
}

// RegisterVirtualTexture returns zero if the caller should use CPU demand.
func (g *GPUDevice) RegisterVirtualTexture() uint16 {
	if !g.SupportsVirtualTextureFeedback() {
		return 0
	}
	f := &g.virtualFeedback
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.streams == nil {
		f.streams = make(map[uint16]*virtualTextureStream)
	}
	for range virtualFeedbackIDs {
		f.next = f.next%virtualFeedbackIDs + 1
		if f.streams[f.next] == nil {
			f.epoch++
			f.streams[f.next] = &virtualTextureStream{registered: f.epoch}
			return f.next
		}
	}
	return 0
}

func (g *GPUDevice) UnregisterVirtualTexture(id uint16) {
	f := &g.virtualFeedback
	f.mu.Lock()
	delete(f.streams, id)
	f.mu.Unlock()
}

// VirtualTextureRequests drains the latest completed demand for a texture.
func (g *GPUDevice) VirtualTextureRequests(id uint16) []VirtualTexturePage {
	f := &g.virtualFeedback
	f.mu.Lock()
	defer f.mu.Unlock()
	if stream := f.streams[id]; stream != nil {
		requests := stream.requests
		stream.requests = nil
		return requests
	}
	return nil
}

func (g *GPUDevice) feedbackBuffer(frame int) *geometryBlock {
	if !g.SupportsVirtualTextureFeedback() {
		return nil
	}
	f := &g.virtualFeedback
	slot := &f.slots[frame]
	if slot.block == nil {
		block := newGeometryBlock(g, virtualFeedbackBytes, gpu_types.BufferUsageStorageBufferBit)
		if block == nil {
			return nil
		}
		cmd, err := NewCommandRecorder(g)
		if err != nil {
			block.destroy(g)
			return nil
		}
		slot.block, slot.cmd = block, cmd
		clear(block.mapped)
	}
	if !slot.used {
		f.mu.Lock()
		slot.epoch = f.epoch
		f.mu.Unlock()
		slot.used = true
	}
	return slot.block
}

func (g *GPUDevice) queueVirtualFeedbackBarrier(frame int) {
	slot := &g.virtualFeedback.slots[frame]
	if !slot.used {
		return
	}
	slot.cmd.Begin()
	barrier := vk.MemoryBarrier{
		SType:         vc.StructureTypeMemoryBarrier,
		SrcAccessMask: vk.AccessFlags(vc.AccessShaderWriteBit),
		DstAccessMask: vk.AccessFlags(vc.AccessHostReadBit),
	}
	vk.CmdPipelineBarrier(slot.cmd.buffer, vk.PipelineStageFlags(vc.PipelineStageFragmentShaderBit),
		vk.PipelineStageFlags(vc.PipelineStageHostBit), 0, 1, &barrier, 0, nil, 0, nil)
	slot.cmd.End()
	g.Painter.forceQueueCommand(slot.cmd, false)
}

func (g *GPUDevice) collectVirtualFeedback(frame int) {
	f := &g.virtualFeedback
	slot := &f.slots[frame]
	if !slot.used {
		return
	}
	slot.used = false
	data := slot.block.mapped
	var seen [virtualFeedbackIDs + 1]bool
	f.mu.Lock()
	for i := 0; i < len(data); i += 4 {
		word := binary.LittleEndian.Uint32(data[i:])
		if word == 0 {
			continue
		}
		id := uint16(word >> 22)
		stream := f.streams[id]
		// A freed ID may have been reassigned while this frame was in flight.
		if stream == nil || stream.registered > slot.epoch {
			continue
		}
		if !seen[id] {
			stream.requests = stream.requests[:0]
			seen[id] = true
		}
		stream.requests = append(stream.requests, VirtualTexturePage{
			Mip: int(word>>18) & 15, X: int(word) & 511, Y: int(word>>9) & 511,
		})
	}
	f.mu.Unlock()
	clear(data)
}

func (g *GPUDevice) destroyVirtualFeedback() {
	for i := range g.virtualFeedback.slots {
		slot := &g.virtualFeedback.slots[i]
		if slot.block != nil {
			slot.block.destroy(g)
			slot.cmd.Destroy(g)
			*slot = virtualFeedbackSlot{}
		}
	}
}
