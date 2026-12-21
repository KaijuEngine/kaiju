package navdebug

import (
	"math"

	nav "kaijuengine.com/engine/systems/navigation"
	du "kaijuengine.com/recastnavigation/debug_utils"
	"kaijuengine.com/recastnavigation/detour"
	"kaijuengine.com/recastnavigation/recast"
)

// drawList adapts Recast DebugUtils batches to the shared capture format.
type drawList struct {
	*painter
	prim   du.DrawPrimitives
	size   float32
	n      int
	points [4]pos
	row    []span
}
type span struct {
	a, b, c, d pos
	tint       color
}

func (d *drawList) DepthMask(bool)                             {}
func (d *drawList) Texture(bool)                               {}
func (d *drawList) Begin(prim du.DrawPrimitives, size float32) { d.prim, d.size, d.n = prim, size, 0 }
func (d *drawList) End() {
	d.n = 0
	for _, s := range d.row {
		d.tri(s.a, s.b, s.c, s.tint)
		d.tri(s.a, s.c, s.d, s.tint)
	}
	d.row = d.row[:0]
}
func (d *drawList) AreaToCol(area uint32) uint32 {
	if area == uint32(nav.Swim) {
		return du.RGBA(44, 170, 255, 220)
	}
	return du.RGBA(72, 251, 140, 220)
}
func (d *drawList) VertexXYZColor(x, y, z float32, c uint32)              { d.VertexPosColor(pos{x, y, z}, c) }
func (d *drawList) VertexPosColorUV(v [3]float32, c uint32, _ [2]float32) { d.VertexPosColor(v, c) }
func (d *drawList) VertexXYZColorUV(x, y, z float32, c uint32, u, v float32) {
	d.VertexPosColor(pos{x, y, z}, c)
}
func (d *drawList) VertexPosColor(v [3]float32, c uint32) {
	d.points[d.n] = v
	d.n++
	if d.n != int(d.prim)+1 {
		return
	}
	d.n = 0
	a, b, e, f := d.points[0], d.points[1], d.points[2], d.points[3]
	tint := color{float32(byte(c)) / 255, float32(byte(c>>8)) / 255, float32(byte(c>>16)) / 255, float32(byte(c>>24)) / 255}
	switch d.prim {
	case du.DrawPoints:
		d.line(a, lift(a, .08), d.size, tint)
	case du.DrawLines:
		d.line(a, b, d.size, tint)
	case du.DrawTris:
		d.tri(a, b, e, tint)
	case du.DrawQuads:
		tint[3] *= .65
		// Recast's voxel drawers submit horizontal quads in X order.
		// Merge matching spans per row, keeping stacked floors independent.
		if len(d.row) > 0 && d.row[0].a[2] != a[2] {
			d.End()
		}
		for i := len(d.row) - 1; i >= 0; i-- {
			s := &d.row[i]
			if s.d == a && s.c == b && s.tint == tint {
				s.c, s.d = e, f
				return
			}
		}
		d.row = append(d.row, span{a, b, e, f, tint})
	}
}

type diagnosticKey struct {
	world    *nav.WorldMesh
	revision uint64
	edits    uint64
	options  Options
	source   *nav.Source
	coord    nav.TileCoord
}
type diagnosticCache struct {
	key        diagnosticKey
	primitives []Primitive
	truncated  bool
}

func (p *painter) advanced(f Frame, cache *diagnosticCache) {
	o := f.Options
	rt := f.Runtime
	if stream, ok := rt.(*nav.StreamRuntime); ok {
		rt = stream.Runtime
	}
	world, ok := rt.(*nav.WorldMesh)
	if !ok {
		return
	}
	dd := &drawList{painter: p}
	if o.Nodes {
		world.VisitSearches(o.Profile, func(q *detour.NavMeshQuery) { du.DebugDrawNavMeshNodes(dd, q) })
		search := f.Search
		if stream, ok := search.(*nav.StreamRuntime); ok {
			search = stream.Runtime
		}
		if probe, ok := search.(*nav.WorldMesh); ok && probe != world {
			probe.VisitSearches(o.Profile, func(q *detour.NavMeshQuery) { du.DebugDrawNavMeshNodes(dd, q) })
		}
	}
	dense := o.Heightfield || o.Compact || o.Regions || o.Contours || o.TileCache
	if !dense {
		*cache = diagnosticCache{}
	}
	if !dense && !o.Dirty && !o.Tiles && !o.Portals && !o.BVTree && !o.Connectivity && !o.Detail && !o.Sectors {
		return
	}
	focus := p.lo.Add(p.hi).Scale(.5)
	if f.Start != nil {
		focus = *f.Start
	}
	nearest := float32(math.MaxFloat32)
	var layers []nav.DebugLayer
	sectorY := float32(0)
	world.VisitDebugLayers(o.Profile, p.lo, p.hi, func(l nav.DebugLayer) {
		a, b := l.Origin, l.Limit
		if o.Tiles || o.Dirty && l.Dirty {
			c := color{.94, .94, 1, .78}
			if o.Dirty && l.Dirty {
				c = gold
			}
			p.box(nav.Box{Center: lift(a.Add(b).Scale(.5), .083), Half: b.Subtract(a).Scale(.5)}, c, l.Dirty && o.Dirty)
		}
		if l.Tile != nil {
			if o.BVTree || o.Portals {
				view := detour.NavMesh{MaxTiles: 1, Tiles: []detour.MeshTile{*l.Tile}}
				if o.BVTree {
					du.DebugDrawNavMeshBVTree(dd, &view)
				}
				if o.Portals {
					du.DebugDrawNavMeshPortals(dd, &view)
				}
			}
			if o.Detail || o.Connectivity {
				p.topology(l, o)
			}
		}
		if dense || o.Sectors {
			center := a.Add(b).Scale(.5)
			dist := focus.Subtract(center)
			dist[1] = 0
			v := dist.Dot(dist)
			if v < nearest || v == nearest && len(layers) > 0 && (l.Coord.X < layers[0].Coord.X || l.Coord.X == layers[0].Coord.X && l.Coord.Z < layers[0].Coord.Z) {
				nearest = v
				layers = layers[:0]
				sectorY = a[1] + .1
			}
			if len(layers) == 0 || l.Coord == layers[0].Coord {
				layers = append(layers, l)
			}
		}
	})
	if o.Sectors && f.SectorSize > 0 {
		size := float32(f.SectorSize)
		for _, k := range f.Sectors {
			p.box(nav.Box{Center: pos{(float32(k.X) + .5) * size, sectorY, (float32(k.Z) + .5) * size}, Half: pos{size * .5, .02, size * .5}}, violet, false)
		}
	}
	// The probe start selects the tile for voxel-level inspection. Rebuild
	// transient baker data only when the input, focus tile or layers change.
	if !dense || len(layers) == 0 {
		return
	}
	key := diagnosticKey{world, world.Revision, world.Metrics().Edits, o, f.Source, layers[0].Coord}
	if key != cache.key {
		cache.key = key
		cache.primitives = cache.primitives[:0]
		cp := painter{limit: p.limit, lo: pos{-1e6, -1e6, -1e6}, hi: pos{1e6, 1e6, 1e6}, emit: func(v Primitive) { cache.primitives = append(cache.primitives, v) }}
		if o.MinY < o.MaxY {
			cp.lo[1], cp.hi[1] = o.MinY, o.MaxY
		}
		drawDense(&drawList{painter: &cp}, key, layers)
		cache.truncated = cp.truncated
	}
	for _, v := range cache.primitives {
		p.draw(v)
	}
	p.truncated = p.truncated || cache.truncated
}

