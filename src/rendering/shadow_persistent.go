package rendering

import (
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
)

// SetPersistentShadowPages opts a standard perspective view into page-local
// validity on the existing D16 attachments. As with SetStaticShadowCache,
// invalidate mutable caster resources explicitly. Enabling also enables the
// three prerequisites. Disabling leaves those settings available separately.
func (v *RenderView) SetPersistentShadowPages(enabled bool) {
	v.mutex.Lock()
	defer v.mutex.Unlock()
	o := &v.options
	if o.persistentPages == enabled && (!enabled || (o.incrementalShadows && o.shadowReceivers && v.geometry.staticShadows)) {
		return
	}
	o.persistentPages = enabled
	if enabled {
		o.incrementalShadows, o.shadowReceivers, v.geometry.staticShadows = true, true, true
	}
	v.geometry.shadowRevision++
}

const shadowSide = lightDepthMapWidth / shadowPageSize

// Pages share a certificate describing exactly which caster volume was
// rasterized. Slot zero is invalid. Recycling a certificate loses hits only.
type shadowPageTable struct {
	damage  shadowPageDamage
	tags    [shadowSide][shadowSide]uint8
	writers [shadowSide + 1]shadowWriter
	next    uint8
}

// Record disjoint changes before scrolling, in the incoming light space.
// Invalidating a union rectangle here can throw away an entire cascade
// when two uploads touch opposite corners.
type shadowPageDamage struct {
	matrix matrix.Mat4
	rows   [shadowSide]uint32
	full   bool
}

func (d *shadowPageDamage) add(b geometry.AABB) {
	if d.full {
		return
	}
	outside, u := shadowBoundsUpdate(d.matrix, b)
	if outside {
		return
	}
	if u.w == 0 {
		d.full = true
		return
	}
	mask := uint32((uint64(1)<<(u.w/shadowPageSize))-1) << (u.x / shadowPageSize)
	for y := u.y / shadowPageSize; y < (u.y+u.h)/shadowPageSize; y++ {
		d.rows[y] |= mask
	}
}

func (d *shadowPageDamage) apply(p *shadowPageTable) int {
	n := 0
	for y, row := range d.rows {
		if row == 0 {
			continue
		}
		for x := range p.tags[y] {
			if row&(1<<x) != 0 && p.tags[y][x] != 0 {
				p.tags[y][x] = 0
				n++
			}
		}
	}
	return n
}

type shadowWriter struct {
	depth shadowDepthVolume
	hull  shadowHull
}

func (p *shadowPageTable) shift(dx, dy int) int {
	if dx == 0 && dy == 0 {
		return 0
	}
	var moved [shadowSide][shadowSide]uint8
	evicted := 0
	for y := range p.tags {
		for x, id := range p.tags[y] {
			if id == 0 {
				continue
			}
			if uint(x+dx) >= shadowSide || uint(y+dy) >= shadowSide {
				evicted++
			} else {
				moved[y+dy][x+dx] = id
			}
		}
	}
	p.tags = moved
	return evicted
}

func (p *shadowPageTable) invalidate(area shadowUpdate) int {
	count := 0
	for y := area.y / shadowPageSize; y < (area.y+area.h)/shadowPageSize; y++ {
		for x := area.x / shadowPageSize; x < (area.x+area.w)/shadowPageSize; x++ {
			if p.tags[y][x] != 0 {
				count++
				p.tags[y][x] = 0
			}
		}
	}
	return count
}

func (p *shadowPageTable) stamp(area shadowUpdate, w shadowWriter) int {
	id := p.next%shadowSide + 1
	p.next = id
	evicted := 0
	if p.writers[id] != (shadowWriter{}) {
		for y := range p.tags {
			for x, tag := range p.tags[y] {
				if tag == id {
					p.tags[y][x] = 0
					evicted++
				}
			}
		}
	}
	p.writers[id] = w
	for y := area.y / shadowPageSize; y < (area.y+area.h)/shadowPageSize; y++ {
		for x := area.x / shadowPageSize; x < (area.x+area.w)/shadowPageSize; x++ {
			p.tags[y][x] = id
		}
	}
	return evicted
}

