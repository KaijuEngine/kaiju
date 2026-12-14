package rendering

import (
	"kaijuengine.com/rendering/gpu_types"
	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// A cascade has one writer, either the render thread or the depth worker.
// Its indirect buffer belongs to the current fence slot. The classifier
// runs before every consumer, even when the draws were recorded first.
const shadowCommandCapacity = 3072 // one vkCmdUpdateBuffer, below 64 KiB

type shadowMultiDraw struct {
	slots                [maxFramesInFlight]staticSlice
	dst                  staticSlice
	commands             []vk.DrawIndexedIndirectCommand
	copies               staticPageTransfers
	used, batches, limit int
	runs                 []shadowRun
	draws                []shadowDraw
}

type shadowRunKey struct {
	source         vk.DescriptorSet
	geometry, ids  *geometryBlock
	tail           [2]uint32
	image          gpu_types.DescriptorImageInfo
	narrow, masked bool
}

type shadowRun struct {
	key                shadowRunKey
	material           vk.DescriptorSet
	first, last, count int
}

type shadowDraw struct {
	mesh  *MeshId
	frame *staticInstanceFrame
	next  int
}

func (m *shadowMultiDraw) begin(g *GPUDevice) {
	m.commands = m.commands[:0]
	if len(g.shadowMeshes.blocks) == 0 {
		return
	}
	dst := &m.slots[g.Painter.currentFrame]
	if dst.block == nil {
		*dst = g.static.pages.arena.reserve(g, shadowCommandCapacity*20, false)
		if dst.block == nil {
			return
		}
	}
	m.dst = *dst
	if cap(m.commands) == 0 {
		m.commands = make([]vk.DrawIndexedIndirectCommand, shadowCommandCapacity)
	}
	m.commands = m.commands[:shadowCommandCapacity]
	m.limit = int(min(shadowCommandCapacity, g.PhysicalDevice.Properties.Limits.MaxDrawIndirectCount))
}

// Only stock compact depth draws may be reordered. Their zero-stride
// attributes and both descriptor sets must be equivalent. Look back a
// bounded number of runs to group interleaved alpha textures and LODs.
func (m *shadowMultiDraw) add(key shadowRunKey, material vk.DescriptorSet, mesh *MeshId, f *staticInstanceFrame) {
	at := len(m.draws)
	m.draws = append(m.draws, shadowDraw{mesh: mesh, frame: f})
	for i := len(m.runs) - 1; i >= max(0, len(m.runs)-16); i-- {
		r := &m.runs[i]
		if r.key == key && r.count < m.limit {
			m.draws[r.last].next = at
			r.last = at
			r.count++
			return
		}
	}
	m.runs = append(m.runs, shadowRun{key, material, at, at, 1})
}

func (f *staticInstanceFrame) selectionChunk() *staticInstanceChunk {
	if f.leader != nil {
		return f.leader.chunk
	}
	return f.chunk
}

// Leave the survivor count on the GPU. A four-byte copy from the actual
// visibility leader fills each command after classification, before the
// existing transfer -> indirect barrier. A follower's header may be stale.
func (m *shadowMultiDraw) emit(r *shadowRun) vk.DeviceSize {
	start := m.dst.offset + vk.DeviceSize(m.used)*20
	for i, at := 0, r.first; i < r.count; i++ {
		d := &m.draws[at]
		src := d.frame.selectionChunk()
		countAt := src.output.offset + vk.DeviceSize(src.template.CommandOffset(0)+1)*4
		m.commands[m.used] = vk.DrawIndexedIndirectCommand{
			IndexCount: d.mesh.indexCount, FirstIndex: d.mesh.shadow.firstIndex(),
			VertexOffset:  d.mesh.shadow.vertexOffset(),
			FirstInstance: uint32(src.output.offset/4) + src.template.InstanceOffset(0),
		}
		m.copies.add(src.resident, m.dst.block, vk.BufferCopy{
			SrcOffset: countAt, DstOffset: start + vk.DeviceSize(i)*20 + 4, Size: 4,
		})
		m.used++
		at = d.next
	}
	m.batches++
	return start
}

func (m *shadowMultiDraw) flush(cmd vk.CommandBuffer, s *vulkanDrawScratch, layout vk.PipelineLayout) {
	var prev shadowRunKey
	var indexBound bool
	for i := range m.runs {
		r := &m.runs[i]
		d := &m.draws[r.first]
		mesh := vk.Buffer(r.key.geometry.buffer.Handle)
		first := uint32(0)
		if i != 0 && r.key.image == prev.image && r.key.masked == prev.masked {
			first = 1
		}
		if first == 0 || r.key.source != prev.source {
			s.pagedSets = [2]vk.DescriptorSet{r.material, r.key.source}
			vk.CmdBindDescriptorSets(cmd, vulkan_const.PipelineBindPointGraphics, layout, first, 2-first, &s.pagedSets[first], 0, nil)
		}
		indexBound = indexBound && prev.geometry == r.key.geometry && prev.narrow == r.key.narrow
		prev = r.key
		s.staticBindings(mesh, d.frame, true)
		if r.count == 1 {
			indexBound = false
			// Keep the original GPU command for an isolated mesh.
			s.offsets[0] = vk.DeviceSize(d.mesh.shadow.offset)
			vk.CmdBindIndexBuffer(cmd, mesh, vk.DeviceSize(d.mesh.shadow.index), d.mesh.shadow.indexType())
			vk.CmdBindVertexBuffers(cmd, 0, 3, &s.buffers[0], &s.offsets[0])
			d.frame.drawIndirect(cmd)
			continue
		}
		s.offsets[1] = 0
		if !indexBound {
			vk.CmdBindIndexBuffer(cmd, mesh, 0, d.mesh.shadow.indexType())
			indexBound = true
		}
		vk.CmdBindVertexBuffers(cmd, 0, 3, &s.buffers[0], &s.offsets[0])
		offset := m.emit(r)
		vk.CmdDrawIndexedIndirect(cmd, vk.Buffer(m.dst.block.buffer.Handle), offset, uint32(r.count), 20)
	}
	clear(m.runs)
	clear(m.draws)
	m.runs, m.draws = m.runs[:0], m.draws[:0]
}

func (f *staticInstanceFrame) drawIndirect(cmd vk.CommandBuffer) {
	c := f.commandFrame()
	b := c.chunk.output
	if c.leader != nil {
		b = c.header
	}
	vk.CmdDrawIndexedIndirect(cmd, vk.Buffer(b.block.buffer.Handle), b.offset+vk.DeviceSize(c.chunk.template.CommandOffset(0))*4, 1, 20)
}

func (m *shadowMultiDraw) finish(cmd vk.CommandBuffer, stats *StaticPageStats) {
	m.copies.record(cmd)
	stats.ShadowMultiBatches += m.batches
	stats.ShadowMultiCommands += m.used
	m.commands = m.commands[:0]
	m.used, m.batches = 0, 0
}
