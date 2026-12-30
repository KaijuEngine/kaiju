package rendering

import (
	"math"
	"os"
	"runtime"
	"unsafe"

	vk "kaijuengine.com/rendering/vulkan"
	"kaijuengine.com/rendering/vulkan_const"
)

// The stock paged depth shaders only need position, opacity and UV.
// Keep the original precision, triangles and winding. The tail shares
// the normal vertex allocation and its staging copy and lifetime.
type shadowVertex struct {
	position [3]float32
	alpha    float32
	uv       [2]float32
}

type shadowStream struct {
	vertices []shadowVertex
	indices  []uint32
}

// Root page ranges can be selected independently, so they cannot use the
// reordered shadow stream. Keep the same ranges and primitive order and
// index an existing vertex with exactly the same position at each corner.
func rootDepthIndices(verts []Vertex, indices []uint32) []uint32 {
	if len(verts) < 256 || len(indices) == 0 || len(indices)%3 != 0 || len(indices) > 3*len(verts) {
		return nil
	}
	type bits [3]uint32
	unique := make(map[bits]uint32, len(verts)/2)
	remap := make([]uint32, len(indices))
	for i, id := range indices {
		if uint64(id) >= uint64(len(verts)) {
			return nil
		}
		p := verts[id].Position
		key := bits{math.Float32bits(float32(p[0])), math.Float32bits(float32(p[1])), math.Float32bits(float32(p[2]))}
		at, found := unique[key]
		if !found {
			at = id
			unique[key] = id
		}
		remap[i] = at
	}
	// Limit the extra buffer space to heavily split meshes.
	if len(unique)*2 > len(verts) {
		return nil
	}
	return remap
}

func (s *Shader) positionOnlyShadow() bool {
	if !s.clipsShadowDepth() {
		return false
	}
	vertex := s.data.SelectLayout("Vertex")
	if vertex == nil {
		return false
	}
	position := false
	for _, l := range vertex.Layouts {
		if l.Source != "in" || l.Location >= baseVertexAttributeCount {
			continue
		}
		if l.Location != 0 || l.Type != "vec3" {
			return false
		}
		position = true
	}
	return position
}

func useShadowStream() bool {
	return unsafe.Sizeof(shadowVertex{}) == 24 && runtime.GOOS != "darwin" && runtime.GOOS != "ios" &&
		os.Getenv("KAIJU_STATIC_SPLIT") != "0" && os.Getenv("KAIJU_STATIC_IDS") != "0" &&
		os.Getenv("KAIJU_SHADOW_STREAM") != "0"
}

// Normals and tangents do not split depth vertices. Match exact bits,
// including signed zeros. Keep an extra index list only if the saved
// vertex storage pays for it. Even small sections can be instanced millions
// of times. Decide from the welded count and the actual width of its indices.
func buildShadowStream(verts []Vertex, indices []uint32) shadowStream {
	const stride = unsafe.Sizeof(shadowVertex{})
	vertex := func(i uint32) shadowVertex {
		v := &verts[i]
		return shadowVertex{[3]float32{float32(v.Position[0]), float32(v.Position[1]), float32(v.Position[2])}, v.Color[3], [2]float32{float32(v.UV0[0]), float32(v.UV0[1])}}
	}
	out := make([]shadowVertex, 0, len(verts))
	budget := uintptr(len(verts)) * stride
	if len(indices) > 0 && len(indices)%3 == 0 && uintptr(len(indices))*2 < budget {
		type bits [stride / 4]uint32
		unique := make(map[bits]uint32, len(verts)/2)
		remap := make([]uint32, len(indices))
		for j, id := range indices {
			if uint64(id) >= uint64(len(verts)) {
				return shadowStream{}
			}
			v := vertex(id)
			k := *(*bits)(unsafe.Pointer(&v))
			at, found := unique[k]
			if !found {
				at = uint32(len(out))
				unique[k] = at
				out = append(out, v)
			}
			remap[j] = at
		}
		if (shadowStream{out, remap}).layout(len(verts)).bytes < budget {
			return orderShadowTriangles(out, remap)
		}
	}
	out = out[:len(verts)]
	for i := range verts {
		out[i] = vertex(uint32(i))
	}
	return shadowStream{vertices: out}
}

