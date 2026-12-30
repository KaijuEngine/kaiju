// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"slices"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Only rigid root pages share the positions and index order of the CPU
// visibility surface. Deformation, streaming and custom projections keep
// the normal hierarchy selector.
func (group *DrawInstanceGroup) tightRootCut(shadow bool) bool {
	m, material := group.Mesh, group.MaterialInstance
	if m.sky == nil || m.dynamic || m.geometryRevision != 0 || len(m.sky.clusters) == 0 ||
		len(m.sky.indices) != int(m.MeshId.indexCount) || material.Shader == nil {
		return false
	}
	if shadow {
		return material.Shader.clipsShadowDepth()
	}
	if material.renderPass == nil || material.renderPass.construction.Name != "opaque" {
		return false
	}
	d := &material.Shader.data
	return d.staticPBR() || (d.modules != nil && d.modules.opaqueDepth)
}

// The camera frustum precedes the temporal projection offset. Include
// a pixel on either side so the same cut covers all jitter phases.
// The sum of opposing, unnormalized clip planes is twice clip W.
func (p *geometryProjection) padRootFrustum(width, height int) {
	if p.ortho || width <= 0 || height <= 0 {
		p.frustum = geometry.Frustum{}
		return
	}
	for axis, size := range [2]int{width, height} {
		a, b := &p.frustum.Planes[2*axis], &p.frustum.Planes[2*axis+1]
		scale := 1 / matrix.Float(size)
		n := a.Normal.Add(b.Normal).Scale(scale)
		d := (a.Dot + b.Dot) * scale
		a.Normal, b.Normal = a.Normal.Add(n), b.Normal.Add(n)
		a.Dot += d
		b.Dot += d
	}
}

// Transform the clipping planes once per placement, rather than expanding
// every rotated or sheared cluster to a world-axis box. The support point
// gives the maximum signed distance for the entire local box.
type rootPlane struct {
	n, abs matrix.Vec3
	d      matrix.Float
}

type rootPlanes [6]rootPlane

func (out *rootPlanes) set(f *geometry.Frustum, m matrix.Mat4) {
	for i, plane := range f.Planes {
		p := &out[i]
		n := plane.Normal
		for j := range 3 {
			p.n[j] = m[4*j]*n[0] + m[4*j+1]*n[1] + m[4*j+2]*n[2]
			p.abs[j] = matrix.Abs(p.n[j])
		}
		p.d = m[12]*n[0] + m[13]*n[1] + m[14]*n[2] + plane.Dot
		// Allow for roundoff when the translation cancels the plane offset.
		p.d += (1 + matrix.Abs(plane.Dot) + matrix.Abs(m[12]*n[0]) +
			matrix.Abs(m[13]*n[1]) + matrix.Abs(m[14]*n[2])) * 2e-6
	}
}

func (f *rootPlanes) visible(b geometry.AABB) bool {
	for i := range f {
		p := &f[i]
		if p.n.Dot(b.Center)+p.abs.Dot(b.Extent)+p.d < 0 {
			return false
		}
	}
	return true
}

// Cache only CPU visibility, never indirect offsets from a previous
// frame slot. All instances and both frusta must still match exactly.
type rootCutCache struct {
	mesh    *virtualMesh
	surface *skySurface
	frusta  casterFrusta
	models  []matrix.Mat4
	ranges  []geometryRange
	stats   GeometryStats
}

func (s *geometryDrawState) cachedRootRanges(mesh *Mesh, p geometryProjection) GeometryStats {
	s.usingRoots = true
	c := s.rootCut
	if c == nil {
		c = new(rootCutCache)
		s.rootCut = c
	} else if c.mesh == mesh.virtual && c.surface == mesh.sky && c.frusta == p.casterFrusta && slices.Equal(c.models, s.models) {
		s.ranges = append(s.ranges[:0], c.ranges...)
		s.culled = len(s.ranges) == 0
		return c.stats
	}
	c.mesh, c.surface, c.frusta = mesh.virtual, mesh.sky, p.casterFrusta
	c.models = append(c.models[:0], s.models...)
	c.stats = s.rootRanges(mesh, p)
	c.ranges = append(c.ranges[:0], s.ranges...)
	return c.stats
}

// Root-only geometry has no refinement decisions or page feedback. Its
// densely packed index buffer can be clipped at the finer granularity of
// the visibility clusters, preserving source order across page boundaries.
func (s *geometryDrawState) rootRanges(mesh *Mesh, p geometryProjection) GeometryStats {
	a, surface := mesh.virtual, mesh.sky
	boxes, stride := surface.clusters, skyClusterIndices
	if len(surface.pairs) != 0 {
		boxes, stride = surface.pairs, frustumClusterIndices
	}
	stats := GeometryStats{SourceTriangles: a.sourceTriangles * len(s.models), TotalPages: len(a.pages), ResidentPages: len(a.pages)}
	for i := range a.pages {
		stats.ResidentBytes += a.pages[i].size
	}
	s.ranges = s.ranges[:0]
	var first, second rootPlanes
	for j, m := range s.models {
		first.set(&p.frustum, m)
		if p.twoStrips {
			other := p.otherFrustum()
			second.set(&other, m)
		}
		start := len(s.ranges)
		begin := -1
		for i, box := range boxes {
			if first.visible(box) || (p.twoStrips && second.visible(box)) {
				if begin < 0 {
					begin = i * stride
				}
			} else if begin >= 0 {
				s.appendRoot(a, j, begin, i*stride)
				begin = -1
			}
		}
		if begin >= 0 {
			s.appendRoot(a, j, begin, len(surface.indices))
		}
		if len(s.ranges) == start {
			continue
		}
		// Account for the actual hierarchy clusters touched by a visible
		// span even when the visibility and hierarchy boundaries differ.
		r := start
		for _, group := range a.h.Groups {
			seen := false
			for _, cluster := range group.Clusters {
				for r < len(s.ranges) && s.ranges[r].first+s.ranges[r].count <= cluster.First {
					r++
				}
				if r == len(s.ranges) {
					break
				}
				if s.ranges[r].first < cluster.First+cluster.Count {
					stats.Clusters++
					seen = true
				}
			}
			if seen {
				stats.Groups++
			}
			if r == len(s.ranges) {
				break
			}
		}
		for _, span := range s.ranges[start:] {
			stats.Triangles += int(span.count / 3)
		}
		if start > 0 && len(s.ranges) == start+1 {
			old, cur := &s.ranges[start-1], s.ranges[start]
			if old.first == cur.first && old.count == cur.count && old.instance+old.instances == cur.instance {
				old.instances++
				s.ranges = s.ranges[:start]
			}
		}
	}
	s.culled = len(s.ranges) == 0
	return stats
}

func (s *geometryDrawState) appendRoot(a *virtualMesh, instance, start, end int) {
	s.ranges = append(s.ranges, geometryRange{page: &a.pages[0], first: uint32(start), count: uint32(end - start), instance: uint32(instance), instances: 1})
}
