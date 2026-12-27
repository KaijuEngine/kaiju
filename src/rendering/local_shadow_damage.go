// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"hash/maphash"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// The capture journal covers one transition per instance group. Transfer
// its damage to every affected face before a busy frame can defer any draw.
// This history belongs to the atlas, never the directional cascade cache.
type localShadowCasters struct {
	view                     *RenderView
	revision, boundsRevision uint64
	signature                DescriptorWriteSignature
	revisions                []uint64
	boxes                    []geometry.AABB
}

type localShadowDamage struct {
	view   *RenderView
	all    bool
	groups int
	boxes  []geometry.AABB
}

func (a *localShadowAtlas) damage(view RenderViewFrame, pass *RenderPassGroup) localShadowDamage {
	v := view.Key()
	h := &a.casters
	h.boxes = h.boxes[:0]
	d := localShadowDamage{view: v, all: v != h.view}
	if v != nil {
		v.mutex.RLock()
		var changes shadowChanges
		v.geometry.shadowBounds.collect(h.boundsRevision, view.shadowBoundsRevision, &changes)
		d.all = d.all || changes.overflow || v.geometry.shadowRevision != h.revision
		h.revision = v.geometry.shadowRevision
		v.mutex.RUnlock()
		if changes.valid {
			h.boxes = append(h.boxes, changes.bounds)
		}
	}
	h.view, h.boundsRevision = v, view.shadowBoundsRevision
	sig := NewDescriptorWriteSignature()
	sig.AddUint64(uint64(view.LayerMask()))
	sig.AddInt(int(view.Options.ViewMode))
	if pass != nil {
		for i := range pass.draws {
			draw := &pass.draws[i]
			for j := range draw.instanceGroups {
				g := &draw.instanceGroups[j]
				if g.destroyed || !g.MatchesLayer(view.LayerMask()) {
					continue
				}
				s := g.viewStates[v]
				if s == nil || !s.frameData.ready || g.Mesh == nil || !g.Mesh.IsReady() {
					d.all = true
					continue
				}
				f := &s.frameData
				if d.groups >= len(h.revisions) {
					h.revisions = append(h.revisions, f.revision)
				} else if old := h.revisions[d.groups]; old != f.revision {
					if f.damage.valid && old == f.damage.from && old+1 == f.revision {
						if r := f.damage.regions; r != nil && r.count > 0 {
							h.boxes = append(h.boxes, r.boxes[:r.count]...)
						} else {
							h.boxes = append(h.boxes, f.damage.bounds)
						}
					} else {
						d.all = true
					}
					h.revisions[d.groups] = f.revision
				}
				d.groups++
				// A change in stream order, mesh, material, skin palette or
				// static placements cannot be localized by the model journal.
				sig.AddPointer(unsafe.Pointer(s))
				sig.AddPointer(unsafe.Pointer(g.Mesh))
				sig.AddUint64(uint64(g.Mesh.geometryRevision))
				sig.AddUint64(uint64(g.Mesh.topologyRevision))
				for _, buf := range f.bound {
					sig.AddUint64(maphash.Bytes(descriptorStringSeed, buf))
				}
				sig.AddPointer(unsafe.Pointer(g.static))
				if g.static != nil && g.static.pages != nil {
					for k := range g.static.pages.chunks {
						sig.AddUint64(g.static.pages.chunks[k].shadow.version)
					}
				}
				if m := g.MaterialInstance; m != nil {
					d.all = d.all || m.motionTime || m.motionLight || m.motionView
					sig.AddPointer(unsafe.Pointer(m))
					sig.AddPointer(unsafe.Pointer(m.Shader))
					for _, t := range m.Textures {
						sig.AddPointer(unsafe.Pointer(t))
						if t != nil {
							sig.AddUint64(t.contentRevision)
						}
					}
				}
			}
		}
	}
	h.revisions = h.revisions[:d.groups]
	d.all = d.all || h.signature != sig
	h.signature = sig
	d.boxes = h.boxes
	return d
}

type localShadowRect struct {
	rect   matrix.Vec4 // NDC min X, min Y, max X, max Y
	depth  matrix.Float
	active bool
}

// A local caster outside the light volume cannot lie between the light and
// a lit surface. Reject it before projecting eight corners per cube face.
func (p *localShadowProjection) intersects(b geometry.AABB) bool {
	var d2 matrix.Float
	for i, x := range p.position {
		d := max(0, matrix.Abs(x-b.Center[i])-b.Extent[i])
		d2 += d * d
	}
	return d2 <= p.far*p.far
}

// For a box fully in front of the light the extrema of each projected
// coordinate lie at corners. Clip using homogeneous half-spaces first:
// a box spanning the apex cannot safely be divided by w. Retain the union
// and nearest depth across all changes awaiting an actual tile refresh.
func (r *localShadowRect) include(m matrix.Mat4, b geometry.AABB, size int) {
	var corners [8]matrix.Vec4
	lo, hi := b.Min(), b.Max()
	var minW, maxW matrix.Float = matrix.FloatMax, -matrix.FloatMax
	reject := uint8(63)
	for i := range corners {
		p := lo
		for k := range 3 {
			if i&(1<<k) != 0 {
				p[k] = hi[k]
			}
		}
		c := matrix.Mat4MultiplyVec4(m, p.AsVec4WithW(1))
		corners[i] = c
		minW, maxW = min(minW, c[3]), max(maxW, c[3])
		var mask uint8
		for j, s := range [...]matrix.Float{c[3] + c[0], c[3] - c[0], c[3] + c[1], c[3] - c[1], c[2], c[3] - c[2]} {
			if s < 0 {
				mask |= 1 << j
			}
		}
		reject &= mask
	}
	if reject != 0 || maxW <= 0 {
		return
	}
	if minW <= 0 {
		*r = localShadowRect{active: true, rect: matrix.Vec4{-1, -1, 1, 1}}
		return
	}
	if !r.active {
		*r = localShadowRect{active: true, rect: matrix.Vec4{1, 1, -1, -1}, depth: 1}
	}
	pad := matrix.Float(2*localShadowGuard) / matrix.Float(size)
	for _, c := range corners {
		w := 1 / c[3]
		x, y := c[0]*w, c[1]*w
		r.rect[0], r.rect[1] = min(r.rect[0], x-pad), min(r.rect[1], y-pad)
		r.rect[2], r.rect[3] = max(r.rect[2], x+pad), max(r.rect[3], y+pad)
		r.depth = min(r.depth, max(0, c[2]*w))
	}
}
