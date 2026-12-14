package scene_visibility

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

type radiusRange struct{ low, high matrix.Float }

func radiusSquared(b bounds) matrix.Float {
	return b[1].Subtract(b[0]).Scale(.5).LengthSquared()
}

type detailQuery struct {
	view              View
	oldEye, eye       matrix.Vec3
	min2, max2, scale matrix.Float
	budget            *int
	visit             func(uint32) bool
}

// VisitDetailChanges reports potentially changed placements in the frustum
// using the same offsets as PlacementBounds and InBand. Ordered indices have
// per-node radius ranges to prune whole subtrees. Each visited node costs one
// budget unit, including culled nodes. A false result requires a full fallback
// because the visitor stopped or the budget ran out before the query finished.
func (idx *Index) VisitDetailChanges(f geometry.Frustum, band DetailBand, oldEye matrix.Vec3, budget *int, visit func(id uint32) bool) bool {
	if band.Eye == oldEye || band.PixelScale == 0 || (band.MinPixels == 0 && band.MaxPixels == 0) {
		return true
	}
	q := detailQuery{view: View{index: idx}, oldEye: oldEye, eye: band.Eye,
		min2: band.MinPixels * band.MinPixels, max2: band.MaxPixels * band.MaxPixels,
		scale: band.PixelScale, budget: budget, visit: visit}
	q.view.setPlanes(f)
	for _, p := range idx.prototypes {
		if !q.walk(p.root, 0x3f) {
			return false
		}
	}
	return true
}

// Every center lies inside the node's union box. Compute a conservative
// squared distance interval to that box without a square root.
func detailDistances(b bounds, eye matrix.Vec3) (matrix.Float, matrix.Float) {
	var near, far matrix.Float
	for i := range 3 {
		a, z := b[0][i]-eye[i], eye[i]-b[1][i]
		n, f := max(0, a, z), min(a, z)
		near += n * n
		far += f * f
	}
	return near, far
}

// Return -1 for definitely excluded, +1 for definitely included and zero
// when the band may cross a placement. Treat values close to either boundary
// as uncertain to allow for CPU/GPU dot product rounding differences.
func (q *detailQuery) classify(lo, hi, near, far matrix.Float) int {
	if hi < q.min2*near || (q.max2 != 0 && lo > q.max2*far) {
		return -1
	}
	if (q.min2 == 0 || lo > q.min2*far) && (q.max2 == 0 || hi < q.max2*near) {
		return 1
	}
	return 0
}

func (q *detailQuery) projected(r radiusRange) (matrix.Float, matrix.Float) {
	return r.low * q.scale * q.scale * .99999, r.high * q.scale * q.scale * 1.00001
}

func (q *detailQuery) walk(id uint32, mask uint8) bool {
	if *q.budget <= 0 {
		return false
	}
	*q.budget--
	idx := q.view.index
	n := &idx.nodes[id]
	mask, inside := q.view.clipNode(n, mask)
	if !inside {
		return true
	}
	if idx.radii != nil {
		lo, hi := q.projected(idx.nodeRadius(id))
		near, far := detailDistances(n.box, q.oldEye)
		if old := q.classify(lo, hi, near, far); old != 0 {
			near, far = detailDistances(n.box, q.eye)
			if old == q.classify(lo, hi, near, far) {
				return true
			}
		}
	}
	if n.right != 0 {
		return q.walk(id+1, mask) && q.walk(n.right, mask)
	}
	for i := n.first; i < n.end; i++ {
		b := idx.boxes[i]
		center := b[0].Add(b[1]).Scale(.5)
		r := radiusSquared(b)
		lo, hi := q.projected(radiusRange{r, r})
		d := center.Subtract(q.oldEye).LengthSquared()
		old := q.classify(lo, hi, d, d)
		d = center.Subtract(q.eye).LengthSquared()
		if old != 0 && old == q.classify(lo, hi, d, d) {
			continue
		}
		if mask != 0 {
			if _, inside := q.view.clipNode(&node{box: b}, mask); !inside {
				continue
			}
		}
		if !q.visit(i) {
			return false
		}
	}
	return true
}
