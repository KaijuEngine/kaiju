package navigation

import (
	"kaijuengine.com/recastnavigation/detour"
)

// The baseline retains the original portals so rollback can restore dynamic
// topology without decompressing or joining the full map a second time.
func (g *runtimeGroup) indexBase() {
	g.base.Nav = g.nav.CloneTopology()
	g.components = make(map[uint16]map[detour.PolyRef]int)
	g.sectors = make(map[uint16]*sectorGraph)
}
func (g *runtimeGroup) indexComponents(flags uint16) {
	if g.components[flags] != nil {
		return
	}
	labels := map[detour.PolyRef]int{}
	// The fast rejection index uses weak connectivity. Otherwise visiting
	// the landing side of a one-way link first assigns it a separate label
	// and rejects a valid forward request before Detour sees it.
	incoming := map[detour.PolyRef][]detour.PolyRef{}
	for i := range g.nav.Tiles {
		t := &g.nav.Tiles[i]
		for _, con := range t.OffMeshCons {
			if con.Flags&detour.OffMeshConBidir != 0 {
				continue
			}
			ref := g.nav.GetPolyRefBase(t) | detour.PolyRef(con.Poly)
			for j := t.Polys[con.Poly].FirstLink; j != detour.NullLink; j = t.Links[j].Next {
				l := t.Links[j]
				if l.Edge == 1 {
					incoming[l.Ref] = append(incoming[l.Ref], ref)
				}
			}
		}
	}
	var queue []detour.PolyRef
	id := 0
	for i := range g.nav.Tiles {
		tile := &g.nav.Tiles[i]
		if tile.Header == nil {
			continue
		}
		prefix := g.nav.GetPolyRefBase(tile)
		for j := range tile.Polys {
			ref := prefix | detour.PolyRef(j)
			if labels[ref] != 0 || tile.Polys[j].Flags&flags == 0 {
				continue
			}
			id++
			labels[ref] = id
			queue = append(queue[:0], ref)
			for n := 0; n < len(queue); n++ {
				for _, r := range incoming[queue[n]] {
					if labels[r] == 0 {
						labels[r] = id
						queue = append(queue, r)
					}
				}
				t, p := g.nav.GetTileAndPolyByRefUnsafe(queue[n])
				for l := p.FirstLink; l != detour.NullLink; l = t.Links[l].Next {
					r := t.Links[l].Ref
					if labels[r] != 0 {
						continue
					}
					_, other := g.nav.GetTileAndPolyByRefUnsafe(r)
					if other.Flags&flags != 0 {
						labels[r] = id
						queue = append(queue, r)
					}
				}
			}
		}
	}
	g.components[flags] = labels
	g.sectors[flags] = g.indexSectors(flags)
}
func (g *runtimeGroup) baseConnected(a, b Position, ext Position, f *detour.QueryFilter) bool {
	from, _, _ := g.base.FindNearestPoly(a, ext, f)
	to, _, _ := g.base.FindNearestPoly(b, ext, f)
	labels := g.components[f.IncludeFlags]
	return from != 0 && to != 0 && labels[from] != 0 && labels[from] == labels[to]
}

type destination struct {
	profile string
	to      detour.PolyRef
}

func (w *WorldMesh) publish(j *search) {
	if j.status != Ready || len(j.path) < 2 {
		return
	}
	key := destination{j.key.profile, j.key.to}
	if w.shared[key] == nil {
		w.shared[key] = map[*search]bool{}
	}
	w.shared[key][j] = true
	j.suffix = make(map[detour.PolyRef]int, len(j.path))
	for i, r := range j.path {
		j.suffix[r] = i
	}
}
func (w *WorldMesh) tail(key searchKey, ref detour.PolyRef) []detour.PolyRef {
	var best []detour.PolyRef
	var origin detour.PolyRef
	for j := range w.shared[destination{key.profile, key.to}] {
		if idx, ok := j.suffix[ref]; ok {
			p := j.path[idx:]
			if best == nil || len(p) < len(best) || len(p) == len(best) && j.key.from < origin {
				best = p
				origin = j.key.from
			}
		}
	}
	return best
}
