// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import vg "kaijuengine.com/rendering/virtual_geometry"

// Each block is both the vertex and index buffer. writeGeometryPage rebases
// local indices to the block, so a whole run can use the same two bindings.
type webGeometryBuffer struct {
	b    *webGPU
	mesh webMesh
}

func (b *webGPU) newGeometryBuffer(size int) geometryPageBuffer {
	buf := b.device.Call("createBuffer", webDict{"size": size, "usage": 8 | 16 | 32})
	return &webGeometryBuffer{b: b, mesh: webMesh{vertices: buf, indices: buf}}
}

func (buf *webGeometryBuffer) Close() {
	buf.mesh.vertices.Call("destroy")
}

func (buf *webGeometryBuffer) upload(offset, size int, vertices []Vertex, indices []uint32) uint32 {
	b := buf.b
	if cap(b.geometryScratch) < size {
		b.geometryScratch = make([]byte, size)
	}
	data := b.geometryScratch[:size]
	first := writeGeometryPage(data, offset, vertices, indices)
	b.queue.Call("writeBuffer", buf.mesh.vertices, offset, webArray(data))
	return first
}

// Queue writes follow the preceding frame's submit. A reset can release
// blocks immediately without waiting on a browser promise or a Vulkan fence.
func (b *webGPU) beginGeometry(device *GPUDevice, settings vg.Settings) {
	p := &device.geometry
	p.frame++
	p.settings = settings
	p.streaming = GeometryStreamingStats{Frame: p.frame}
	p.shadowPages.reset()
	p.uploaded = 0
	if p.flushRequested || p.allocated > settings.MemoryBudgetMiB<<20 {
		p.discardDetail(device)
		for _, block := range p.blocks {
			block.destroy(device)
		}
		p.blocks = nil
		p.allocated = 0
	}
	p.streamPages(device, nil)
}

func (p *webPass) drawGeometry(roots *webMesh, ranges []geometryRange, k webBindingKey, debug bool) {
	if !debug {
		p.encoder.Call("setBindGroup", 0, p.b.bindGroup(k))
	}
	for _, r := range ranges {
		mesh := roots
		if block := r.page.block; block != nil {
			mesh = &block.native.(*webGeometryBuffer).mesh
		}
		p.bindMesh(mesh)
		if debug {
			var push [128]byte
			copy(push[:], webBytes(r.color[:]))
			k.push = p.b.upload(push[:])
			p.encoder.Call("setBindGroup", 0, p.b.bindGroup(k))
		}
		p.encoder.Call("drawIndexed", r.count, r.instances, r.first, 0, r.instance)
	}
}
