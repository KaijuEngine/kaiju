package engine_entity_data_tilemap

import (
	"cmp"
	"slices"

	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/rendering"
)

// BatchKey groups one projected scanline inside one storage chunk.
// On a diagonal scanline, increasing X also increases (or decreases) Y.
// The sum (or difference) of chunk coordinates strictly increases at
// every crossed chunk edge, so separate chunks cannot share a batch.
func (g GridEntityData) BatchKey(p tilemap.Coord, rows bool) tilemap.Coord {
	if g.orthogonal() {
		return batchKey(p, rows)
	}
	chunk := p.Chunk()
	x := chunk.X
	switch g.Projection {
	case "isometric":
		x += chunk.Y
	case "diamond":
		x -= chunk.Y
	}
	if g.Orientation == "left" {
		x = -x
	}
	_, y := g.position(p)
	return tilemap.Coord{X: x, Y: -y}
}

func (g GridEntityData) DrawOrder(d LayerEntityData, id string, key tilemap.Coord) rendering.DrawOrder {
	order := d.DrawOrder(id, key)
	if !g.orthogonal() {
		// Signed diagonal chunk coordinates span [-65536,65536].
		order.Part = key.Y*(1<<18) + key.X + 65536
	}
	return order
}

// Sorted preserves the established logical row order on rectangular maps.
// Projected maps paint the back row first, then left to right in each row.
func (g GridEntityData) Sorted(cells tilemap.Cells) []tilemap.Coord {
	if g.orthogonal() {
		return tilemap.Sorted(cells)
	}
	out := make([]tilemap.Coord, 0, len(cells))
	for p := range cells {
		out = append(out, p)
	}
	slices.SortFunc(out, func(a, b tilemap.Coord) int {
		ax, ay := g.position(a)
		bx, by := g.position(b)
		return cmp.Or(cmp.Compare(by, ay), cmp.Compare(ax, bx))
	})
	return out
}