// A receiver can never need a caster downstream of itself. All the hull
// planes face upstream (nz <= 0). Bound the maximum receiver Z inside a
// page using each current plane, then prove the entire upstream column
// fits inside the previous writer's volume. Coordinates exclude translation.
func (w shadowWriter) containsColumn(m matrix.Mat4, x, y int, need shadowWriter) bool {
	const half = 1.0 / shadowSide
	cx, cy := (2*matrix.Float(x)+1)*half-1-m[12], (2*matrix.Float(y)+1)*half-1-m[13]
	guard := matrix.Float(.00001) * (1 + matrix.Abs(m[12]) + matrix.Abs(m[13]) + matrix.Abs(m[14]))
	z := need.depth.end - m[14]
	for _, n := range need.hull {
		if n[2] < -.0001 {
			hi := cx*n[0] + cy*n[1] + n[3] + half*(matrix.Abs(n[0])+matrix.Abs(n[1])) + guard
			z = min(z, hi/(-n[2]))
		}
	}
	if !(z <= w.depth.end-m[14]) {
		return false
	}
	for _, n := range w.hull {
		if n == (matrix.Vec4{}) {
			continue
		}
		lo := cx*n[0] + cy*n[1] + n[3] - half*(matrix.Abs(n[0])+matrix.Abs(n[1]))
		if !(lo+n[2]*z >= guard) {
			return false
		}
	}
	return true
}

// Coalesce misses so the draw list is submitted at most once. Hits inside
// that rectangle are reported as rasterized too. The scissor and the clear
// always cover exactly the same pages.
func (p *shadowPageTable) request(m matrix.Mat4, s *shadowReceiverSlice, area shadowUpdate, need shadowWriter) (shadowUpdate, int) {
	var checked, covered [shadowSide + 1]bool
	checked[0] = true
	x0, y0, x1, y1 := shadowSide, shadowSide, 0, 0
	hits := 0
	for y := area.y / shadowPageSize; y < (area.y+area.h)/shadowPageSize; y++ {
		for x := area.x / shadowPageSize; x < (area.x+area.w)/shadowPageSize; x++ {
			id := p.tags[y][x]
			w := &p.writers[id]
			if !checked[id] {
				checked[id] = true
				covered[id] = w.depth.covers(s, m) && w.hull.covers(s, m)
			}
			if covered[id] || (id != 0 && w.containsColumn(m, x, y, need)) {
				hits++
				continue
			}
			x0, y0, x1, y1 = min(x, x0), min(y, y0), max(x+1, x1), max(y+1, y1)
		}
	}
	if x0 >= x1 {
		return shadowUpdate{}, hits
	}
	return shadowUpdate{x: x0 * shadowPageSize, y: y0 * shadowPageSize, w: (x1 - x0) * shadowPageSize, h: (y1 - y0) * shadowPageSize, repair: true}, hits
}

// Match the complete light-space lattice, including Z quantization, caster
// resources and selected detail. A queued refinement alone changes no texel.
func (e *staticShadowEntry) pageTransition(key staticShadowKey, frame uint64, pass *RenderPassGroup, c *shadowChanges) (shift, damage shadowUpdate, valid bool) {
	if e.pages == nil || e.frame+1 != frame || c.residency.uncertain || c.overflow {
		return
	}
	old := e.key
	if c.residency.uploaded || c.residency.evicted {
		if c.residency.damage == nil || c.residency.damage.full {
			return
		}
		old.evictions = key.evictions
	}
	old.refining = key.refining
	if old.projection.eye != key.projection.eye || old.membership != key.membership {
		area, safe := e.placementUpdate(key, frame, pass, c)
		if !safe {
			return
		}
		damage = area
		old.projection.eye = key.projection.eye
		old.membership = key.membership
	} else if old.instances != key.instances || old.boundsRevision != key.boundsRevision {
		if !c.valid || old.instances != c.from {
			return
		}
		outside, area := shadowBoundsUpdate(key.matrix, c.bounds)
		if !outside && area.w == 0 {
			return
		}
		damage = area
		old.instances, old.boundsRevision = key.instances, key.boundsRevision
	}
	if old == key {
		return shift, damage, true
	}
	shift = shadowStrip(old, key)
	return shift, damage, shift.w != 0
}

