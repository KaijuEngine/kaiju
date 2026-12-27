// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"hash/maphash"
	"unsafe"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/scene_visibility"
)

// The capture journal covers one transition per instance group. Transfer
// its damage to every affected face before a busy frame can defer any draw.
// This history belongs to the atlas, never the directional cascade cache.
type localShadowCasters struct {
	view                     *RenderView
	eye                      matrix.Vec3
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
	var projection geometryProjection
	detailBudget := 12000 // same bounded traversal as directional placement repairs
	haveProjection := false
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
				skinned := g.Mesh.shadowSkin != nil && g.MaterialInstance != nil &&
					g.MaterialInstance.Shader != nil && g.MaterialInstance.Shader.data.Vertex == "depth_skinned.vert.spv" &&
					len(f.bound) > jointBinding
				if skinned {
					// Stock skinned depth reads only the world-space palette.
					// Changing the model record alone cannot move this caster.
					sig.AddInt(f.visibleCount)
					if !h.trackPoses(s, g.Mesh.shadowSkin) {
						// A return to the last valid pose must also clear any
						// depth written by the intervening unbounded pose.
						sig.AddInt(-1)
						d.all = true
					}
				}
				if d.groups >= len(h.revisions) {
					h.revisions = append(h.revisions, f.revision)
				} else if old := h.revisions[d.groups]; !skinned && old != f.revision {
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
				for binding, buf := range f.bound {
					if skinned && binding == jointBinding {
						continue
					}
					sig.AddUint64(maphash.Bytes(descriptorStringSeed, buf))
				}
				sig.AddPointer(unsafe.Pointer(g.static))
				if field := g.static; field != nil {
					if field.pages != nil {
						// ResetPages followed by the same selection changes the
						// upload version but leaves the caster set untouched.
						for k := range field.pages.chunks {
							spans := field.pages.chunks[k].shadow.spans
							sig.AddInt(len(spans))
							for _, r := range spans {
								sig.AddUint64(uint64(r.First)<<32 | uint64(r.Count))
							}
						}
					}
					if field.minPixels != 0 || field.maxPixels != 0 {
						if !haveProjection {
							projection = view.geometryProjection()
							haveProjection = true
						}
						scale := field.shadowDetailScale(projection.pixelScale)
						sig.AddUint64(uint64(floatWord(scale)))
						if !d.all && projection.eye != h.eye {
							d.all = !h.detailChanges(field, projection.eye, scale, &detailBudget)
						}
					}
				}
				if m := g.MaterialInstance; m != nil {
					d.all = d.all || m.motionTime || m.motionLight || m.motionView
					sig.AddPointer(unsafe.Pointer(m))
					sig.AddPointer(unsafe.Pointer(m.Shader))
					for _, t := range m.Textures {
						sig.AddPointer(unsafe.Pointer(t))
						if t != nil {
							// A deferred mask can become ready or be replaced on
							// the same Texture without an in-place pixel write.
							if t.native != nil {
								sig.AddUint64(maphash.Comparable(descriptorStringSeed, t.native))
							} else {
								sig.AddHandle(t.View.GpuHandle)
								sig.AddHandle(t.Sampler.GpuHandle)
							}
							sig.AddUint64(t.contentRevision)
						}
					}
				}
			}
		}
	}
	h.revisions = h.revisions[:d.groups]
	h.eye = projection.eye
	d.all = d.all || h.signature != sig
	h.signature = sig
	d.boxes = h.boxes
	return d
}

// Static caster detail follows camera distance even when both the light
// and placements are stationary. Include offscreen placements too. The
// per-face damage projection below will reject unrelated lights.
func (h *localShadowCasters) detailChanges(field *StaticInstances, eye matrix.Vec3, scale matrix.Float, budget *int) bool {
	if field.index == nil || !field.affine || (!field.ordered && !field.bounds.ContainsAABB(field.mesh.Bounds())) {
		return false
	}
	band := scene_visibility.DetailBand{Eye: eye, PixelScale: scale, MinPixels: field.minPixels, MaxPixels: field.maxPixels}
	var changed shadowChanges
	if !field.index.VisitDetailChanges(geometry.Frustum{}, band, h.eye, budget, func(id uint32) bool {
		if field.pages == nil || field.shadowSelected(id) {
			changed.include(field.shadowPlacementBounds(id))
		}
		return !changed.overflow
	}) {
		return false
	}
	if changed.valid {
		h.boxes = append(h.boxes, changed.bounds)
	}
	return true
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
	if !r.active {
		*r = localShadowRect{active: true, rect: matrix.Vec4{1, 1, -1, -1}, depth: 1}
	}
	pad := matrix.Float(2*localShadowGuard) / matrix.Float(size)
	if minW <= 0 {
		// The box straddles the eye plane. For visible points 0 < w <=
		// maxW, so a numerator entirely on one side of zero gives a
		// conservative inner edge. The opposite edge extends to the rim.
		r.depth = 0
		for axis := range 2 {
			lo, hi := corners[0][axis], corners[0][axis]
			for _, c := range corners[1:] {
				lo, hi = min(lo, c[axis]), max(hi, c[axis])
			}
			if lo <= 0 {
				lo = -maxW
			}
			if hi >= 0 {
				hi = maxW
			}
			r.rect[axis] = min(r.rect[axis], lo/maxW-pad)
			r.rect[axis+2] = max(r.rect[axis+2], hi/maxW+pad)
		}
		return
	}
	for _, c := range corners {
		w := 1 / c[3]
		x, y := c[0]*w, c[1]*w
		r.rect[0], r.rect[1] = min(r.rect[0], x-pad), min(r.rect[1], y-pad)
		r.rect[2], r.rect[3] = max(r.rect[2], x+pad), max(r.rect[3], y+pad)
		r.depth = min(r.depth, max(0, c[2]*w))
	}
}
