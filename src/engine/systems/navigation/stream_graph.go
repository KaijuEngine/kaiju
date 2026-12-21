package navigation

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"kaijuengine.com/engine/systems/worldstream"
	"kaijuengine.com/recastnavigation/detour"
)

// RegionGraph keeps only traversable crossings between connected pieces of a
// sector. Two floors in the same sector can belong to different pieces.
type RegionGraph struct {
	Size     int
	Profiles map[string][]Region
}
type Region struct {
	Sector   worldstream.Coord
	Anchor   PolygonID
	Min, Max Position
	Exits    []Crossing `json:",omitempty"`
}

// PolygonID addresses an authored polygon by tile X, tile Z, layer and
// polygon index. Detour's resident slot number can change after eviction.
type PolygonID [4]int32
type Crossing struct {
	Region          int
	Point, Approach Position
}

func (g *RegionGraph) Sector(p Position) worldstream.Coord {
	return worldstream.Coord{X: int(math.Floor(float64(p[0]) / float64(g.Size))), Z: int(math.Floor(float64(p[2]) / float64(g.Size)))}
}

// Detail selects a resident tile window in canonical bake order. The result
// shares immutable profiles and layer buffers with the complete baked mesh.
func (m *Mesh) Detail(graph *RegionGraph, sectors []worldstream.Coord) *Mesh {
	keys := make(map[worldstream.Coord]bool, len(sectors))
	for _, k := range sectors {
		keys[k] = true
	}
	out := *m
	out.Groups = slices.Clone(m.Groups)
	for i, g := range m.Groups {
		var tiles []BakedTile
		for _, t := range g.Tiles {
			if keys[graph.Sector(Position{float32(t.X * TileSize), 0, float32(t.Z * TileSize)})] {
				tiles = append(tiles, t)
			}
		}
		out.Groups[i].Tiles = tiles
	}
	return &out
}

func CookRegionGraph(mesh *Mesh, size int) (*RegionGraph, error) {
	if mesh == nil || size <= 0 || size%TileSize != 0 {
		return nil, fmt.Errorf("navigation region size must be a positive multiple of tile size")
	}
	g := &RegionGraph{Size: size, Profiles: map[string][]Region{}}
	if len(mesh.Groups) == 0 && len(mesh.Profiles) == 0 {
		return g, nil
	}
	w, err := Open(mesh, nil)
	if err != nil {
		return nil, err
	}
	for _, profile := range mesh.Profiles {
		group := w.groups[profile.Name]
		flags := w.filters[profile.Name].IncludeFlags
		piece := map[detour.PolyRef]int{}
		var regions []Region
		var order []detour.PolyRef
		var cross [][2]detour.PolyRef
		for i := range group.nav.Tiles {
			t := &group.nav.Tiles[i]
			if t.Header == nil {
				continue
			}
			base := group.nav.GetPolyRefBase(t)
			for j := range t.Polys {
				r := base | detour.PolyRef(j)
				if t.Polys[j].Flags&flags == 0 || piece[r] != 0 || t.Polys[j].GetType() == detour.PolyTypeOffMeshConnection {
					continue
				}
				n := len(regions) + 1
				sector := g.Sector(Position{float32(t.Header.X * TileSize), 0, float32(t.Header.Y * TileSize)})
				region := Region{Sector: sector, Min: Position{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32}, Max: Position{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}}
				piece[r] = n
				order = append(order[:0], r)
				for k := 0; k < len(order); k++ {
					tile, p := group.nav.GetTileAndPolyByRefUnsafe(order[k])
					id := PolygonID{tile.Header.X, tile.Header.Y, tile.Header.Layer, int32(order[k] - group.nav.GetPolyRefBase(tile))}
					if k == 0 || slices.Compare(id[:], region.Anchor[:]) < 0 {
						region.Anchor = id
					}
					for _, idx := range p.Verts[:p.VertCount] {
						for axis := range 3 {
							v := tile.Verts[int(idx)*3+axis]
							region.Min[axis] = min(region.Min[axis], v)
							region.Max[axis] = max(region.Max[axis], v)
						}
					}
					for l := p.FirstLink; l != detour.NullLink; l = tile.Links[l].Next {
						dest := tile.Links[l].Ref
						d, q := group.nav.GetTileAndPolyByRefUnsafe(dest)
						if q.Flags&flags == 0 || q.GetType() == detour.PolyTypeOffMeshConnection {
							continue
						}
						if g.Sector(Position{float32(d.Header.X * TileSize), 0, float32(d.Header.Y * TileSize)}) != sector {
							cross = append(cross, [2]detour.PolyRef{order[k], dest})
						} else if piece[dest] == 0 {
							piece[dest] = n
							order = append(order, dest)
						}
					}
				}
				regions = append(regions, region)
			}
		}
		for _, edge := range cross {
			from, to := piece[edge[0]]-1, piece[edge[1]]-1
			r := &regions[from]
			if slices.ContainsFunc(r.Exits, func(c Crossing) bool { return c.Region == to }) {
				continue
			}
			t, p := group.nav.GetTileAndPolyByRefUnsafe(edge[1])
			center := detour.CalcPolyCenter(p.Verts[:p.VertCount], t.Verts)
			t, p = group.nav.GetTileAndPolyByRefUnsafe(edge[0])
			approach := detour.CalcPolyCenter(p.Verts[:p.VertCount], t.Verts)
			r.Exits = append(r.Exits, Crossing{to, Position(center), Position(approach)})
		}
		// Links are directed crossings even within one sector. Using the
		// midpoint of the gap as a streaming target would strand the agent.
		for i := range group.nav.Tiles {
			t := &group.nav.Tiles[i]
			for _, con := range t.OffMeshCons {
				var ends [2]int
				for j := t.Polys[con.Poly].FirstLink; j != detour.NullLink; j = t.Links[j].Next {
					l := t.Links[j]
					if l.Edge < 2 {
						ends[l.Edge] = piece[l.Ref]
					}
				}
				a, b := ends[0]-1, ends[1]-1
				if a < 0 || b < 0 || a == b {
					continue
				}
				link := linkFrom(con)
				regions[a].Exits = append(regions[a].Exits, Crossing{b, link.End, link.Start})
				if link.Bidirectional {
					regions[b].Exits = append(regions[b].Exits, Crossing{a, link.Start, link.End})
				}
			}
		}
		for i := range regions {
			slices.SortFunc(regions[i].Exits, func(a, b Crossing) int { return cmp.Compare(a.Region, b.Region) })
		}
		g.Profiles[profile.Name] = regions
	}
	return g, nil
}

