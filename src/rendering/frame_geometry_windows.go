//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"container/list"
	"fmt"
	"unsafe"

	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering/internal/d3d12"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// Keep the always-resident roots in the mesh cache. The detail cache
// shares pages across instances and views. Never evict a page after it
// has been referenced by a command in the current submission.
type directGeometry struct {
	stats                   GeometryStats
	streaming               GeometryStreamingStats
	slot                    int
	pending, detached       [2]int
	blocked                 bool
	originals               map[*virtualMesh]*directPage
	evictions               uint64
	pages                   map[*geometryPage]*directPage
	lru                     list.List
	generation              uint64
	cuts                    []directCut
	nextCut                 int
	cutID                   uint64
	debug                   []byte
	frame                   uint64
	used, pinned, remaining int
	settings                vg.Settings
	expanded                []bool
	scratch                 *geometryPageScratch
}
type directPage struct {
	mesh  *d3d12.Mesh
	size  int
	last  uint64
	key   *geometryPage
	node  *list.Element
	cutID uint64
}

func (g *directGeometry) close() {
	for _, p := range g.pages {
		p.mesh.Close()
	}
	for _, p := range g.originals {
		p.mesh.Close()
	}
	*g = directGeometry{}
}

// Begin follows the allocator fence. Mesh.Close retires a committed buffer
// with the recording slot, so charge that slot until it is reclaimed.
func (g *directGeometry) begin(device *GPUDevice, slot int, settings vg.Settings) {
	g.frame++
	// The shared caster cache uses the geometry frame for placement
	// membership deltas. D3D12 streams camera pages independently and
	// always renders shadow casters from their resident mesh.
	device.geometry.frame = g.frame
	device.geometry.settings = settings.Normalized()
	g.slot = slot
	g.pending[slot], g.detached[slot] = 0, 0
	g.streaming = GeometryStreamingStats{Frame: g.frame}
	if device.geometry.flushRequested {
		device.geometry.flushRequested = false
		g.streaming.Flushed, g.streaming.FlushedPages = true, len(g.pages)
		for _, p := range g.pages {
			g.drop(p)
		}
		clear(g.cuts)
		g.cuts, g.nextCut = g.cuts[:0], 0
		clear(device.passes.shadowCache[:])
	}
	// Use submission order for lookup only. Each hit checks the entire
	// selection key, including mesh identity and current transforms.
	clear(g.cuts[g.nextCut:])
	g.cuts = g.cuts[:g.nextCut]
	g.nextCut = 0
	for k, p := range g.originals {
		if p.last+1 < g.frame {
			p.mesh.Close()
			delete(g.originals, k)
		}
	}
	g.settings = settings.Normalized()
	g.pinned = 0
	g.remaining = g.settings.UploadBudgetMiB << 20
	// Do not retain obsolete pages forever when assets are replaced.
	for g.lru.Len() != 0 {
		p := g.lru.Front().Value.(*directPage)
		if p.last+120 >= g.frame && g.used <= g.settings.MemoryBudgetMiB<<20 {
			break
		}
		g.evict(p)
	}
	// Detached allocations from a reset or budget reduction cannot be
	// reused. The reset frame draws only roots, even with an empty cache.
	if g.streaming.Flushed || g.poolBytes() > g.settings.MemoryBudgetMiB<<20 {
		for i := range g.pending {
			g.detached[i] += g.pending[i]
			g.pending[i] = 0
		}
	}
	g.streaming.RetiringBytes = g.detached[0] + g.detached[1]
	g.blocked = g.streaming.Flushed || g.streaming.RetiringBytes != 0
}

func (g *directGeometry) poolBytes() int {
	return g.used + g.pending[0] + g.pending[1]
}

func (g *directGeometry) publish(device *GPUDevice) {
	g.streaming.PoolBytes = g.poolBytes()
	g.streaming.ResidentPages = len(g.pages)
	device.geometry.streaming = g.streaming
}

func (g *directGeometry) evict(p *directPage) {
	g.evictions++
	g.streaming.EvictedPages++
	g.drop(p)
}

func (g *directGeometry) drop(p *directPage) {
	g.lru.Remove(p.node)
	delete(g.pages, p.key)
	p.mesh.Close()
	g.used -= p.size
	g.pending[g.slot] += p.size
	g.generation++
}

func (g *directGeometry) touch(p *directPage) {
	if p.last != g.frame {
		g.lru.MoveToBack(p.node)
		p.last = g.frame
		g.pinned += p.size
	}
}

