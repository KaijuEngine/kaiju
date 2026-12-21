//go:build windows && amd64

// Copyright (c) 2015-present Brent Farris. MIT License.

package rendering

import (
	"fmt"
	"kaijuengine.com/matrix"
	"slices"
	"unsafe"

	"kaijuengine.com/rendering/internal/d3d12"
	vg "kaijuengine.com/rendering/virtual_geometry"
)

// Keep the always-resident roots in the mesh cache. The detail cache
// shares pages across instances and views. Never evict a page after it
// has been referenced by a command in the current submission.
type directGeometry struct {
	stats           GeometryStats
	originals       map[*virtualMesh]*directPage
	evictions       uint64
	pages           map[*geometryPage]*directPage
	frame           uint64
	used, remaining int
	settings        vg.Settings
	expanded        []bool
	scratch         *geometryPageScratch
}
type directPage struct {
	mesh *d3d12.Mesh
	size int
	last uint64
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
	for k, p := range g.originals {
		if p.last+1 < g.frame {
			p.mesh.Close()
			delete(g.originals, k)
		}
	}
	g.settings = settings.Normalized()
	g.remaining = g.settings.UploadBudgetMiB << 20
	// Do not retain obsolete pages forever when assets are replaced.
	for k, p := range g.pages {
		if p.last+120 < g.frame || g.used > g.settings.MemoryBudgetMiB<<20 {
			g.evictions++
			p.mesh.Close()
			delete(g.pages, k)
			g.used -= p.size
		}
	}
}
func (g *directGeometry) page(b *direct3D, a *virtualMesh, i int) (*d3d12.Mesh, error) {
	key := &a.pages[i]
	if p := g.pages[key]; p != nil {
		p.last = g.frame
		return p.mesh, nil
	}
	if g.remaining <= 0 {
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
	if size > g.remaining {
		return nil, nil
	}
	for g.used+size > g.settings.MemoryBudgetMiB<<20 {
		var victim *geometryPage
		oldest := g.frame
		for k, p := range g.pages {
			if p.last < oldest {
				victim, oldest = k, p.last
			}
		}
		if victim == nil {
			return nil, nil
		}
		p := g.pages[victim]
		p.mesh.Close()
		g.used -= p.size
		delete(g.pages, victim)
		g.evictions++
	}
	mesh, err := b.NewMesh(directVertices(v), idx)
	if err != nil {
		return nil, err
	}
	if g.pages == nil {
		g.pages = make(map[*geometryPage]*directPage)
	}
	g.pages[key] = &directPage{mesh, size, g.frame}
	g.remaining -= size
	g.used += size
	return mesh, nil
}

// Use the same hierarchy cut as the reference renderer. If a whole
// refinement cannot fit this frame, CutVisible retains its parent.
func (b *direct3D) drawDetail(a *virtualMesh, roots *d3d12.Mesh, view RenderViewFrame, program *d3d12.Program, records []byte, stride int, bindings d3d12.Bindings) error {
	g := &b.detail
	h := a.h
	if cap(g.expanded) < len(h.Groups) {
		g.expanded = make([]bool, len(h.Groups))
	}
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
	if mode != GeometryShaded {
		records = slices.Clone(records)
	}
	var failure error
	for len(records) >= stride {
		data := records[:stride]
		records = records[stride:]
		model := readMat4(data)
		scale := geometryScale(model)
		var current *d3d12.Mesh
		last := -1
		flush := func() {
			if current != nil && failure == nil {
				failure = b.DrawProgram(program, current, data, uint32(stride), bindings)
			}
		}
		h.CutVisible(g.expanded[:len(h.Groups)], func(i int) bool {
			return proj.want(h, i, model, scale, g.settings.PixelError)
		}, func(i int) bool {
			if h.Root(i) {
				return true
			}
			if failure != nil {
				return false
			}
			if frozen && g.pages[&a.pages[i]] == nil {
				return false
			}
			page, err := g.page(b, a, i)
			if err != nil {
				failure = err
			}
			return page != nil
		}, func(int) { stats.PendingPages++ }, func(i, j int) {
			group := h.Groups[i]
			cluster := group.Clusters[j]
			first := cluster.First - group.Clusters[0].First
			mesh := roots
			if h.Root(i) {
				first += a.pages[i].first
			} else {
				mesh = g.pages[&a.pages[i]].mesh
			}
			stats.Triangles += int(cluster.Count) / 3
			stats.Clusters++
			if last != i {
				stats.Groups++
				last = i
			}
			if current == mesh && mode == GeometryShaded && bindings.FirstIndex+bindings.IndexCount == first {
				bindings.IndexCount += cluster.Count
				return
			}
			flush()
			if mode != GeometryShaded && stride >= mat4Size+vec4Size {
				var pixels matrix.Float
				if cluster.Refined >= 0 {
					pixels = proj.pixels(h.Groups[cluster.Refined], model, scale)
				}
				c := geometryColor(mode, i, j, group, model, proj, pixels, g.settings.PixelError)
				copy(data[mat4Size:], unsafe.Slice((*byte)(unsafe.Pointer(&c)), vec4Size))
			}
			current = mesh
			bindings.FirstIndex, bindings.IndexCount = first, cluster.Count
		})
		flush()
		if failure != nil {
			return failure
		}
	}
	for i := range a.pages {
		if h.Root(i) {
			stats.ResidentPages++
			stats.ResidentBytes += a.pages[i].size
		} else if page := g.pages[&a.pages[i]]; page != nil {
			stats.ResidentPages++
			stats.ResidentBytes += page.size
		}
	}
	return nil
}