func (g *GPUDevice) drawPersistentPages(view RenderViewFrame, pass *RenderPassGroup, lights LightsForRender, cascade int, key staticShadowKey, changes *shadowChanges, slice *shadowReceiverSlice, stats *ShadowCacheCounters, ubo *GlobalShaderData) bool {
	s := &g.passes
	e, table := &s.shadowCache[cascade], &s.shadowPageTables[cascade]
	frame := g.geometry.frame
	area := slice.coverage()
	writer := shadowWriter{depth: slice.volume(key.matrix, false), hull: slice.hull(key.matrix, e.fastTurn(key))}
	if writer.depth.end == 0 {
		writer.depth.end = 1
	}
	shift, damage, valid := e.pageTransition(key, frame, pass, changes)
	evicted, invalid, hits := 0, 0, 0
	draw := area
	if valid {
		evicted = table.shift(shift.dx/shadowPageSize, shift.dy/shadowPageSize)
		invalid = table.invalidate(damage)
		if d := changes.residency.damage; d != nil {
			invalid += d.apply(table)
		}
		draw, hits = table.request(key.matrix, slice, area, writer)
		if draw.w == 0 && shift.w != 0 && !key.ring {
			// The copy path records transfers before a render pass.
			draw = shadowUpdate{x: area.x, y: area.y, w: shadowPageSize, h: shadowPageSize, repair: true}
		}
	} else {
		if e.pages != nil {
			invalid = table.invalidate(shadowUpdate{w: lightDepthMapWidth, h: lightDepthMapHeight})
		}
		*table = shadowPageTable{}
		*e = staticShadowEntry{pages: table}
	}
	if stats != nil {
		stats.RequestedPages += uint16(area.pages())
		stats.InvalidatedPages += uint16(invalid)
		stats.HitPages += uint16(hits)
		stats.Persistent++
	}
	e.frame, e.key, e.fullCut = frame, key, true
	e.stable = min(maxFramesInFlight, e.stable+1)
	if valid && key.ring {
		e.origin = e.origin.shift(shift)
	}
	if draw.w == 0 {
		if !key.refining || g.refreshShadowFeedback(view, pass, lights) {
			if key.ring {
				ubo.ShadowOrigins |= e.origin.pack(cascade)
			}
			if stats != nil {
				stats.Cached++
				stats.EvictedPages += uint16(evicted)
				if key.refining {
					stats.Feedback++
				}
			}
			s.geometry.ShadowPagesReused += shadowPages
			return true
		}
		valid = false
		draw = area
	}
	if !valid || draw.pages() == area.pages() {
		// The normal pass clears the entire attachment outside the crop too.
		clear(table.tags[:])
		e.origin = shadowOrigin{}
		s.geometry.FullCascades++
		s.geometry.ShadowPagesUpdated += shadowPages
		if stats != nil {
			stats.Full++
		}
	} else {
		draw.dx, draw.dy = shift.dx, shift.dy
		s.shadowUpdate, s.shadowFullSelection = draw, true
		s.shadowPatches.prepare(draw, e.origin)
		s.geometry.ShadowPatches += s.shadowPatches.count
		if key.ring {
			s.geometry.RingCascades++
		}
		if shift.w != 0 {
			s.geometry.ScrolledCascades++
			if shift.dx != 0 && shift.dy != 0 {
				s.geometry.DiagonalCascades++
			}
		} else {
			s.geometry.LocalCascades++
		}
		s.geometry.ShadowPagesUpdated += draw.pages()
		s.geometry.ShadowPagesReused += shadowPages - draw.pages()
		if stats != nil {
			stats.Partial++
		}
	}
	if key.ring {
		ubo.ShadowOrigins |= e.origin.pack(cascade)
	}
	// Keep the scroll displacement out of the caster frustum. Unlike an
	// ordinary scroll this is one explicit rectangle, not two edge strips.
	draw.dx, draw.dy = 0, 0
	s.shadowCoverage, s.shadowDepth, e.hull = draw, writer.depth, writer.hull
	evicted += table.stamp(draw, writer)
	if stats != nil {
		stats.RasterPages += uint16(draw.pages())
		stats.EvictedPages += uint16(evicted)
	}
	before := len(g.Painter.writtenCommands)
	s.shadowFailed = false
	g.DrawView(pass.renderPass, pass.draws, lights, s.shadows[:], view, view.LayerMask())
	if s.shadowFailed || len(g.Painter.writtenCommands) == before {
		*e = staticShadowEntry{}
		if stats != nil {
			stats.Fallback++
		}
	}
	return false
}
