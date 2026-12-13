package rendering

import (
	"bytes"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// shadowDamage covers one transition of a group's captured instance buffer.
// A cache older than from must redraw the entire cascade.
type shadowDamage struct {
	from   uint64
	bounds geometry.AABB
	valid  bool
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
	var model matrix.Mat4
	copy(unsafe.Slice((*byte)(unsafe.Pointer(&model)), ShaderBaseDataSize), record)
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
