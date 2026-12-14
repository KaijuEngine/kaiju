//go:build jungleprofile

package rendering

import (
	"fmt"
	"slices"
	"unsafe"

	"kaijuengine.com/matrix"
	vk "kaijuengine.com/rendering/vulkan"
	vc "kaijuengine.com/rendering/vulkan_const"
)

const extraJungleQueries = 2048

// JungleGeometry pairs one camera group with its selected model IDs. Models
// refers to the immutable spatially ordered source shared by all its bands.
type JungleGeometry struct {
	Mesh       *Mesh
	FirstIndex uint32
	Models     []matrix.Mat4
	IDs        []uint32
	VP         matrix.Mat4
	Late       bool
	Counts     GPUInvocationCounts
}

type jungleProfile struct {
	frames    [][]JungleGeometry
	slots     [maxFramesInFlight][]jungleDraw
	transfers staticPageTransfers
}

type jungleDraw struct {
	geometry JungleGeometry
	query    int
	dst      *[]JungleGeometry
	chunks   []jungleChunk
}

type jungleChunk struct {
	memory            staticSlice
	first, base, size uint32
}

// CaptureJungleGeometry must follow CaptureGPUTimings on the render thread.
// Copies and extra per-group queries deliberately make this a counter run.
func (g *GPUDevice) CaptureJungleGeometry(dst [][]JungleGeometry) {
	t := g.timing.Load()
	if t == nil || t.statistics == nil || len(t.capture) != len(dst) {
		panic("jungleprofile requires KAIJU_GPU_STATS=1 and matching GPU timing capture")
	}
	clear(dst)
	t.jungle.frames = dst
}

// Submitted draws retain their individual output slots until the fence.
// Don't hold all placement IDs through checkpoints or another timing sweep.
func (p *jungleProfile) endCapture() { p.frames = nil }

func (g *GPUDevice) profileJungleDraw(q *gpuDrawQueries, class gpuDrawClass, cmd vk.CommandBuffer, groups []DrawInstanceGroup, shader *Shader, push unsafe.Pointer, view RenderViewFrame, mask RenderLayerMask) bool {
	if class != earlyMasked && class != lateMasked {
		return false
	}
	t := g.timing.Load()
	p := &t.jungle
	if len(p.frames) == 0 || len(t.capture) == 0 {
		return false
	}
	frame := g.Painter.currentFrame
	// Read the raster matrices including this pose's TAA jitter.
	u := (*GlobalShaderData)(g.globalUniformsForView(view.Key()).mapped[frame])
	vp := matrix.Mat4Multiply(u.View, u.Projection)
	q.selectClass(cmd, noDrawClass)
	for i := range groups {
		group := &groups[i]
		// Close even when consecutive groups use the same material.
		q.selectClass(cmd, class)
		if q.current == noDrawClass {
			panic("jungleprofile query capacity exceeded")
		}
		g.renderInstanceRange(cmd, groups[i:i+1], shader, push, view, mask, 0, 0)
		q.selectClass(cmd, noDrawClass)
		if group.static == nil || !group.MatchesLayer(mask) || !group.IsReady() {
			continue
		}
		state := group.viewStateForView(view.Key())
		if state.visibleCount == 0 || state.geometry.culled {
			continue
		}
		if state.static == nil || !state.static.paged || !state.static.split {
			panic("jungleprofile requires paged static camera draws")
		}
		draw := jungleDraw{
			geometry: JungleGeometry{Mesh: group.Mesh, FirstIndex: group.static.firstIndex, Models: group.static.models, VP: vp, Late: class == lateMasked},
			query:    q.slot.sample.Queries - 1,
			dst:      &p.frames[len(p.frames)-len(t.capture)],
		}
		var first uint32
		for j := range state.static.chunks {
			ch := &state.static.chunks[j]
			if !ch.inactive {
				f := &ch.frames[frame]
				if f.key.direct || !ch.pages.compact {
					panic("jungleprofile requires compact indirect IDs")
				}
				// The leader owns both the count and vertex stream, even if
				// a follower uses a private command with another index count.
				if f.leader != nil {
					ch = f.leader.chunk
				}
				n := ch.pages.list.count
				memory := g.static.pages.arena.reserve(g, (1+n)*4, true)
				if memory.block == nil {
					panic("jungleprofile readback allocation failed")
				}
				p.transfers.add(ch.resident, memory.block, vk.BufferCopy{
					SrcOffset: ch.output.offset + vk.DeviceSize(ch.template.CommandOffset(0)+1)*4,
					DstOffset: memory.offset, Size: 4,
				})
				p.transfers.add(ch.resident, memory.block, vk.BufferCopy{
					SrcOffset: ch.output.offset + vk.DeviceSize(ch.template.InstanceOffset(0))*4,
					DstOffset: memory.offset + 4, Size: vk.DeviceSize(n) * 4,
				})
				b := ch.pages.src.batch
				draw.chunks = append(draw.chunks, jungleChunk{memory, first, b.Words[7], b.PlacementCount()})
			}
			first += ch.pages.src.batch.PlacementCount()
		}
		p.slots[frame] = append(p.slots[frame], draw)
	}
	return true
}

