// Copyright (c) 2015-present Brent Farris. MIT License.
package rendering

import (
	"errors"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/gi"
	"kaijuengine.com/rendering/gpu_types"
)

// Most inputs already live on skySurface. Keep just the additional attributes
// the rigid PBR vertex programs consume. The face budget bounds this copy.
type surfaceCorner struct {
	normal matrix.Vec3
	color  matrix.Color
}

func (m *skySurface) captureCorners(v []Vertex) {
	m.corners = nil
	if len(v) != len(m.points) || len(v) > 3*4096 || len(m.indices) > 3*4096 {
		return
	}
	m.corners = make([]surfaceCorner, len(v))
	for i := range v {
		m.corners[i] = surfaceCorner{v[i].Normal, v[i].Color}
	}
}

type surfaceSpan struct{ first, count uint32 }

type surfaceLatticeDraw struct {
	spans        []surfaceSpan
	face         int
	block        *geometryBlock
	first, count uint32
	begin, end   int
	black        bool
	indirect     bool
}

type surfaceLattice struct {
	block   *geometryBlock
	draws   map[*skySurface]*surfaceLatticeDraw
	levels  []uint8 // nil for the uniform control
	indices int
}

func (s *surfaceGPU) subdivisions(face int) int {
	if s.lattice.levels != nil {
		return int(s.lattice.levels[face])
	}
	return s.settings.Subdivisions
}

func (s *surfaceGPU) latticeAtlas() (surfaceAtlas, error) {
	if s.stats.Faces < 1 || s.stats.Faces > 4096 || s.settings.Adaptive && len(s.lattice.levels) != s.stats.Faces {
		return surfaceAtlas{}, errors.New("invalid surface GI lattice dimensions")
	}
	sites := 0
	for i := range s.stats.Faces {
		n := s.subdivisions(i)
		if n < 1 || n > 128 || sites+gi.Stride(n) > 65536 {
			return surfaceAtlas{}, errors.New("invalid surface GI lattice dimensions")
		}
		sites += gi.Stride(n)
	}
	s.lattice.draws = make(map[*skySurface]*surfaceLatticeDraw, len(s.scene.objects))
	// Index and vertex bindings both start at byte zero of one allocation.
	// Indices follow the vertex array and address sites globally. This keeps
	// gl_VertexIndex identical to the field's tap index across every draw.
	first := sites * geometryStride / 4
	face, site := 0, 0
	for _, o := range s.scene.objects {
		m := o.mesh
		if len(m.corners) != len(m.points) {
			return surfaceAtlas{}, errors.New("missing surface GI lattice attributes")
		}
		if s.lattice.draws[m] != nil {
			return surfaceAtlas{}, errors.New("surface GI lattice requires a unique mesh per placement")
		}
		// A normalized smooth normal at a new vertex would change the
		// material's original interpolation. Limit this trial to flat faces.
		for i, id := range m.indices {
			if m.corners[id].normal != m.corners[m.indices[i-i%3]].normal {
				return surfaceAtlas{}, errors.New("surface GI lattice requires flat face normals")
			}
		}
		count, begin, start := 0, site, face
		for range len(m.indices) / 3 {
			n := s.subdivisions(face)
			count += 3 * n * n
			site += gi.Stride(n)
			face++
		}
		s.lattice.draws[m] = &surfaceLatticeDraw{
			first: uint32(first), count: uint32(count), begin: begin, end: site, face: start,
			indirect: s.settings.Mode == SurfaceGIIndirect,
		}
		first += count
		s.stats.CPUBytes += int(unsafe.Sizeof(surfaceLatticeDraw{}) + 2*unsafe.Sizeof(m))
	}
	s.lattice.indices = first - sites*geometryStride/4
	// Word 2 is zero in the compact format; the directory has a positive grid size.
	w := make([]uint32, 4+sites*3)
	if !s.settings.Adaptive {
		w[1] = uint32(s.settings.Subdivisions)
	}
	return surfaceAtlas{words: w, samples: 4}, nil
}