// Visit connected triangles together so the post-transform cache can
// reuse a welded corner before moving to the next leaf. Each incidence
// list is consumed once, including non-manifold and degenerate faces.
// Only the stock depth-only triangle list can use this reordered stream.
func orderShadowTriangles(verts []shadowVertex, indices []uint32) shadowStream {
	head := make([]uint32, len(verts))
	next := make([]uint32, len(indices))
	for i := len(indices) - 1; i >= 0; i-- {
		id := indices[i]
		next[i], head[id] = head[id], uint32(i+1)
	}
	seen := make([]bool, len(indices)/3)
	queue := make([]uint32, 0, len(seen))
	for seed := range seen {
		if seen[seed] {
			continue
		}
		seen[seed] = true
		at := len(queue)
		queue = append(queue, uint32(seed))
		for ; at < len(queue); at++ {
			first := 3 * queue[at]
			for _, id := range indices[first : first+3] {
				for i := head[id]; i != 0; i = next[i-1] {
					tri := (i - 1) / 3
					if !seen[tri] {
						seen[tri] = true
						queue = append(queue, tri)
					}
				}
				head[id] = 0
			}
		}
	}
	// All lists are empty. Reuse the scratch for first-use vertex IDs
	// and the new index buffer, without disturbing the camera mesh.
	out := make([]shadowVertex, 0, len(verts))
	dst := next[:0]
	for _, tri := range queue {
		for _, id := range indices[tri*3 : tri*3+3] {
			if head[id] == 0 {
				out = append(out, verts[id])
				head[id] = uint32(len(out))
			}
			dst = append(dst, head[id]-1)
		}
	}
	return shadowStream{out, dst}
}

type shadowLayout struct {
	rigid                bool
	offset, index, bytes uintptr
	narrow               bool
}

func (l shadowLayout) indexType() vulkan_const.IndexType {
	if l.narrow {
		return vulkan_const.IndexTypeUint16
	}
	return vulkan_const.IndexTypeUint32
}

func (s shadowStream) layout(count int) shadowLayout {
	if len(s.vertices) == 0 {
		return shadowLayout{}
	}
	l := shadowLayout{
		offset: uintptr(count) * unsafe.Sizeof(gpuVertex{}),
		bytes:  uintptr(len(s.vertices)) * unsafe.Sizeof(shadowVertex{}),
	}
	if len(s.indices) > 0 {
		l.index = l.offset + l.bytes
		// Triangle lists have restart disabled, so 0xffff is a valid
		// vertex. Keep the complete staging copy aligned to four bytes.
		l.narrow = len(s.vertices) <= 1<<16
		if l.narrow {
			l.bytes += ((uintptr(len(s.indices)) + 1) &^ 1) * 2
		} else {
			l.bytes += uintptr(len(s.indices)) * 4
		}
	}
	return l
}

func (s shadowStream) write(data unsafe.Pointer, l shadowLayout) {
	if l.offset != 0 {
		copy(unsafe.Slice((*shadowVertex)(unsafe.Add(data, l.offset)), len(s.vertices)), s.vertices)
	}
	if l.narrow {
		dst := unsafe.Slice((*uint16)(unsafe.Add(data, l.index)), (len(s.indices)+1)&^1)
		for i, id := range s.indices {
			dst[i] = uint16(id)
		}
		if len(dst) > len(s.indices) {
			dst[len(s.indices)] = 0
		}
	} else if l.index != 0 {
		copy(unsafe.Slice((*uint32)(unsafe.Add(data, l.index)), len(s.indices)), s.indices)
	}
}

// Called only after the regular paged pipeline has consumed the temporary
// descriptors. Color.a aliases the fourth float after XYZ. The shader does
// not consume RGB. Instance attributes remain at their original locations.
func shadowVertexInput(bindings []vk.VertexInputBindingDescription, attrs []vk.VertexInputAttributeDescription, masked bool) []vk.VertexInputAttributeDescription {
	bindings[0].Stride = uint32(unsafe.Sizeof(shadowVertex{}))
	n := 1
	if masked {
		attrs[1], attrs[2] = attrs[3], attrs[4]
		attrs[1].Offset = uint32(unsafe.Offsetof(shadowVertex{}.uv))
		attrs[2].Offset = 0
		n = 3
	}
	tail := copy(attrs[n:], attrs[baseVertexAttributeCount:])
	return attrs[:n+tail]
}