// The dispatch already barriers its compute writes for count transfers.
// Copy after the opaque pass so the same path also handles late and reused
// streams. The next dispatch waits for outstanding transfers before writing.
func (g *GPUDevice) copyJungleIDs(cmd vk.CommandBuffer) {
	t := g.timing.Load()
	if t == nil || len(t.jungle.transfers) == 0 {
		return
	}
	t.jungle.transfers.record(cmd)
	barrier := vk.MemoryBarrier{SType: vc.StructureTypeMemoryBarrier, SrcAccessMask: vk.AccessFlags(vc.AccessTransferWriteBit), DstAccessMask: vk.AccessFlags(vc.AccessHostReadBit)}
	vk.CmdPipelineBarrier(cmd, vk.PipelineStageFlags(vc.PipelineStageTransferBit), vk.PipelineStageFlags(vc.PipelineStageHostBit), 0, 1, &barrier, 0, nil, 0, nil)
}

// The high bit selects host vs device resident model storage. The remaining
// value is an absolute word offset into this chunk, not a placement number.
func (c jungleChunk) appendIDs(dst, words []uint32) []uint32 {
	for _, word := range words[1 : 1+words[0]] {
		offset := (word & 0x7fffffff) - c.base
		if offset%16 != 0 || offset/16 >= c.size {
			panic(fmt.Sprintf("invalid compact model offset %#x (base %d, size %d)", word, c.base, c.size))
		}
		dst = append(dst, c.first+offset/16)
	}
	return dst
}

func (t *gpuTimer) readJungleIDs(frame int) {
	for _, draw := range t.jungle.slots[frame] {
		if draw.query >= t.slots[frame].statistics.sample.Queries {
			panic("missing jungleprofile pipeline query")
		}
		row := draw.geometry
		row.Counts = t.statistics.counts(draw.query)
		for _, chunk := range draw.chunks {
			m := chunk.memory
			w := unsafe.Slice((*uint32)(unsafe.Pointer(&m.block.mapped[m.offset])), m.size/4)
			row.IDs = chunk.appendIDs(row.IDs, w)
			m.block.release(int(m.offset), m.size)
		}
		if len(row.IDs) == 0 && row.Counts.InputPrimitives == 0 {
			continue
		}
		// Atomic reservations have no defined leaf order.
		slices.Sort(row.IDs)
		if len(slices.Compact(row.IDs)) != len(row.IDs) {
			panic("duplicate placement in jungleprofile draw")
		}
		*draw.dst = append(*draw.dst, row)
	}
	t.jungle.slots[frame] = nil
}