func (s *surfaceGPU) uploadLattice(g *GPUDevice, allocate surfaceBlockAllocator) error {
	size := s.stats.Sites*geometryStride + s.lattice.indices*4
	if s.settings.Orders != 0 {
		size += s.stats.Faces * 3 * 4
		for mesh, draw := range s.lattice.draws {
			draw.spans = make([]surfaceSpan, 0, len(mesh.indices)/3)
			s.stats.CPUBytes += cap(draw.spans) * int(unsafe.Sizeof(surfaceSpan{}))
		}
	}
	b := allocate(g, size, gpu_types.BufferUsageVertexBufferBit|gpu_types.BufferUsageIndexBufferBit)
	if b == nil {
		return errors.New("surface GI lattice buffer allocation failed")
	}
	s.lattice.block = b
	s.stats.GPUBytes += size
	s.writeLattice(b)
	return nil
}

func (s *surfaceGPU) writeLattice(b *geometryBlock) {
	v := unsafe.Slice((*gpuVertex)(unsafe.Pointer(&b.mapped[0])), s.stats.Sites)
	indices := unsafe.Slice((*uint32)(unsafe.Pointer(&b.mapped[0])), len(b.mapped)/4)
	base, face := 0, 0
	for _, o := range s.scene.objects {
		m := o.mesh
		draw := s.lattice.draws[m]
		draw.block = b
		out := indices[draw.first : draw.first+draw.count]
		for k := 0; k < len(m.indices); k += 3 {
			n := s.subdivisions(face)
			if draw.spans != nil {
				// The three original corners still address valid sites. Append
				// one immutable alternative triangle per face to this block.
				at := s.originalTriangle(face)
				indices[at] = uint32(base)
				indices[at+1] = uint32(base + gi.Index(n, n, 0))
				indices[at+2] = uint32(base + gi.Index(n, 0, n))
			}
			face++
			ids := m.indices[k : k+3]
			for i := 0; i <= n; i++ {
				for j := 0; i+j <= n; j++ {
					a := base + gi.Index(n, i, j)
					vertex := Vertex{Normal: m.corners[ids[0]].normal}
					// Independent integer weights keep shared edges identical
					// when traversed in opposite directions.
					for h, weight := range [3]int{n - i - j, i, j} {
						w := matrix.Float(weight) / matrix.Float(n)
						id := ids[h]
						vertex.Position = vertex.Position.Add(m.points[id].Scale(w))
						vertex.UV0 = vertex.UV0.Add(m.rayUV[id].Scale(w))
						for c, value := range m.corners[id].color {
							vertex.Color[c] += value * float32(w)
						}
					}
					copyGPUVertices(v[a:a+1], []Vertex{vertex})
					if i+j == n {
						continue
					}
					// The diagonal matches giInterpolate in surface_gi.glsl.
					next := uint32(base + gi.Index(n, i+1, j))
					out[0], out[1], out[2] = uint32(a), next, uint32(a+1)
					out = out[3:]
					if i+j < n-1 {
						out[0], out[1], out[2] = next, next+1, uint32(a+1)
						out = out[3:]
					}
				}
			}
			base += gi.Stride(n)
		}
	}
}

// A black field is the identity operation for combined shading. Keep the
// original vertices and short descriptor in that case. Splitting even one
// triangle can otherwise change fixed-point coverage along its boundaries.
// Indirect-only inspection must still draw black, including unlit objects.
func (s *surfaceGPU) updateLatticeCoverage(values []matrix.Vec3) {
	for mesh, d := range s.lattice.draws {
		d.black = s.settings.Mode != SurfaceGIIndirect && blackSites(values[d.begin:d.end])
		if d.spans == nil {
			continue
		}
		d.spans = d.spans[:0]
		if d.black || s.settings.Mode == SurfaceGIIndirect {
			continue
		}
		site, first := d.begin, d.first
		for i := range len(mesh.indices) / 3 {
			face := d.face + i
			n := s.subdivisions(face)
			end := site + gi.Stride(n)
			part := surfaceSpan{first, uint32(3 * n * n)}
			first += part.count
			if blackSites(values[site:end]) {
				part = surfaceSpan{uint32(s.originalTriangle(face)), 3}
			}
			site = end
			if j := len(d.spans) - 1; j >= 0 && d.spans[j].first+d.spans[j].count == part.first {
				d.spans[j].count += part.count
			} else {
				d.spans = append(d.spans, part)
			}
		}
	}
}

func blackSites(values []matrix.Vec3) bool {
	for _, v := range values {
		if v != (matrix.Vec3{}) {
			return false
		}
	}
	return true
}

func (s *surfaceGPU) originalTriangle(face int) int {
	return s.stats.Sites*geometryStride/4 + s.lattice.indices + 3*face
}
