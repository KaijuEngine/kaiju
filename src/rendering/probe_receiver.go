// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"slices"

	"kaijuengine.com/matrix"
)

// Restrict refinement to coarse, rigid meshes. Shared cache entries depend
// on subdivision depth, so differently scaled instances can still batch.
const (
	probeSourceTriangles = 256
	probeMeshTriangles   = 8192
	probeCacheTriangles  = 65536
	probeLevels          = 5
)

func probeMeshKey(source string, depth int) string {
	return fmt.Sprintf("\x00probe/%d/%s", depth, source)
}

// VertexProbeSpacing returns zero for a view that needs no refinement.
func (c *MeshCache) VertexProbeSpacing(opts *RenderViewOptions) matrix.Float {
	if opts.ActiveProbeField() == nil || c.device == nil || !c.device.UsesVertexProbes(opts.Lighting.BakedGI) {
		return 0
	}
	return opts.Lighting.BakedGI.Defaults("").Spacing
}

// ProbeReceiver returns geometry for this draw only. A previously uploaded
// source no longer retains vertex colors or tangents, so the caller can
// reload them on a cache miss. No source data is changed or retained.
func (c *MeshCache) ProbeReceiver(source *Mesh, opts RenderViewOptions, world matrix.Mat4, reload func() ([]Vertex, []uint32)) *Mesh {
	spacing := c.VertexProbeSpacing(&opts)
	if source == nil || spacing == 0 {
		return source
	}
	c.mutex.Lock()
	if source.dynamic || source.virtual != nil || source.sky == nil || len(source.sky.indices) > 3*probeSourceTriangles || c.meshes[source.key] != source {
		c.mutex.Unlock()
		return source
	}
	size := source.bounds.Extent.Multiply(world.ExtractScale().Abs()).LongestAxisValue() * 2
	indexCount := len(source.sky.indices)
	depth, triangles := 0, indexCount/3
	for size > spacing && depth < probeLevels && triangles*4 <= probeMeshTriangles {
		depth++
		size *= .5
		triangles *= 4
	}
	if depth == 0 {
		c.mutex.Unlock()
		return source
	}
	key := probeMeshKey(source.key, depth)
	if v := c.meshes[key]; v != nil {
		c.mutex.Unlock()
		return v
	}
	if c.probeTriangles+triangles > probeCacheTriangles {
		c.mutex.Unlock()
		return source
	}
	vertices, indices := source.pendingVerts, source.pendingIndexes
	c.mutex.Unlock()
	if len(vertices) == 0 && reload != nil {
		vertices, indices = reload()
	}
	if len(indices) != indexCount || len(vertices) > 3*probeSourceTriangles {
		return source
	}
	for i := range vertices {
		if vertices[i].HasMorphTarget() || vertices[i].JointWeights != (matrix.Vec4{}) {
			return source
		}
	}
	for _, index := range indices {
		if index >= uint32(len(vertices)) {
			return source
		}
	}
	vertices = slices.Clone(vertices)
	for range depth {
		vertices, indices = subdivideProbeTriangles(vertices, indices)
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if v := c.meshes[key]; v != nil {
		return v
	}
	if c.meshes[source.key] != source || c.probeTriangles+triangles > probeCacheTriangles {
		return source
	}
	v := NewMesh(key, vertices, indices)
	c.meshes[key] = v
	c.pendingMeshes = append(c.pendingMeshes, v)
	c.probeTriangles += triangles
	return v
}

// Uniform splits keep shared edges watertight. Keying midpoints by index
// preserves intentional normal and texture seams between coincident vertices.
func subdivideProbeTriangles(verts []Vertex, indices []uint32) ([]Vertex, []uint32) {
	edges := make(map[[2]uint32]uint32, len(indices)/2)
	midpoint := func(a, b uint32) uint32 {
		key := [2]uint32{min(a, b), max(a, b)}
		if i, ok := edges[key]; ok {
			return i
		}
		x, y := verts[a], verts[b]
		v := Vertex{
			Position: matrix.Vec3Lerp(x.Position, y.Position, .5),
			Normal:   matrix.Vec3Lerp(x.Normal, y.Normal, .5),
			Tangent:  matrix.Vec4Lerp(x.Tangent, y.Tangent, .5),
			UV0:      matrix.Vec2Lerp(x.UV0, y.UV0, .5),
		}
		for i := range v.Color {
			v.Color[i] = (x.Color[i] + y.Color[i]) * .5
		}
		if x.MorphTarget == x.Position && y.MorphTarget == y.Position {
			v.MorphTarget = v.Position
		}
		index := uint32(len(verts))
		verts = append(verts, v)
		edges[key] = index
		return index
	}
	out := make([]uint32, 0, len(indices)*4)
	for i := 0; i < len(indices); i += 3 {
		a, b, c := indices[i], indices[i+1], indices[i+2]
		ab, bc, ca := midpoint(a, b), midpoint(b, c), midpoint(c, a)
		out = append(out, a, ab, ca, ab, b, bc, ca, bc, c, ab, bc, ca)
	}
	return verts, out
}
