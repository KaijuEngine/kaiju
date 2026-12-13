package rendering

// SetShadowRing enables copy-free scrolling for incremental directional
// shadows. All receivers must use the ring-aware cascadePCF in kaiju.glsl.
// A full redraw restores the identity mapping, including on mode changes.
func (v *RenderView) SetShadowRing(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	if v.options.shadowRing != enabled {
		v.options.shadowRing = enabled
		v.geometry.shadowRevision++
	}
}

// Logical texels map to (texel + origin) modulo the attachment extent.
// A positive camera-grid displacement moves retained texels to higher
// logical addresses, so subtract it to leave physical memory untouched.
type shadowOrigin struct{ x, y int }

func (o shadowOrigin) shift(u shadowUpdate) shadowOrigin {
	return shadowOrigin{
		(o.x - u.dx + lightDepthMapWidth) % lightDepthMapWidth,
		(o.y - u.dy + lightDepthMapHeight) % lightDepthMapHeight,
	}
}

// The previously unused std140 word after cascadeCount holds three pairs
// of 5-bit page coordinates. The per-slot UBO starts at zero each frame.
func (o shadowOrigin) pack(cascade int) uint32 {
	return uint32(o.x/shadowPageSize|(o.y/shadowPageSize)<<5) << (10 * cascade)
}

type shadowPatch struct {
	area shadowUpdate
	// Offset the full-resolution viewport, keeping clip and culling space
	// logical. Only the render area and scissor use physical coordinates.
	vx, vy int
}

type shadowPatches struct {
	patches [8]shadowPatch // two non-overlapping strips, each split at both seams
	count   int
}

func (p *shadowPatches) prepare(u shadowUpdate, origin shadowOrigin) {
	p.count = 0
	for _, r := range [...]shadowUpdate{u, u.second()} {
		for y := r.y; y < r.y+r.h; {
			py := (y + origin.y) % lightDepthMapHeight
			h := min(r.y+r.h-y, lightDepthMapHeight-py)
			for x := r.x; x < r.x+r.w; {
				px := (x + origin.x) % lightDepthMapWidth
				w := min(r.x+r.w-x, lightDepthMapWidth-px)
				p.patches[p.count] = shadowPatch{
					area: shadowUpdate{x: px, y: py, w: w, h: h},
					vx:   px - x, vy: py - y,
				}
				p.count++
				x += w
			}
			y += h
		}
	}
}