func drawDense(d *drawList, key diagnosticKey, layers []nav.DebugLayer) {
	o := key.options
	const cs, ch = nav.DebugCellSize, nav.DebugCellHeight
	for _, l := range layers {
		if o.Contours || o.TileCache || o.Regions {
			t, c, err := l.Cache()
			if err != nil {
				continue
			}
			if o.Contours {
				du.DebugDrawTileCacheContours(d, c, l.Origin, cs, ch)
			}
			if o.TileCache {
				du.DebugDrawTileCacheLayerAreas(d, t, cs, ch)
			}
			if o.Regions {
				du.DebugDrawTileCacheLayerRegions(d, t, cs, ch)
			}
		}
	}
	if key.source == nil || !o.Heightfield && !o.Compact {
		return
	}
	profile, _ := key.world.Profile(o.Profile)
	nav.InspectHeightfields(*key.source, key.coord, profile, func(h *recast.Heightfield, c *recast.CompactHeightfield) {
		if o.Compact {
			du.DebugDrawCompactHeightfieldSolid(d, c)
		}
		// Draw the top of each solid span. Internal voxel walls obscure floors
		// in X-ray and cost twelve triangles per cell.
		if o.Heightfield {
			d.Begin(du.DrawQuads, 1)
			for i, s := range h.Spans {
				x, z := h.Bmin[0]+float32(i%h.Width)*cs, h.Bmin[2]+float32(i/h.Width)*cs
				for ; s != nil; s = s.Next {
					y := h.Bmin[1] + float32(s.Smax)*ch + .013
					tint := d.AreaToCol(s.Area)
					if s.Area == 0 {
						tint = du.RGBA(255, 70, 44, 180)
					}
					d.VertexXYZColor(x, y, z, tint)
					d.VertexXYZColor(x, y, z+cs, tint)
					d.VertexXYZColor(x+cs, y, z+cs, tint)
					d.VertexXYZColor(x+cs, y, z, tint)
				}
			}
			d.End()
		}
	})
}
func polyCenter(t *detour.MeshTile, poly *detour.Poly) pos {
	var c pos
	for _, i := range poly.Verts[:poly.VertCount] {
		c = c.Add(pos(t.Verts[int(i)*3:][:3]))
	}
	return lift(c.Scale(1/float32(poly.VertCount)), .17)
}
func (p *painter) topology(l nav.DebugLayer, o Options) {
	t := l.Tile
	for i := range t.Polys {
		poly := &t.Polys[i]
		if o.Connectivity {
			a := polyCenter(t, poly)
			for j := poly.FirstLink; j != detour.NullLink; j = t.Links[j].Next {
				link := t.Links[j]
				next, other, err := l.Mesh.GetTileAndPolyByRef(link.Ref)
				if err == nil {
					p.line(a, polyCenter(next, other), 2, path)
				}
			}
		}
		if !o.Detail || i >= len(t.DetailMeshes) {
			continue
		}
		detail := t.DetailMeshes[i]
		for j := range int(detail.TriCount) {
			indices := t.DetailTris[(int(detail.TriBase)+j)*4:]
			var v [3]pos
			for k, b := range indices[:3] {
				if b < poly.VertCount {
					v[k] = pos(t.Verts[3*int(poly.Verts[b]):][:3])
				} else {
					v[k] = pos(t.DetailVerts[3*(int(detail.VertBase)+int(b-poly.VertCount)):][:3])
				}
			}
			for k := range v {
				p.line(lift(v[k], .09), lift(v[(k+1)%3], .09), 1, violet)
			}
		}
	}
}
