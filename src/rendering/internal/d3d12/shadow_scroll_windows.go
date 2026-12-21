//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package d3d12

// ShadowScroll reuses one device-local transfer buffer across cascades.
// Depth resources require whole-subresource copies. Offset the two placed
// footprints by the displacement in bytes, so all overlapping texels land
// at their new coordinates. The caller clears the newly exposed strips.
type ShadowScroll struct {
	owner  *Device
	buffer uintptr
	bytes  int
}

func (s *ShadowScroll) Close() {
	if s.buffer != 0 {
		s.owner.retire(s.buffer)
		*s = ShadowScroll{}
	}
}

func (s *ShadowScroll) Move(t *Target, dx, dy int) bool {
	if t == nil || !t.depthSRV || t.active || t.image == 0 || !t.owner.recording ||
		dx <= -t.width || dx >= t.width || dy <= -t.height || dy >= t.height {
		return false
	}
	d := t.owner
	fp := footprint(0, t.format, t.width, t.height)
	delta := dy*int(fp.rowPitch) + 4*dx
	if delta%512 != 0 {
		return false
	}
	size := int(fp.rowPitch) * t.height
	if s.bytes < size+max(delta, -delta) || d != s.owner {
		s.Close()
		buf, err := d.buffer(2*size, heapDefault, resourceCopyDest)
		if err != nil {
			return false
		}
		s.owner, s.buffer, s.bytes = d, buf, 2*size
	}
	image := copyLocation{resource: t.image}
	fp.resource, fp.offset = s.buffer, uint64(max(delta, 0))
	d.transition(t.image, targetRead, resourceCopySource)
	d.copyTexture(fp, image)
	d.transition(t.image, resourceCopySource, resourceCopyDest)
	d.transition(s.buffer, resourceCopyDest, resourceCopySource)
	fp.offset = uint64(max(-delta, 0))
	d.copyTexture(image, fp)
	d.transition(s.buffer, resourceCopySource, resourceCopyDest)
	d.transition(t.image, resourceCopyDest, targetRead)
	return true
}
