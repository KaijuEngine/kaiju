package rendering

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// Each cascade and queued view snapshot may have seen a different set of
// edits. A bounded log avoids destructive reads and falls back to a full
// redraw if any required edit has already been overwritten.
type shadowBoundsHistory struct {
	revision uint64
	boxes    [16]geometry.AABB
}

// InvalidateShadowBounds marks a world-space volume for the next view
// capture. Include both old and new caster positions and all shader motion.
// Supply conservative mesh bounds too, so culling can find the new caster.
// Use InvalidateStaticShadows for unbounded or scene-wide changes.
func (v *RenderView) InvalidateShadowBounds(bounds geometry.AABB) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	h := &v.geometry.shadowBounds
	h.boxes[h.revision%uint64(len(h.boxes))] = bounds
	h.revision++
}

func (h *shadowBoundsHistory) collect(start, end uint64, changes *shadowChanges) {
	if start == end {
		return
	}
	if end < start || end > h.revision || h.revision-start > uint64(len(h.boxes)) {
		changes.overflow = true
		return
	}
	for i := start; i < end; i++ {
		changes.include(h.boxes[i%uint64(len(h.boxes))])
	}
}

// Rebuild the predecessor signature from every group. Missing bounds for
// any changed group leave its new revision in the signature, forcing a miss.
type shadowChanges struct {
	from            DescriptorWriteSignature
	bounds          geometry.AABB
	valid, overflow bool
	cpuPending      bool
}

func (c *shadowChanges) addGroup(f *DrawInstanceFrameData) {
	if d := &f.damage; d.valid && d.from+1 == f.revision {
		c.from.AddUint64(d.from)
		c.include(d.bounds)
	} else {
		c.from.AddUint64(f.revision)
	}
}

func (c *shadowChanges) include(b geometry.AABB) {
	for i, extent := range b.Extent {
		if !(extent >= 0 && matrix.Abs(b.Center[i])+extent <= matrix.FloatMax) {
			c.overflow = true
			return
		}
	}
	if c.valid {
		b = geometry.AABBUnion(c.bounds, b)
	}
	c.valid, c.bounds = true, b
}

// Only the caster data may differ. Moving the grid at the same time,
// changing a resource or skipping a capture takes the normal miss path.
func (e *staticShadowEntry) updateWithDamage(key staticShadowKey, frame uint64, c shadowChanges) (bool, shadowUpdate) {
	if key.paged && !key.refining && !e.key.refining && e.frame+1 == frame &&
		c.valid && !c.overflow && (e.key.instances != key.instances || e.key.boundsRevision != key.boundsRevision) {
		prev := key
		prev.instances = c.from
		prev.boundsRevision = e.key.boundsRevision
		if prev == e.key {
			e.key, e.frame = key, frame
			// Full draws with only bounded edits still warm the frame slots.
			// Otherwise a continuously moving caster could prevent all reuse.
			if e.stable < maxFramesInFlight {
				e.stable++
				return false, shadowUpdate{}
			}
			return shadowBoundsUpdate(key.matrix, c.bounds)
		}
	}
	return e.update(key, frame)
}

// Expand in light space to the page grid. Include the complete upstream
// depth range even when the caster itself is outside the camera frustum.
func shadowBoundsUpdate(m matrix.Mat4, bounds geometry.AABB) (bool, shadowUpdate) {
	if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
		return false, shadowUpdate{}
	}
	b := bounds.Transform(m)
	lo, hi := b.Min(), b.Max()
	var start, end [2]int
	for axis, size := range [2]int{lightDepthMapWidth, lightDepthMapHeight} {
		if !(lo[axis] >= -matrix.FloatMax && hi[axis] <= matrix.FloatMax && lo[axis] <= hi[axis]) {
			return false, shadowUpdate{}
		}
		scale := matrix.Float(size) / 2
		left, right := (lo[axis]+1)*scale-2, (hi[axis]+1)*scale+2
		start[axis] = int(matrix.Floor(max(0, min(matrix.Float(size), left))/shadowPageSize)) * shadowPageSize
		end[axis] = int(matrix.Ceil(max(0, min(matrix.Float(size), right))/shadowPageSize)) * shadowPageSize
	}
	u := shadowUpdate{x: start[0], y: start[1], w: end[0] - start[0], h: end[1] - start[1]}
	if u.w == 0 || u.h == 0 {
		return true, shadowUpdate{}
	}
	if u.pages() == shadowPages {
		return false, shadowUpdate{}
	}
	return false, u
}
