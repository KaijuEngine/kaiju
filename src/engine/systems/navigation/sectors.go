package navigation

import (
	"math/bits"
	"slices"

	"kaijuengine.com/recastnavigation/detour"
)

// A small immutable graph of tile sectors shares high-level routes across all
// agents of a traversal class. Its size is bounded independently of map area.
// The fine search can widen to the whole mesh when carving or one-way water
// makes the preferred sector corridor unusable.
const maxSectors = 256

type sectorSet [maxSectors / 64]uint64

func (s *sectorSet) add(i int)      { s[i/64] |= uint64(1) << (i % 64) }
func (s *sectorSet) has(i int) bool { return s[i/64]&(uint64(1)<<(i%64)) != 0 }

type sectorGraph struct {
	shift    uint
	ids      map[TileCoord]int
	coords   []TileCoord
	edges    []sectorSet
	distance []uint16 // zero means disconnected, one means the same sector
}

func (s *sectorGraph) coord(x, z int32) TileCoord { return TileCoord{x >> s.shift, z >> s.shift} }
func (g *runtimeGroup) indexSectors(flags uint16) *sectorGraph {
	s := &sectorGraph{shift: 1}
	for {
		s.ids = make(map[TileCoord]int)
		for k := range g.layers {
			s.ids[s.coord(k.X, k.Z)] = 0
			if len(s.ids) > maxSectors {
				break
			}
		}
		if len(s.ids) <= maxSectors {
			break
		}
		s.shift++
	}
	for k := range s.ids {
		s.coords = append(s.coords, k)
	}
	slices.SortFunc(s.coords, lessCoord)
	for i, k := range s.coords {
		s.ids[k] = i
	}
	n := len(s.coords)
	s.edges = make([]sectorSet, n)
	for i := range g.nav.Tiles {
		t := &g.nav.Tiles[i]
		if t.Header == nil {
			continue
		}
		a := s.ids[s.coord(t.Header.X, t.Header.Y)]
		for j := range t.Polys {
			p := &t.Polys[j]
			if p.Flags&flags == 0 {
				continue
			}
			for l := p.FirstLink; l != detour.NullLink; l = t.Links[l].Next {
				link := t.Links[l]
				if link.Side == 0xff {
					continue
				}
				tile, poly := g.nav.GetTileAndPolyByRefUnsafe(link.Ref)
				b := s.ids[s.coord(tile.Header.X, tile.Header.Y)]
				if a != b && poly.Flags&flags != 0 {
					s.edges[a].add(b)
				}
			}
		}
	}
	s.distance = make([]uint16, n*n)
	queue := make([]int, 0, n)
	for start := range n {
		d := s.distance[start*n : (start+1)*n]
		d[start] = 1
		queue = append(queue[:0], start)
		for k := 0; k < len(queue); k++ {
			cur := queue[k]
			for block, mask := range s.edges[cur] {
				for mask != 0 {
					j := block*64 + bits.TrailingZeros64(mask)
					mask &= mask - 1
					if d[j] == 0 {
						d[j] = d[cur] + 1
						queue = append(queue, j)
					}
				}
			}
		}
	}
	return s
}
func (g *runtimeGroup) corridorFilter(f *detour.QueryFilter, from, to detour.PolyRef) *detour.QueryFilter {
	s := g.sectors[f.IncludeFlags]
	startTile, _ := g.nav.GetTileAndPolyByRefUnsafe(from)
	goalTile, _ := g.nav.GetTileAndPolyByRefUnsafe(to)
	a := s.coord(startTile.Header.X, startTile.Header.Y)
	b := s.coord(goalTile.Header.X, goalTile.Header.Y)
	cur, end := s.ids[a], s.ids[b]
	n := len(s.coords)
	dist := s.distance[cur*n+end]
	if dist <= 2 {
		return f
	}
	var corridor sectorSet
	corridor.add(cur)
	for cur != end {
		selected := -1
		var deviation int64
		for block, mask := range s.edges[cur] {
			for mask != 0 {
				j := block*64 + bits.TrailingZeros64(mask)
				mask &= mask - 1
				if s.distance[j*n+end] != dist-1 {
					continue
				}
				v := s.coords[j]
				cross := int64(b.X-a.X)*int64(v.Z-a.Z) - int64(b.Z-a.Z)*int64(v.X-a.X)
				if cross < 0 {
					cross = -cross
				}
				if selected < 0 || cross < deviation {
					selected = j
					deviation = cross
				}
			}
		}
		if selected < 0 {
			return f
		}
		cur = selected
		corridor.add(cur)
		dist--
	}
	restricted := *f
	restricted.AcceptTile = func(tile *detour.MeshTile) bool {
		idx, ok := s.ids[s.coord(tile.Header.X, tile.Header.Y)]
		return ok && corridor.has(idx)
	}
	return &restricted
}