func (g *directGeometry) page(b *direct3D, a *virtualMesh, i int) (*directPage, error) {
	key := &a.pages[i]
	if p := g.pages[key]; p != nil {
		g.touch(p)
		return p, nil
	}
	// Never discard an unpinned page to chase a request that cannot fit.
	budget := g.settings.MemoryBudgetMiB << 20
	if g.blocked || g.remaining <= 0 || budget-g.pinned < 65536 {
		return nil, nil
	}
	if a.archive != nil {
		// CutVisible can request many more pages after the upload budget
		// is almost exhausted. Skip only pages known not to fit, so a
		// later small refinement can still use the tail of the budget.
		if nv, ni, ok := a.archive.PageCounts(i); ok {
			payload := nv*int(unsafe.Sizeof(d3d12.Vertex{})) + ni*4
			if payload > g.remaining || payload > budget-g.pinned {
				return nil, nil
			}
		}
	}
	if g.scratch == nil {
		g.scratch = new(geometryPageScratch)
	}
	var v []Vertex
	var idx []uint32
	if a.archive != nil {
		var err error
		v, idx, err = a.archive.ReadPageInto(i, g.scratch.vertices[:], g.scratch.indices[:])
		if err != nil {
			return nil, fmt.Errorf("D3D12 geometry page %d: %w", i, err)
		}
	} else {
		v, idx = g.scratch.gather(a, i)
	}
	payload := len(v)*int(unsafe.Sizeof(d3d12.Vertex{})) + len(idx)*4
	// Each D3D12 page uses a dedicated 64 KiB-aligned committed buffer.
	size := (payload + 65535) &^ 65535
	if payload > g.remaining || size > budget-g.pinned {
		return nil, nil
	}
	if g.poolBytes()+size > budget {
		// Retire a batch of unpinned pages now. A later frame will
		// retry missing refinements once the fence releases the space.
		target := min(budget-g.pinned, max(size, g.remaining))
		for g.used > budget-target {
			g.evict(g.lru.Front().Value.(*directPage))
		}
		g.blocked = true
		return nil, nil
	}
	b.vertexScratch = packDirectVertices(b.vertexScratch, v)
	mesh, err := b.NewMesh(b.vertexScratch, idx)
	if err != nil {
		return nil, err
	}
	return g.install(key, mesh, payload, size), nil
}

func (g *directGeometry) install(key *geometryPage, mesh *d3d12.Mesh, payload, size int) *directPage {
	if g.pages == nil {
		g.pages = make(map[*geometryPage]*directPage)
	}
	p := &directPage{mesh: mesh, size: size, last: g.frame, key: key}
	p.node = g.lru.PushBack(p)
	g.pages[key] = p
	g.generation++
	g.remaining -= payload
	g.streaming.UploadedBytes += payload
	g.streaming.UploadedPages++
	g.used += size
	g.pinned += size
	return p
}

// Use the same hierarchy cut as the reference renderer. If a whole
// refinement cannot fit this frame, CutVisible retains its parent.
func (b *direct3D) drawDetail(a *virtualMesh, roots *d3d12.Mesh, view RenderViewFrame, program *d3d12.Program, records []byte, stride int, bindings d3d12.Bindings) error {
	g := &b.detail
	h := a.h
	proj := view.geometryProjection()
	mode, frozen := GeometryShaded, false
	if v := view.Key(); v != nil {
		v.mutex.Lock()
		mode, frozen = v.geometry.mode, v.geometry.frozen
		if !frozen || v.geometry.projection.pixelScale == 0 {
			v.geometry.projection = proj
		} else {
			proj = v.geometry.projection
		}
		v.mutex.Unlock()
	}
	stats := &g.stats
	stats.SourceTriangles += a.sourceTriangles * (len(records) / stride)
	stats.TotalPages += len(h.Groups)
	if mode == GeometryOriginal && a.ensureSource() {
		if g.originals == nil {
			g.originals = make(map[*virtualMesh]*directPage)
		}
		page := g.originals[a]
		if page == nil {
			mesh, err := b.NewMesh(directVertices(a.vertices), a.indices)
			if err != nil {
				return err
			}
			page = &directPage{mesh: mesh}
			g.originals[a] = page
		}
		page.last = g.frame
		stats.Triangles += len(a.indices) / 3 * (len(records) / stride)
		return b.DrawProgram(program, page.mesh, records, uint32(stride), bindings)
	}
	key := directCutKey{asset: a, roots: roots, proj: proj, stride: stride, limit: g.settings.PixelError, instance: !program.OIT && !program.Blend}
	if g.nextCut == len(g.cuts) {
		g.cuts = append(g.cuts, directCut{})
	}
	cut := &g.cuts[g.nextCut]
	g.nextCut++
	if mode == GeometryShaded && cut.matches(key, g.generation, records) {
		// Include ancestors which were refined away. Later views may
		// need space, but they cannot evict any part of this selection.
		for _, p := range cut.pins {
			g.touch(p)
		}
	} else {
		if err := b.selectDetail(cut, key, mode, frozen, records); err != nil {
			return err
		}
		if mode != GeometryShaded && stride >= mat4Size+vec4Size {
			records = g.debug
		}
	}
	stats.Triangles += cut.triangles
	stats.Clusters += cut.clusters
	stats.Groups += cut.groups
	stats.PendingPages += cut.pending
	stats.ResidentPages += cut.resident
	stats.ResidentBytes += cut.bytes
	if cut.draw.Indirect(len(records) / stride) {
		stats.IndirectBatches++
		stats.IndirectPages += cut.groups
	}
	return b.DrawGeometry(program, &cut.draw, records, uint32(stride), bindings)
}

