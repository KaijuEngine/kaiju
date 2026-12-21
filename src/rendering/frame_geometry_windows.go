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
func (g *directGeometry) begin(settings vg.Settings) {
	g.frame++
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
}

func (g *directGeometry) evict(p *directPage) {
	g.lru.Remove(p.node)
	delete(g.pages, p.key)
	p.mesh.Close()
	g.used -= p.size
	g.evictions++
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
	available := min(g.remaining, (g.settings.MemoryBudgetMiB<<20)-g.pinned)
	if available <= 0 {
		return nil, nil
	}
	var v []Vertex
	var idx []uint32
	if a.archive != nil {
		var err error
		v, idx, err = a.archive.ReadPage(i)
		if err != nil {
			return nil, fmt.Errorf("D3D12 geometry page %d: %w", i, err)
		}
	} else {
		if g.scratch == nil {
			g.scratch = new(geometryPageScratch)
		}
		v, idx = g.scratch.gather(a, i)
	}
	size := len(v)*int(unsafe.Sizeof(d3d12.Vertex{})) + len(idx)*4
	if size > available {
		return nil, nil
	}
	for g.used+size > g.settings.MemoryBudgetMiB<<20 {
		p := g.lru.Front().Value.(*directPage)
		if p.last == g.frame {
			return nil, nil
		}
		g.evict(p)
	}
	b.vertexScratch = packDirectVertices(b.vertexScratch, v)
	mesh, err := b.NewMesh(b.vertexScratch, idx)
	if err != nil {
		return nil, err
	}
	if g.pages == nil {
		g.pages = make(map[*geometryPage]*directPage)
	}
	p := &directPage{mesh: mesh, size: size, last: g.frame, key: key}
	p.node = g.lru.PushBack(p)
	g.pages[key] = p
	g.generation++
	g.remaining -= size
	g.used += size
	g.pinned += size
	return p, nil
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
