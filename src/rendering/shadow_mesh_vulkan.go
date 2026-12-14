package rendering

import (
	"os"
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/gpu_types"
)

// The two bindings for a multi-draw start at byte zero of the same block.
// Keep indices local to each mesh, even for vertices beyond the 16-bit
// range of the block. VertexOffset rebases the fetched index in hardware.
const (
	shadowStride     = int(unsafe.Sizeof(shadowVertex{}))
	shadowAlignment  = 16 * shadowStride // whole vertices on 128-byte cache lines
	shadowBlockBytes = 8 << 20
)

func (l shadowLayout) firstIndex() uint32 {
	if l.narrow {
		return uint32(l.index / 2)
	}
	return uint32(l.index / 4)
}

func (l shadowLayout) vertexOffset() int32 { return int32(l.offset / uintptr(shadowStride)) }

func (l shadowLayout) spanSize() int {
	return (int(l.bytes) + shadowAlignment - 1) / shadowAlignment * shadowAlignment
}

// Use the geometry allocator, but keep immutable shadow ranges separate
// from the evictable virtual geometry pool. Reserve offset zero as the
// disabled-stream sentinel, just as for the original camera buffer tail.
type shadowMeshPool struct {
	blocks []*geometryBlock
}

func (p *shadowMeshPool) reserve(g *GPUDevice, s shadowStream, indices []uint32, count int) (shadowStream, shadowLayout) {
	f := &g.PhysicalDevice.Features
	if f.MultiDrawIndirect && f.DrawIndirectFirstInstance && g.PhysicalDevice.Properties.Limits.MaxDrawIndirectCount > 1 &&
		len(s.vertices) > 0 && len(indices) > 0 && os.Getenv("KAIJU_SHADOW_MDI") == "1" {
		shared := s
		if len(shared.indices) == 0 {
			// Unwelded tails previously borrowed the camera index buffer.
			// A draw batch needs these indices in the shared binding too.
			for _, id := range indices {
				if id >= uint32(len(s.vertices)) {
					return s, s.layout(count)
				}
			}
			shared.indices = indices
		}
		l := shared.layout(count)
		if l.spanSize() <= shadowBlockBytes-shadowAlignment && p.allocate(g, &l) {
			return shared, l
		}
	}
	return s, s.layout(count)
}

func (p *shadowMeshPool) allocate(g *GPUDevice, l *shadowLayout) bool {
	size := l.spanSize()
	for _, b := range p.blocks {
		if start, ok := b.allocate(size); ok {
			l.place(b, start)
			return true
		}
	}
	const usage = gpu_types.BufferUsageTransferDstBit | gpu_types.BufferUsageVertexBufferBit | gpu_types.BufferUsageIndexBufferBit
	b := allocateGeometryBlock(g, shadowBlockBytes, usage, gpu_types.MemoryPropertyDeviceLocalBit)
	if b == nil {
		return false
	}
	b.free[0] = geometrySpan{shadowAlignment, b.capacity - shadowAlignment}
	p.blocks = append(p.blocks, b)
	start, _ := b.allocate(size)
	l.place(b, start)
	return true
}

func (l *shadowLayout) place(b *geometryBlock, start int) {
	l.block = b
	l.index = uintptr(start) + (l.index - l.offset)
	l.offset = uintptr(start)
}

// Called after the mesh's existing device wait, or on failed upload before
// the range was submitted. No outstanding draw can still read this range.
func (p *shadowMeshPool) release(g *GPUDevice, l shadowLayout) {
	b := l.block
	if b == nil {
		return
	}
	b.release(int(l.offset), l.spanSize())
	if len(b.free) == 1 && b.free[0].size == b.capacity-shadowAlignment {
		i := slices.Index(p.blocks, b)
		p.blocks = slices.Delete(p.blocks, i, i+1)
		b.destroy(g)
	}
}

func (p *shadowMeshPool) destroy(g *GPUDevice) {
	for _, b := range p.blocks {
		b.destroy(g)
	}
	p.blocks = nil
}
