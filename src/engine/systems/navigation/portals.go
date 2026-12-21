package navigation

import (
	"cmp"
	"slices"

	"kaijuengine.com/recastnavigation/detour"
)

// Detour prepends links when a neighbor is installed. Sorting each link chain
// makes A* tie breaks independent of the order doors were carved or restored.
func canonicalPortals(t *detour.MeshTile) {
	var small [16]uint32
	links := small[:0]
	for i := range t.Polys {
		p := &t.Polys[i]
		links = links[:0]
		for l := p.FirstLink; l != detour.NullLink; l = t.Links[l].Next {
			links = append(links, l)
		}
		if len(links) < 2 {
			continue
		}
		slices.SortFunc(links, func(a, b uint32) int {
			x, y := t.Links[a], t.Links[b]
			return cmp.Or(cmp.Compare(x.Edge, y.Edge), cmp.Compare(x.Ref, y.Ref), cmp.Compare(x.Side, y.Side), cmp.Compare(x.Bmin, y.Bmin), cmp.Compare(x.Bmax, y.Bmax))
		})
		p.FirstLink = links[0]
		for j := 1; j < len(links); j++ {
			t.Links[links[j-1]].Next = links[j]
		}
		t.Links[links[len(links)-1]].Next = detour.NullLink
	}
}
func (g *runtimeGroup) sortPortalsAround(k TileCoord) {
	for z := k.Z - 1; z <= k.Z+1; z++ {
		for x := k.X - 1; x <= k.X+1; x++ {
			for _, l := range g.layers[TileCoord{x, z}] {
				if l.ref != 0 {
					canonicalPortals(g.nav.GetTileAt(x, z, l.baked.Layer))
				}
			}
		}
	}
}
