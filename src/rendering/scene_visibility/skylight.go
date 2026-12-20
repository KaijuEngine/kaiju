package scene_visibility

import "kaijuengine.com/matrix"

// VisitBox queries the immutable world index, independent of camera visibility,
// current LOD and GPU residency. Ignore sub-voxel clutter when the hierarchy
// supplies a conservative maximum radius.
func (idx *Index) VisitBox(lo, hi matrix.Vec3, minRadius float32, visit func(matrix.Vec3, matrix.Vec3)) {
	for _, p := range idx.prototypes {
		idx.visitBox(p.root, lo, hi, matrix.Float(minRadius)*matrix.Float(minRadius), visit)
	}
}
func (idx *Index) visitBox(id uint32, lo, hi matrix.Vec3, minSq matrix.Float, visit func(matrix.Vec3, matrix.Vec3)) {
	n := &idx.nodes[id]
	for i := range 3 {
		if n.box[0][i] > hi[i] || n.box[1][i] < lo[i] {
			return
		}
	}
	if len(idx.radii) > 0 && idx.nodeRadius(id).high < minSq {
		return
	}
	if n.right != 0 {
		idx.visitBox(id+1, lo, hi, minSq, visit)
		idx.visitBox(n.right, lo, hi, minSq, visit)
		return
	}
	for _, b := range idx.boxes[n.first:n.end] {
		if b[0][0] > hi[0] || b[0][1] > hi[1] || b[0][2] > hi[2] || b[1][0] < lo[0] || b[1][1] < lo[1] || b[1][2] < lo[2] {
			continue
		}
		if radiusSquared(b) >= minSq {
			visit(b[0], b[1])
		}
	}
}
