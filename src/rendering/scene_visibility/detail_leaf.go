package scene_visibility

import "kaijuengine.com/engine/geometry"

// VisitDetailLeaf visits only potential casters for a single changed leaf in
// an ordered batch. Offset is its batch's base placement in the source index.
// Use the same conservative rounding interval as VisitDetailChanges.
func (idx *Index) VisitDetailLeaf(batch CellBatch, offset, leaf uint32, f geometry.Frustum, band DetailBand, visit func(uint32) bool) bool {
	q := detailQuery{min2: band.MinPixels * band.MinPixels, max2: band.MaxPixels * band.MaxPixels, scale: band.PixelScale}
	q.view.setPlanes(f)
	lo, hi := batch.CellBounds(leaf)
	mask, inside := q.view.clipNode(&node{box: bounds{lo, hi}}, 0x3f)
	if !inside {
		return true
	}
	first := leaf * leafSize
	end := offset + min(first+leafSize, batch.PlacementCount())
	for id := offset + first; id < end; id++ {
		box := idx.boxes[id]
		if q.scale != 0 && (q.min2 != 0 || q.max2 != 0) {
			r := radiusSquared(box)
			a, b := q.projected(radiusRange{r, r})
			d := box[0].Add(box[1]).Scale(.5).Subtract(band.Eye).LengthSquared()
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