// Corridor returns the crossings of a coarse route in traversal order.
func (g *RegionGraph) Corridor(profile string, a, b Position) ([]Crossing, bool) {
	regions := g.Profiles[profile]
	index := indexRegions(regions)
	return regionCorridor(regions, nearestRegion(regions, index[g.Sector(a)], a), nearestRegion(regions, index[g.Sector(b)], b))
}

func indexRegions(regions []Region) map[worldstream.Coord][]int {
	index := map[worldstream.Coord][]int{}
	for i, r := range regions {
		index[r.Sector] = append(index[r.Sector], i)
	}
	return index
}

func nearestRegion(regions []Region, candidates []int, p Position) int {
	best, dist := -1, float32(math.MaxFloat32)
	for _, i := range candidates {
		r := &regions[i]
		var d float32
		for axis, v := range p {
			x := max(r.Min[axis]-v, v-r.Max[axis], 0)
			d += x * x
		}
		if d < dist {
			dist, best = d, i
		}
	}
	return best
}

func regionCorridor(regions []Region, start, goal int) ([]Crossing, bool) {
	if start < 0 || goal < 0 {
		return nil, false
	}
	if start == goal {
		return nil, true
	}
	prev := map[int]int{start: start}
	vias := map[int]Crossing{}
	queue := []int{start}
	for i := 0; i < len(queue); i++ {
		for _, exit := range regions[queue[i]].Exits {
			if _, seen := prev[exit.Region]; seen {
				continue
			}
			prev[exit.Region], vias[exit.Region] = queue[i], exit
			if exit.Region == goal {
				var result []Crossing
				for k := goal; k != start; k = prev[k] {
					result = append(result, vias[k])
				}
				slices.Reverse(result)
				return result, true
			}
			queue = append(queue, exit.Region)
		}
	}
	return nil, false
}

// MergeRegions replaces changed regions and their boundary crossings. The
// local graph includes an unchanged halo. Polygon IDs match its connected
// components to the global graph, including when several floors overlap.
func MergeRegions(old, local *RegionGraph, changed map[worldstream.Coord]bool) *RegionGraph {
	g := &RegionGraph{Size: local.Size, Profiles: map[string][]Region{}}
	for profile, newNodes := range local.Profiles {
		oldNodes := old.Profiles[profile]
		chosen := map[PolygonID]Region{}
		for _, n := range oldNodes {
			if !changed[n.Sector] {
				n.Exits = nil
				chosen[n.Anchor] = n
			}
		}
		for _, n := range newNodes {
			if changed[n.Sector] {
				n.Exits = nil
				chosen[n.Anchor] = n
			}
		}
		order := make([]PolygonID, 0, len(chosen))
		for k := range chosen {
			order = append(order, k)
		}
		slices.SortFunc(order, func(a, b PolygonID) int { return slices.Compare(a[:], b[:]) })
		indices := map[PolygonID]int{}
		nodes := make([]Region, len(order))
		for i, k := range order {
			indices[k] = i
			nodes[i] = chosen[k]
		}
		for pass, src := range [][]Region{oldNodes, newNodes} {
			for _, n := range src {
				from, ok := indices[n.Anchor]
				if !ok {
					continue
				}
				for _, e := range n.Exits {
					to, ok := indices[src[e.Region].Anchor]
					if !ok || (changed[n.Sector] || changed[src[e.Region].Sector]) != (pass == 1) {
						continue
					}
					e.Region = to
					nodes[from].Exits = append(nodes[from].Exits, e)
				}
			}
		}
		for i := range nodes {
			slices.SortFunc(nodes[i].Exits, func(a, b Crossing) int { return cmp.Compare(a.Region, b.Region) })
		}
		g.Profiles[profile] = nodes
	}
	return g
}
