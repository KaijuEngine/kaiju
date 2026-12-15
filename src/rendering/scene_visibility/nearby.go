package scene_visibility

import "kaijuengine.com/matrix"

// VisitNearby visits original placement IDs in a camera-centered box, even
// outside the frustum. Apply the same exclusive detail bands as rasterization.
func (idx *Index) VisitNearby(d DetailBand, reach matrix.Float, visit func(uint32)) {
	delta := matrix.Vec3{reach, reach, reach}
	box := bounds{d.Eye.Subtract(delta), d.Eye.Add(delta)}
	for _, p := range idx.prototypes {
		idx.nearby(p.root, box, d, visit)
	}
}

func overlapsBox(a, b bounds) bool {
	for i := range 3 {
		if a[0][i] > b[1][i] || a[1][i] < b[0][i] {
			return false
		}
	}
	return true
}

func (idx *Index) nearby(id uint32, box bounds, d DetailBand, visit func(uint32)) {
	n := &idx.nodes[id]
	if !overlapsBox(n.box, box) {
		return
	}
	if len(idx.radii) != 0 && d.PixelScale > 0 && (d.MinPixels != 0 || d.MaxPixels != 0) {
		q := detailQuery{min2: d.MinPixels * d.MinPixels, max2: d.MaxPixels * d.MaxPixels, scale: d.PixelScale}
		near, far := detailDistances(n.box, d.Eye)
		lo, hi := q.projected(idx.nodeRadius(id))
		if q.classify(lo, hi, near, far) < 0 {
			return
		}
	}
	if n.right != 0 {
		idx.nearby(id+1, box, d, visit)
		idx.nearby(n.right, box, d, visit)
		return
	}
	for j := n.first; j < n.end; j++ {
		b := idx.boxes[j]
		if overlapsBox(b, box) && d.accepts(b) {
			visit(idx.ids[j])
		}
	}
}