type directCutKey struct {
	asset    *virtualMesh
	roots    *d3d12.Mesh
	proj     geometryProjection
	stride   int
	limit    matrix.Float
	instance bool
}

type directCut struct {
	key                                                   directCutKey
	generation                                            uint64
	models                                                []matrix.Mat4
	pins                                                  []*directPage
	draw                                                  d3d12.GeometryDraw
	triangles, clusters, groups, pending, resident, bytes int
}

// Instance color and material parameters do not affect selection. Always upload
// the current stream, even on a hit. Retry incomplete cuts as budgets replenish.
func (c *directCut) matches(key directCutKey, generation uint64, records []byte) bool {
	if c.key != key || c.generation != generation || c.pending != 0 || len(c.models)*key.stride != len(records) {
		return false
	}
	for i, m := range c.models {
		if readMat4(records[i*key.stride:]) != m {
			return false
		}
	}
	return true
}

func (b *direct3D) selectDetail(c *directCut, key directCutKey, mode GeometryViewMode, frozen bool, records []byte) error {
	g := &b.detail
	g.cutID++
	g.debug = g.debug[:0]
	clear(c.pins)
	*c = directCut{draw: c.draw, models: c.models[:0], pins: c.pins[:0]}
	c.draw.Reset()
	a, proj, stride := key.asset, key.proj, key.stride
	h := a.h
	if cap(g.expanded) < len(h.Groups) {
		g.expanded = make([]bool, len(h.Groups))
	}
	debug := mode != GeometryShaded && stride >= mat4Size+vec4Size
	var failure error
	for len(records) >= stride {
		data := records[:stride]
		records = records[stride:]
		instance := uint32(len(c.models))
		model := readMat4(data)
		c.models = append(c.models, model)
		scale := geometryScale(model)
		start, last := c.draw.Len(), -1
		h.CutVisible(g.expanded[:len(h.Groups)], func(i int) bool {
			return proj.want(h, i, model, scale, key.limit)
		}, func(i int) bool {
			if h.Root(i) {
				return true
			}
			if failure != nil || frozen && g.pages[&a.pages[i]] == nil {
				return false
			}
			page, err := g.page(b, a, i)
			if err != nil {
				failure = err
			}
			if page != nil && page.cutID != g.cutID {
				page.cutID = g.cutID
				c.pins = append(c.pins, page)
			}
			return page != nil
		}, func(int) { c.pending++ }, func(i, j int) {
			if failure != nil {
				return
			}
			group := h.Groups[i]
			cluster := group.Clusters[j]
			first := cluster.First - group.Clusters[0].First
			mesh := key.roots
			if h.Root(i) {
				first += a.pages[i].first
			} else {
				mesh = g.pages[&a.pages[i]].mesh
			}
			c.triangles += int(cluster.Count) / 3
			c.clusters++
			if last != i {
				c.groups++
				last = i
			}
			if debug {
				var pixels matrix.Float
				if cluster.Refined >= 0 {
					pixels = proj.pixels(h.Groups[cluster.Refined], model, scale)
				}
				color := geometryColor(mode, i, j, group, model, proj, pixels, key.limit)
				offset := len(g.debug)
				instance = uint32(offset / stride)
				g.debug = append(g.debug, data...)
				copy(g.debug[offset+mat4Size:], unsafe.Slice((*byte)(unsafe.Pointer(&color)), vec4Size))
			}
			failure = c.draw.Add(mesh, first, cluster.Count, instance)
		})
		if failure != nil {
			return failure
		}
		if key.instance && !debug {
			c.draw.EndInstance(start)
		}
	}
	for i := range a.pages {
		if h.Root(i) {
			c.resident++
			c.bytes += a.pages[i].size
		} else if page := g.pages[&a.pages[i]]; page != nil {
			c.resident++
			c.bytes += page.size
		}
	}
	if mode == GeometryShaded {
		c.key = key
		c.generation = g.generation
	}
	return nil
}
