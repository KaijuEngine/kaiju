package rendering

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

type virtualShadowBounds struct {
	index *scene_visibility.Index
	reach matrix.Vec3
}

// Build once for in-memory hierarchies. Include every level, so the same
// query covers both sides of a change in the resident cut. A block never
// crosses a cluster boundary, where adjacent triangles may be far apart.
// Archived meshes keep their ordinary mesh bounds without reading pages.
func buildVirtualShadowBounds(vertices []Vertex, h *vg.Hierarchy) *virtualShadowBounds {
	const stride = 32 * 3
	if len(h.Indices) <= stride {
		return nil
	}
	count := 0
	for _, g := range h.Groups {
		for _, c := range g.Clusters {
			count += (int(c.Count) + stride - 1) / stride
		}
	}
	blocks := make([]scene_visibility.Placement, 0, count)
	var reach matrix.Vec3
	for _, g := range h.Groups {
		for _, c := range g.Clusters {
			ids := h.Indices[c.First : c.First+c.Count]
			for len(ids) > 0 {
				n := min(len(ids), stride)
				lo := vertices[ids[0]].Position
				hi := lo
				for _, id := range ids[1:n] {
					p := vertices[id].Position
					lo, hi = matrix.Vec3Min(lo, p), matrix.Vec3Max(hi, p)
				}
				ids = ids[n:]
				reach = matrix.Vec3Max(reach, matrix.Vec3Max(lo.Abs(), hi.Abs()))
				center := lo.Add(hi).Scale(.5)
				extent := matrix.Vec3Max(hi.Subtract(center), center.Subtract(lo)).Scale(1 + matrix.FloatEpsilon)
				blocks = append(blocks, scene_visibility.Placement{Center: center, Extent: extent})
			}
		}
	}
	idx, err := scene_visibility.Build(blocks)
	if err != nil || len(blocks) == 0 {
		return nil
	}
	return &virtualShadowBounds{index: idx, reach: reach}
}

// Pull world planes back to model space with the transpose, including for
// mirrored, sheared or singular affine models. The guards account for
// cancellation when transforming a mesh far from its local origin.
func (a *virtualMesh) visitShadowBounds(model matrix.Mat4, f geometry.Frustum, budget *int, visit func(geometry.AABB) bool) bool {
	s := a.shadowBounds
	if s == nil || model[3] != 0 || model[7] != 0 || model[11] != 0 || model[15] != 1 {
		return false
	}
	transpose := model.Transpose()
	var axes [3]matrix.Vec3
	var guard matrix.Vec3
	const epsilon = 16 * matrix.FloatEpsilon
	for i := range axes {
		axes[i] = matrix.Vec3{model[i], model[i+4], model[i+8]}.Abs()
		guard[i] = epsilon * (1 + matrix.Abs(model[i+12]) + axes[i].Dot(s.reach))
		if !(guard[i] <= matrix.FloatMax) {
			return false
		}
	}
	for i, p := range f.Planes {
		v := matrix.Mat4MultiplyVec4(transpose, p.Normal.AsVec4WithW(p.Dot))
		f.Planes[i].Normal = v.AsVec3()
		f.Planes[i].Dot = v[3] + epsilon*(1+matrix.Abs(p.Dot)) + p.Normal.Abs().Dot(guard)
	}
	return s.index.VisitCasterBlocks(f, budget, func(b geometry.AABB) bool {
		center := model.TransformPoint(b.Center)
		var extent matrix.Vec3
		for i := range axes {
			extent[i] = axes[i].Dot(b.Extent) + guard[i]
		}
		return visit(geometry.NewAABB(center, extent))
	})
}
