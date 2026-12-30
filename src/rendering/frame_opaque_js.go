// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"bytes"
	"slices"
	"strings"

	"kaijuengine.com/rendering/gpu_enums"
)

// Keep snapshots for one primary view. The selector and binding code
// still run, including streaming feedback. Only a contiguous prefix of
// unsubmitted commands with exactly the same inputs may be replaced.
type webOpaqueCache struct {
	color, depth *webTexture
	last, next   webOpaqueInputs
	frame, used  uint64
	camera       [128]byte // packed view and projection matrices
	saved        bool
}

type webOpaqueInputs struct {
	view          *RenderView
	bg            [4]float32
	width, height int
	reversed      bool
	data          []byte
	draws         []webOpaqueDraw
	spans         []webOpaqueSpan
	triangles     uint64
}

type webOpaqueDraw struct {
	bind         webBindingKey
	texture      [webMaxTextures]uint64
	shadow       [MaxCascades]uint64
	local, sky   uint64
	end, dataEnd int
}

type webOpaqueSpan struct {
	mesh                              *webMesh
	revision                          uint64
	first, count, instance, instances uint32
}

func (s *webOpaqueInputs) equal(t *webOpaqueInputs) bool {
	return s.view == t.view && s.bg == t.bg && s.width == t.width && s.height == t.height &&
		s.reversed == t.reversed && bytes.Equal(s.data, t.data) &&
		slices.Equal(s.draws, t.draws) && slices.Equal(s.spans, t.spans)
}

// Limit reuse to the engine's generated, rigid, opaque material programs.
// renderer_wgsl emits the time input as g[17].w. Unknown stages and any
// clock-dependent program end the prefix, even if geometry is unchanged.
func webReusableShader(k webPipelineKey, code string) bool {
	return k.pass == "opaque" && k.test && k.write && !k.blend && k.storage == 0 &&
		!k.geometryDebug && k.topology == gpu_enums.PrimitiveTopologyTriangleList &&
		k.shader != nil && strings.HasPrefix(k.shader.data.Name, "material/") &&
		strings.Contains(code, webMeshBindings) && strings.Contains(code, "let world = modelMatrix(base);") &&
		!strings.Contains(code, "g[17") && !k.shader.data.samplesScene
}

func (c *webOpaqueCache) close() {
	c.color.Close()
	c.depth.Close()
	*c = webOpaqueCache{}
}

// Let temporary movement keep the allocations warm, but don't retain
// attachments or references to an old scene after leaving the view.
func (c *webOpaqueCache) retire(frame uint64) {
	if c.frame != 0 && (c.frame != frame || c.used != 0 && frame-c.used > 60) {
		c.close()
	}
}

func (p *webPass) beginOpaque(bg [4]float32) {
	b := p.b
	// Two extra attachments cost 12 bytes per pixel. Bound them to ~25 MiB.
	if b.draws.frame == 0 || p.width*p.height > 2048*1080 || p.view.ViewMode() != RenderViewModeNormal ||
		p.view.Key() == nil || p.view.View.GeometryView() != GeometryShaded || p.view.View.GeometryFrozen() {
		return
	}
	p.trackOpaque(&b.opaque, bg)
}

func (p *webPass) trackOpaque(c *webOpaqueCache, bg [4]float32) {
	b := p.b
	const clock = 17*16 + 12
	if c.frame == b.bindingFrame || p.globals.size < clock+4 || p.globals.size+p.lightGrid.size > webOpaqueLimit {
		return
	}
	r := p.globals
	global := b.arena[r.page].data[r.offset : r.offset+r.size]
	camera := [128]byte(global)
	moving := c.frame != 0 && c.camera != camera
	c.camera = camera
	c.frame = b.bindingFrame
	if moving {
		c.saved = false
		return
	}
	s := &c.next
	clear(s.draws)
	clear(s.spans)
	*s = webOpaqueInputs{view: p.view.Key(), bg: bg, width: p.width, height: p.height, reversed: b.reversedZ,
		data: s.data[:0], draws: s.draws[:0], spans: s.spans[:0]}
	// Compare the actual packed globals and light grid, not offsets into
	// the transient upload arena. The fourth component of g[17] is Time.
	s.data = append(s.data, global[:clock]...)
	s.data = append(s.data, global[clock+4:]...)
	if r = p.lightGrid; r.size != 0 {
		s.data = append(s.data, b.arena[r.page].data[r.offset:r.offset+r.size]...)
	}
	p.cache = c
}

