package rendering

import (
	"log/slog"

	"kaijuengine.com/rendering/gpu_types"
	vg "kaijuengine.com/rendering/virtual_geometry"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// One persistently mapped transfer arena per active swapchain slot. The
// frame fence covers both stage-0 transfers and all subsequent draws on the
// graphics queue. Do not use the recorder's own fence: the submitter only
// signals the last command's fence in each stage.
type geometryTransfer struct {
	arena   *geometryBlock
	cmd     CommandRecorder
	target  *geometryBlock
	regions []vk.BufferCopy
	warmed  bool
}

func (t *geometryTransfer) destroy(g *GPUDevice) {
	if t.cmd.buffer != vk.NullCommandBuffer {
		t.cmd.Destroy(g)
	}
	if t.arena != nil {
		t.arena.destroy(g)
	}
	*t = geometryTransfer{}
}

// Called only after the slot's render fence has completed.
func (t *geometryTransfer) recycle(g *GPUDevice, budget int) {
	if t.arena != nil && len(t.arena.mapped) > budget {
		t.arena.destroy(g)
		t.arena = nil
	}
}

// Every valid page has at most one unique vertex per index. Bound a large
// upload budget by the actual number of requests in this frame.
func geometryStagingCapacity(budget, requests int) int {
	const indices = vg.ClustersPerGroup * vg.MaxClusterTriangles * 3
	largest := geometryPageSize(indices, indices)
	if requests > budget/largest {
		return budget
	}
	return requests * largest
}

// Once a scene uses device-local detail, reserve one page in every active
// slot on its next fence. A later camera turn may stream into a slot that
// never received a page during startup.
func (t *geometryTransfer) warm(g *GPUDevice, budget int) {
	if !t.warmed && t.arena == nil {
		t.ensure(g, budget, 1)
	}
}

func (t *geometryTransfer) ensure(g *GPUDevice, budget, requests int) bool {
	t.warmed = true
	if t.regions == nil {
		t.regions = make([]vk.BufferCopy, 0, 8)
	}
	size := geometryStagingCapacity(budget, requests)
	if t.arena == nil || len(t.arena.mapped) < size {
		if t.arena != nil {
			t.arena.destroy(g)
		}
		t.arena = newGeometryBlock(g, size, gpu_types.BufferUsageTransferSrcBit)
		if t.arena == nil {
			return false
		}
	}
	if t.cmd.buffer == vk.NullCommandBuffer {
		cmd, err := NewCommandRecorder(g)
		if err != nil {
			return false
		}
		t.cmd = cmd
	}
	return true
}

func (t *geometryTransfer) begin(g *GPUDevice, budget, requests int) bool {
	if !t.ensure(g, budget, requests) {
		return false
	}
	if vk.ResetCommandBuffer(t.cmd.buffer, 0) != vulkan_const.Success ||
		vk.BeginCommandBuffer(t.cmd.buffer, &primaryBeginInfo) != vulkan_const.Success {
		slog.Warn("Could not record geometry uploads, keeping coarse geometry")
		return false
	}
	// A previous GPU-selected draw may still read an evicted range while
	// its feedback awaits a different frame fence. Order those reads before
	// overwriting the range. No data needs to be made visible to the copy.
	vk.CmdPipelineBarrier(t.cmd.buffer, vk.PipelineStageFlags(vulkan_const.PipelineStageVertexInputBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit), 0, 0, nil, 0, nil, 0, nil)
	return true
}

// Pack adjacent pages into a single region. Fragmented destinations in the
// same block still share a single vkCmdCopyBuffer call.
func (t *geometryTransfer) stage(block *geometryBlock, src, dst, size int, vertices []Vertex, indices []uint32) uint32 {
	first := writeGeometryPage(t.arena.mapped[src:src+size], dst, vertices, indices)
	if block != t.target {
		t.flush()
		t.target = block
	}
	if n := len(t.regions); n != 0 {
		prev := &t.regions[n-1]
		if prev.DstOffset+prev.Size == vk.DeviceSize(dst) && prev.SrcOffset+prev.Size == vk.DeviceSize(src) {
			prev.Size += vk.DeviceSize(size)
			return first
		}
	}
	t.regions = append(t.regions, vk.BufferCopy{SrcOffset: vk.DeviceSize(src), DstOffset: vk.DeviceSize(dst), Size: vk.DeviceSize(size)})
	return first
}

func (t *geometryTransfer) flush() {
	if len(t.regions) != 0 {
		vk.CmdCopyBuffer(t.cmd.buffer, vk.Buffer(t.arena.buffer.Handle), vk.Buffer(t.target.buffer.Handle), uint32(len(t.regions)), &t.regions[0])
		t.regions = t.regions[:0]
		t.target = nil
	}
}

var geometryTransferBarrier = vk.MemoryBarrier{
	SType:         vulkan_const.StructureTypeMemoryBarrier,
	SrcAccessMask: vk.AccessFlags(vulkan_const.AccessTransferWriteBit),
	DstAccessMask: vk.AccessFlags(vulkan_const.AccessVertexAttributeReadBit | vulkan_const.AccessIndexReadBit),
}

func (t *geometryTransfer) enqueue(g *GPUDevice) bool {
	t.flush()
	vk.CmdPipelineBarrier(t.cmd.buffer, vk.PipelineStageFlags(vulkan_const.PipelineStageTransferBit),
		vk.PipelineStageFlags(vulkan_const.PipelineStageVertexInputBit), 0, 1, &geometryTransferBarrier, 0, nil, 0, nil)
	if vk.EndCommandBuffer(t.cmd.buffer) != vulkan_const.Success {
		slog.Warn("Could not finish geometry uploads, keeping coarse geometry")
		return false
	}
	// Uploads run in stage 0 before the compiled graphics passes in stage 1.
	g.Painter.forceQueueCommand(t.cmd, true)
	return true
}

// A failed recording must never leave a selectable, uninitialized page.
// Host-visible fallback pages and earlier uploads remain valid.
func (p *geometryPool) discardStagedPages() {
	for page := range p.resident {
		if page.uploaded == p.frame && page.block.mapped == nil {
			page.block.release(page.offset, page.size)
			delete(p.resident, page)
			*page = geometryPage{}
		}
	}
	p.uploaded -= p.stagedBytes
	p.stagedBytes = 0
}
