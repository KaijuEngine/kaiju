package rendering

import (
	"bytes"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// shadowDamage covers one transition of a group's captured instance buffer.
// A cache older than from must redraw the entire cascade.
type shadowDamage struct {
	from    uint64
	bounds  geometry.AABB
	valid   bool
	split   bool
	regions *localShadowRegions
}

// A group can contain moving objects in distant rooms. Keep a few disjoint
// boxes for local lights, preserving the existing union for directional
// cascades. Allocate only after the first disjoint edit.
type localShadowRegions struct {
	boxes [32]geometry.AABB
	count int
}

func (d *shadowDamage) separate(box geometry.AABB) {
	if d.regions == nil || d.regions.count == 0 {
		if d.bounds.AABBIntersect(box) {
			return
		}
		if d.regions == nil {
			d.regions = new(localShadowRegions)
		}
		d.regions.boxes[0] = d.bounds
		d.regions.count = 1
	}
	r := d.regions
	for i := range r.count {
		if r.boxes[i].AABBIntersect(box) {
			r.boxes[i] = geometry.AABBUnion(r.boxes[i], box)
			return
		}
	}
	if r.count == len(r.boxes) {
		// Bound the search even in large fields. Let only the last box
		// absorb overflow, retaining the isolated footprints before it.
		r.boxes[r.count-1] = geometry.AABBUnion(r.boxes[r.count-1], box)
		return
	}
	r.boxes[r.count] = box
	r.count++
}

// compare runs before the current record overwrites the old one. Compare
// every record after the first change even when capture copies the whole tail.
func (d *shadowDamage) compare(local geometry.AABB, previous []byte, start int, src []byte) bool {
	if start < len(previous) {
		old := previous[start : start+len(src)]
		if bytes.Equal(old, src) {
			return true
		}
		if !d.include(local, old) {
			return false
		}
		// An opacity-only change already covers the caster in its new pose.
		if bytes.Equal(old[:ShaderBaseDataSize], src[:ShaderBaseDataSize]) {
			return true
		}
	}
	return d.include(local, src)
}

func (d *shadowDamage) include(local geometry.AABB, record []byte) bool {
	// Read the exact model sent to the depth pass. SelectLights can replace
	// a transform-less model after the instance's culling bounds were built.
	if len(record) < int(ShaderBaseDataSize) {
		return false
	}
	model := readMat4(record)
	if model[3] != 0 || model[7] != 0 || model[11] != 0 || model[15] != 1 {
		return false
	}
	for _, v := range model {
		if matrix.IsNaN(v) || matrix.IsInf(v, 0) {
			return false
		}
	}
	b := local.Transform(model)
	if d.valid {
		if d.split {
			d.separate(b)
		}
		b = geometry.AABBUnion(d.bounds, b)
	}
	for i, extent := range b.Extent {
		if local.Extent[i] < 0 || !(matrix.Abs(b.Center[i])+extent <= matrix.FloatMax) {
			return false
		}
	}
	d.bounds, d.valid = b, true
	return true
}
