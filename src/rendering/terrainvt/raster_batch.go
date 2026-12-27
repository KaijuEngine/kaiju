package terrainvt

import (
	"image"

	"kaijuengine.com/matrix"
	vt "kaijuengine.com/rendering/virtual_texture"
)

// RenderPage holds one full tile, including its border. Triangle pointers
// remain valid until RenderRVTPages returns. Output images are tightly packed.
type RenderPage struct {
	Lo, Hi                  matrix.Vec3
	Triangles               []*Triangle
	Tile, Surface, Extended *image.NRGBA
}

// BatchRenderer must complete synchronously. A failed batch is discarded
// entirely and the CPU rasterizer renders its pages with the same inputs.
type BatchRenderer interface {
	RenderRVTPages([]RenderPage) error
}

// SetBatchRenderer selects the accelerated renderer for this cache.
// Explicit CPU assets and unattached caches always use rasterSamples.
func (c *Cache) SetBatchRenderer(backend BatchRenderer) {
	if c.config.EffectiveWriterMode() == vt.WriterCPU {
		backend = nil
	}
	c.raster = rasterBatch{backend: backend}
}

// UsesGPUWriter reports whether this cache attempts accelerated rasterization.
// Individual pages can still require the CPU evaluator.
func (c *Cache) UsesGPUWriter() bool { return c.raster.backend != nil }

// Bound temporary images and indexed geometry independently from the
// physical pool. In particular a volume-wide mip can touch every triangle.
const (
	maxBatchPages       = 64
	maxBatchPixelsBytes = 8 << 20
	maxBatchRefs        = 131072
)

type rasterBatch struct {
	backend     BatchRenderer
	jobs        []RenderPage
	refs        []*Triangle
	pages       [maxBatchPages]*virtualPage
	until, next int
}

func (b *rasterBatch) begin(s *Stats) {
	s.CPUPages, s.BakedPages, s.GPUPages, s.GPUBatches, s.GPUFallbacks = 0, 0, 0, 0, 0
	b.next, b.until = 0, 0
	b.jobs = b.jobs[:0]
}

func (b *rasterBatch) take(c *Cache, p *virtualPage) bool {
	if b.next >= len(b.jobs) || b.pages[b.next] != p {
		return false
	}
	job := &b.jobs[b.next]
	b.pages[b.next] = nil
	b.next++
	// Swap the scratch buffers into the normal publish path. Upload,
	// compression and eviction are identical to the CPU path.
	c.tile, job.Tile = job.Tile, c.tile
	c.surface, job.Surface = job.Surface, c.surface
	c.extended, job.Extended = job.Extended, c.extended
	return true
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

// Look ahead only as far as this update could publish. Empty pages don't
// consume publication budget, so the caller can schedule another batch
// when more candidates are needed. Already resident pages count toward
// capacity but never consume raster or upload budget.
func (b *rasterBatch) schedule(c *Cache, rank, capacity, budget int) {
	b.next, b.until = 0, rank
	b.jobs = b.jobs[:0]
	b.refs = b.refs[:0]
	bytes := len(c.tile.Pix)
	if c.surface != nil {
		bytes += len(c.surface.Pix)
	}
	if c.extended != nil {
		bytes += len(c.extended.Pix)
	}
	limit := min(maxBatchPages, maxBatchPixelsBytes/bytes)
	for b.until < len(c.order) && capacity > 0 && budget > 0 && len(b.jobs) < limit {
		p := &c.pages[c.order[b.until]]
		if !p.empty && p.slot == 0 && len(p.refs) <= maxBatchRefs && len(p.refs)+len(b.refs) > maxBatchRefs {
			break
		}
		b.until++
		if p.empty || len(p.refs) == 0 {
			continue
		}
		capacity--
		if p.slot != 0 {
			continue
		}
		budget--
		if c.bake != nil && p.mip >= len(c.levels)-c.stats.BakedLevels {
			continue
		}
		if len(p.refs) > maxBatchRefs {
			c.stats.GPUFallbacks++
			c.stats.GPUError = "page exceeds GPU triangle budget"
			continue
		}
		first := len(b.refs)
		if reason := b.appendRefs(c, p); reason != "" {
			c.stats.GPUFallbacks++
			c.stats.GPUError = reason
			continue
		}
		i := len(b.jobs)
		if i < cap(b.jobs) {
			b.jobs = b.jobs[:i+1]
		} else {
			b.jobs = append(b.jobs, RenderPage{})
		}
		job := &b.jobs[i]
		if job.Tile == nil {
			job.Tile = image.NewNRGBA(c.tile.Rect)
			if c.surface != nil {
				job.Surface = image.NewNRGBA(c.surface.Rect)
			}
			if c.extended != nil {
				job.Extended = image.NewNRGBA(c.extended.Rect)
			}
		}
		job.Lo, job.Hi = c.tileBounds(p)
		job.Triangles = b.refs[first:]
		b.pages[i] = p
	}
	if len(b.jobs) == 0 {
		return
	}
	c.stats.GPUBatches++
	err := b.backend.RenderRVTPages(b.jobs)
	// The backend is synchronous. Avoid retaining meshes after removal.
	clear(b.refs)
	for i := range b.jobs {
		b.jobs[i].Triangles = nil
	}
	if err != nil {
		c.stats.GPUFallbacks += len(b.jobs)
		c.stats.GPUError = err.Error()
		clear(b.pages[:len(b.jobs)])
		b.jobs = b.jobs[:0]
	}
}