const webOpaqueLimit = 1 << 20

func (s *webOpaqueInputs) add(m *webMesh, first, n, base, count uint32) {
	s.spans = append(s.spans, webOpaqueSpan{m, m.revision, first, n, base, count})
	s.triangles += uint64(n/3) * uint64(count)
}

func (p *webPass) recordOpaque(k webBindingKey, mesh *webMesh, instances []byte, ranges []geometryRange, num, count, first uint32) {
	s := &p.cache.next
	if !k.pipeline.reusable || num == 0 || k.depth != nil || k.scene != nil ||
		len(s.data)+len(instances)+len(p.push) > webOpaqueLimit {
		p.finishOpaque()
		return
	}
	d := webOpaqueDraw{bind: k}
	d.bind.globals.offset, d.bind.instances.offset, d.bind.push.offset, d.bind.lightGrid.offset = 0, 0, 0, 0
	for i, t := range k.textures {
		if t != nil {
			// Keep the prefix independent of intermittently updated views.
			// A second snapshot is valid only after restoring the exact
			// same prefix, and only within the same total pixel budget.
			if t.rendered != 0 && p.cache == &p.b.opaque {
				if !p.finishOpaque() || p.width*p.height > 1024*1080 {
					return
				}
				p.trackOpaque(&p.b.afterTarget, p.b.opaque.last.bg)
				if p.cache == nil {
					return
				}
				s = &p.cache.next
			}
			d.texture[i] = t.revision
		}
	}
	for i, t := range k.shadows {
		if t != nil {
			d.shadow[i] = t.revision
		}
	}
	if k.localDepth != nil {
		d.local = k.localDepth.revision
	}
	if k.sky != nil {
		d.sky = k.sky.revision
	}
	s.data = append(s.data, instances...)
	s.data = append(s.data, p.push[:]...)
	if len(ranges) == 0 {
		s.add(mesh, first, num, 0, count)
	} else {
		for _, r := range ranges {
			m := mesh
			if block := r.page.block; block != nil {
				m = &block.native.(*webGeometryBuffer).mesh
			}
			s.add(m, r.first, r.count, r.instance, r.instances)
		}
	}
	d.end, d.dataEnd = len(s.spans), len(s.data)
	s.draws = append(s.draws, d)
}

// finishOpaque reports whether the previous frame's snapshot was restored.
func (p *webPass) finishOpaque() bool {
	c := p.cache
	if c == nil {
		return false
	}
	p.cache = nil
	// Small batches rarely justify two copies and a render pass boundary.
	if p.batch == nil || c.next.triangles < 100000 {
		c.saved = false
		return false
	}
	// Don't split the pass or pay for copies while the camera is moving.
	// Save on the second identical frame and reuse from the third.
	match := c.used+1 == c.frame && c.next.equal(&c.last)
	c.used = c.frame
	c.next, c.last = c.last, c.next
	if !match {
		c.saved = false
		return false
	}
	b := p.b
	restored := c.saved
	if restored {
		p.batch.data = p.batch.data[:0]
	} else {
		p.flushBatch()
		b.resize(&c.color, p.width, p.height, p.color.format, p.color.bpp)
		b.resize(&c.depth, p.width, p.height, p.depth.format, p.depth.bpp)
	}
	p.encoder.Call("end")
	copyImage := func(src, dst *webTexture) {
		if c.saved {
			src, dst = dst, src
		}
		b.encoder.Call("copyTextureToTexture", webDict{"texture": src.handle}, webDict{"texture": dst.handle}, []any{p.width, p.height, 1})
	}
	copyImage(p.color, c.color)
	copyImage(p.depth, c.depth)
	c.saved = true
	p.resume(false)
	return restored
}
