package scene_visibility

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// DetailLeafQuery shares the light planes and thresholds across the leaves
// of one placement band. Additions and removals can use different eyes.
type DetailLeafQuery struct{ q detailQuery }

func (idx *Index) DetailLeaves(f geometry.Frustum, band DetailBand) DetailLeafQuery {
	q := detailQuery{view: View{index: idx}, min2: band.MinPixels * band.MinPixels, max2: band.MaxPixels * band.MaxPixels, scale: band.PixelScale}
	q.view.setPlanes(f)
	return DetailLeafQuery{q}
}

// VisitDetailLeaf visits only potential casters for a single changed leaf in
// an ordered batch. Offset is its batch's base placement in the source index.
// Use the same conservative rounding interval as VisitDetailChanges.
func (idx *Index) VisitDetailLeaf(batch CellBatch, offset, leaf uint32, f geometry.Frustum, band DetailBand, visit func(uint32) bool) bool {
	query := idx.DetailLeaves(f, band)
	return query.Visit(batch, offset, leaf, band.Eye, visit)
}

func (query *DetailLeafQuery) Visit(batch CellBatch, offset, leaf uint32, eye matrix.Vec3, visit func(uint32) bool) bool {
	q := &query.q
	idx := q.view.index
	lo, hi := batch.CellBounds(leaf)
	mask, inside := q.view.clipNode(&node{box: bounds{lo, hi}}, 0x3f)
	if !inside {
		return true
	}
	first := leaf * leafSize
	end := offset + min(first+leafSize, batch.PlacementCount())
	testBand := q.scale != 0 && (q.min2 != 0 || q.max2 != 0)
	if testBand && idx.radii != nil && offset%leafSize == 0 {
		a, b := q.projected(idx.radii[idx.leafRadius(offset+first)])
		near, far := detailDistances(bounds{lo, hi}, eye)
		class := q.classify(a, b, near, far)
		if class < 0 {
			return true
		}
		testBand = class == 0
	}
	for id := offset + first; id < end; id++ {
		box := idx.boxes[id]
		if testBand {
			r := radiusSquared(box)
			a, b := q.projected(radiusRange{r, r})
			d := box[0].Add(box[1]).Scale(.5).Subtract(eye).LengthSquared()
			if q.classify(a, b, d, d) < 0 {
				continue
			}
		}
		if mask != 0 {
			if _, inside := q.view.clipNode(&node{box: box}, mask); !inside {
				continue
			}
		}
		if !visit(id) {
			return false
		}
	}
	return true
}
