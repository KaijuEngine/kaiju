// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"errors"
	"strings"
	"unsafe"

	"kaijuengine.com/matrix"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// Virtual geometry is static. The browser's lit material uses a derivative
// tangent frame, so the common path needs just four full-precision attributes.
type webStaticVertex struct {
	position, normal [3]float32
	uv               [2]float32
	color            matrix.Color
}

const webStaticStride = int(unsafe.Sizeof(webStaticVertex{}))

func webStaticLayout() webDict {
	return webDict{"arrayStride": webStaticStride, "attributes": []any{
		webDict{"shaderLocation": 0, "offset": 0, "format": "float32x3"},
		webDict{"shaderLocation": 1, "offset": 12, "format": "float32x3"},
		webDict{"shaderLocation": 3, "offset": 24, "format": "float32x2"},
		webDict{"shaderLocation": 4, "offset": 32, "format": "float32x4"},
	}}
}

// Specialize only the engine's linked input declaration. Varyings may
// independently use the same locations. Unknown layouts and shaders reading
// the omitted fields keep the complete vertex stream.
func webStaticShader(code string) (string, bool) {
	// The rest of the bindings can differ across exported SDK versions.
	const start = "struct Mesh {"
	_, tail, _ := strings.Cut(webMeshBindings, start)
	fields, _, _ := strings.Cut(tail, "}")
	decl := start + fields + "}"
	if !strings.Contains(code, decl) {
		return code, false
	}
	// A period ending a WGSL comment is not member access. In particular,
	// consecutive lines of documentation must not force the original mesh.
	for rest := code; ; {
		i := strings.IndexAny(rest, "./")
		if i < 0 {
			break
		}
		if rest[i] == '/' {
			rest = rest[i+1:]
			if strings.HasPrefix(rest, "*") {
				// Nested block comments require a full lexer. Stay conservative.
				return code, false
			}
			if strings.HasPrefix(rest, "/") {
				end := strings.IndexAny(rest, "\r\n")
				if end < 0 {
					break
				}
				rest = rest[end:]
			}
			continue
		}
		rest = strings.TrimLeft(rest[i+1:], " \t\n\r")
		if strings.HasPrefix(rest, "tangent") || strings.HasPrefix(rest, "morph") ||
			strings.HasPrefix(rest, "joints") || strings.HasPrefix(rest, "weights") ||
			strings.HasPrefix(rest, "/*") || strings.HasPrefix(rest, "//") {
			return code, false
		}
	}
	const inputs = `struct Mesh {
    @location(0) position: vec3f,
    @location(1) normal: vec3f,
    @location(3) uv: vec2f,
    @location(4) color: vec4f,
}`
	return strings.Replace(code, decl, inputs, 1), true
}

func (b *webGPU) staticVertices(vertices []Vertex, indices []uint32, base int) []byte {
	n := len(vertices) * webStaticStride
	size := n + len(indices)*4
	if cap(b.geometryScratch) < size {
		b.geometryScratch = make([]byte, size)
	}
	data := b.geometryScratch[:size]
	out := unsafe.Slice((*webStaticVertex)(unsafe.Pointer(unsafe.SliceData(data))), len(vertices))
	for i := range vertices {
		v := &vertices[i]
		out[i] = webStaticVertex{
			position: [3]float32{float32(v.Position[0]), float32(v.Position[1]), float32(v.Position[2])},
			normal:   [3]float32{float32(v.Normal[0]), float32(v.Normal[1]), float32(v.Normal[2])},
			uv:       [2]float32{float32(v.UV0[0]), float32(v.UV0[1])},
			color:    v.Color,
		}
	}
	idx := unsafe.Slice((*uint32)(unsafe.Pointer(unsafe.SliceData(data[n:]))), len(indices))
	for i, j := range indices {
		idx[i] = uint32(base) + j
	}
	return data
}

// Exceptional materials use the same complete mesh as GeometryOriginal.
// Local shadow passes do not have a view or a geometry selector.
func (b *webGPU) originalMesh(m *Mesh) (*Mesh, error) {
	a := m.virtual
	if a.original == nil {
		if !a.ensureSource() {
			return nil, errors.New("WebGPU: shader requires original virtual geometry attributes")
		}
		full := NewMesh(m.key, a.vertices, a.indices)
		if err := b.uploadMesh(full, a.vertices, a.indices); err != nil {
			return nil, err
		}
		full.clearPendingVertices()
		a.original = full
	}
	return a.original, nil
}

// Each block is both the vertex and index buffer. The upload rebases
// local indices to the block, so a whole run can use the same two bindings.
type webGeometryBuffer struct {
	b    *webGPU
	mesh webMesh
}

func (b *webGPU) newGeometryBuffer(size int) geometryPageBuffer {
	buf := b.device.Call("createBuffer", webDict{"size": size, "usage": 8 | 16 | 32})
	return &webGeometryBuffer{b: b, mesh: webMesh{vertices: buf, indices: buf, compact: true}}
}

func (buf *webGeometryBuffer) Close() {
	buf.mesh.vertices.Call("destroy")
}

func (buf *webGeometryBuffer) upload(offset, size int, vertices []Vertex, indices []uint32) uint32 {
	b := buf.b
	// The common allocator reserves 108 bytes per vertex. Align the start
	// to our 48-byte stride within that allocation. Even a one-vertex page
	// has more than enough room for the padding and its original indices.
	base := (offset + webStaticStride - 1) / webStaticStride
	data := b.staticVertices(vertices, indices, base)
	buf.mesh.revision++
	b.queue.Call("writeBuffer", buf.mesh.vertices, base*webStaticStride, webArray(data))
	return uint32((base + len(vertices)) * webStaticStride / 4)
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
		p.setBindings(k)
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
			p.setBindings(k)
		}
		p.drawIndexed(r.count, r.instances, r.first, r.instance)
	}
}
