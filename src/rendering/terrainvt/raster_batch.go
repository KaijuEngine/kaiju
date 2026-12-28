package terrainvt

import (
	"image"

	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// RenderPage describes one full physical tile, including its border. The
// images supply dimensions only, never storage for the GPU result. Successive
// enabled layers occupy the same slot one LayerHeight farther down the atlas.
type RenderPage struct {
	Lo, Hi                  matrix.Vec3
	Triangles               []*Triangle
	AtlasOffset             image.Point
	LayerHeight             int
	Tile, Surface, Extended *image.NRGBA
}

// BatchRenderer consumes borrowed slices and triangle pointers synchronously.
// Before returning it must own all resources needed by queued GPU work and
// make direct writes visible before receiver reads. If a later CPU patch
// reclaims a queued slot in the same frame, the later patch must win.
// On error the CPU replaces the batch in the same physical slots.
type BatchRenderer interface {
	RenderRVTPages([]RenderPage) error
}

// SetBatchRenderer selects the accelerated renderer for this cache.
// Explicit CPU assets and unattached caches always use rasterSamples.
func (c *Cache) SetBatchRenderer(backend BatchRenderer) {
	if c.config.EffectiveWriterMode() == vt.WriterCPU {
		backend = nil
	}
	// A newly bound destination has no copy of the old GPU atlas. These
	// slots must be regenerated even if their inputs haven't changed.
	if c.stats.DirectResident != 0 {
		for id := range c.pages {
			if c.pages[id].direct {
				c.invalidate(id)
			}
		}
	}
	c.raster = rasterBatch{backend: backend}
	c.stats.GPUError = ""
}

func (c *Cache) UsesGPUWriter() bool { return c.raster.backend != nil }

const (
	maxBatchPages       = 64
	maxBatchPixelsBytes = 8 << 20
	maxBatchRefs        = 131072
)

type rasterBatch struct {
	backend   BatchRenderer
	jobs      []RenderPage
	refs      []*Triangle
	pages     [maxBatchPages]*virtualPage
	tileBytes int
}

func (b *rasterBatch) begin(c *Cache) {
	s := &c.stats
	s.CPUPages, s.BakedPages, s.GPUPages, s.GPUBatches, s.GPUFallbacks = 0, 0, 0, 0, 0
	s.DirectPages, s.DirectBytes = 0, 0
	b.tileBytes = len(c.tile.Pix)
	if c.surface != nil {
		b.tileBytes += len(c.surface.Pix)
	}
	if c.extended != nil {
		b.tileBytes += len(c.extended.Pix)
	}
}

func (b *rasterBatch) appendRefs(c *Cache, p *virtualPage) string {
	start := len(b.refs)
	for _, ref := range p.refs {
		t := &c.sources[ref.writer].triangles[ref.triangle]
		if t.Writer != nil {
			reason := ""
			switch {
			case t.GPUWriter == nil:
				reason = "writer has no GPU program"
			case t.GPUWriter.Unsupported != "":
				reason = t.GPUWriter.Unsupported
			case len(t.GPUWriter.Words) == 0:
				reason = "empty GPU writer program"
			}
			if reason != "" {
				clear(b.refs[start:])
				b.refs = b.refs[:start]
				return reason
			}
		}
		b.refs = append(b.refs, t)
	}
	return ""
}

// Prepare one candidate in priority order. The caller assigns a unique slot
// before another call can submit this job. Baked and unsupported pages take
// the normal CPU path, including the tighter per-texel coverage check.
func (b *rasterBatch) prepare(c *Cache, p *virtualPage) bool {
	if b.backend == nil || c.bake != nil && p.mip >= len(c.levels)-c.stats.BakedLevels {
		return false
	}
	if len(p.refs) > maxBatchRefs {
		c.stats.GPUFallbacks++
		c.stats.GPUError = "page exceeds GPU triangle budget"
		return false
	}
	if len(b.jobs) == maxBatchPages || (len(b.jobs)+1)*b.tileBytes > maxBatchPixelsBytes || len(b.refs)+len(p.refs) > maxBatchRefs {
		b.flush(c)
	}
	first := len(b.refs)
	if reason := b.appendRefs(c, p); reason != "" {
		c.stats.GPUFallbacks++
		c.stats.GPUError = reason
		return false
	}
	lo, hi := c.tileBounds(p)
	b.pages[len(b.jobs)] = p
	b.jobs = append(b.jobs, RenderPage{
		Lo: lo, Hi: hi, Triangles: b.refs[first:len(b.refs):len(b.refs)],
		Tile: c.tile, Surface: c.surface, Extended: c.extended,
		LayerHeight: c.Atlas.Rect.Dx(),
	})
	return true
}

func (b *rasterBatch) flush(c *Cache) {
	if len(b.jobs) == 0 {
		return
	}
	s := &c.stats
	for i := range b.jobs {
		b.jobs[i].AtlasOffset = c.slotOrigin(b.pages[i])
	}
	s.GPUBatches++
	if err := b.backend.RenderRVTPages(b.jobs); err != nil {
		s.GPUFallbacks += len(b.jobs)
		s.GPUError = err.Error()
		for i := range b.jobs {
			p := b.pages[i]
			if c.renderCPU(p) {
				c.writeCPU(p)
			} else {
				c.free = append(c.free, p.slot)
				p.slot = 0
				s.Updated--
			}
		}
	} else {
		// No readback. Conservative geometry bins can cover a page whose
		// texels all miss. The writer clears those texels to transparent.
		for i := range b.jobs {
			b.pages[i].direct = true
		}
		s.DirectResident += len(b.jobs)
		s.DirectPages += len(b.jobs)
		s.DirectBytes += len(b.jobs) * b.tileBytes
		s.GPUPages += len(b.jobs)
		s.GPULoaded += len(b.jobs)
	}
	clear(b.pages[:len(b.jobs)])
	clear(b.jobs)
	clear(b.refs)
	b.jobs = b.jobs[:0]
	b.refs = b.refs[:0]
}
