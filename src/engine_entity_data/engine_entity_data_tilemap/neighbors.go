package engine_entity_data_tilemap

import "kaijuengine.com/engine/systems/tilemap"

// Neighbors returns the four or six edge-adjacent addresses. The four
// logical axes remain stable when a diamond projection is mirrored.
func (g GridEntityData) Neighbors(p tilemap.Coord) []tilemap.Coord {
	if g.Projection != "staggered" && g.Projection != "hexagonal" {
		return []tilemap.Coord{{X: p.X + 1, Y: p.Y}, {X: p.X, Y: p.Y + 1}, {X: p.X - 1, Y: p.Y}, {X: p.X, Y: p.Y - 1}}
	}
	d := g.NeighborOffsets(p)
	if g.Projection == "staggered" {
		return []tilemap.Coord{d["NE"], d["NW"], d["SW"], d["SE"]}
	}
	if g.columns() {
		return []tilemap.Coord{d["NE"], d["N"], d["NW"], d["SW"], d["S"], d["SE"]}
	}
	return []tilemap.Coord{d["E"], d["NE"], d["NW"], d["W"], d["SW"], d["SE"]}
}

// NeighborOffsets labels absolute addresses by their projected compass
// direction. Square and diamond cells include corner contacts for rules.
func (g GridEntityData) NeighborOffsets(p tilemap.Coord) map[string]tilemap.Coord {
	at := func(x, y int) tilemap.Coord { return tilemap.Coord{X: p.X + x, Y: p.Y + y} }
	var d map[string]tilemap.Coord
	switch g.Projection {
	case "isometric", "diamond":
		d = make(map[string]tilemap.Coord, 8)
		for x := -1; x <= 1; x++ {
			for y := -1; y <= 1; y++ {
				if x == 0 && y == 0 {
					continue
				}
				dx, dy := g.position(tilemap.Coord{X: x, Y: y})
				name := ""
				if dy > 0 {
					name = "N"
				} else if dy < 0 {
					name = "S"
				}
				if dx > 0 {
					name += "E"
				} else if dx < 0 {
					name += "W"
				}
				d[name] = at(x, y)
			}
		}
	case "staggered", "hexagonal":
		if g.columns() {
			k := p.X & 1
			d = map[string]tilemap.Coord{"N": at(0, 1), "NE": at(1, k), "NW": at(-1, k), "SE": at(1, k-1), "SW": at(-1, k-1), "S": at(0, -1)}
			if g.Projection == "staggered" {
				d["E"], d["W"] = at(2, 0), at(-2, 0)
			}
		} else {
			k := p.Y & 1
			d = map[string]tilemap.Coord{"E": at(1, 0), "NE": at(k, 1), "NW": at(k-1, 1), "SE": at(k, -1), "SW": at(k-1, -1), "W": at(-1, 0)}
			if g.Projection == "staggered" {
				d["N"], d["S"] = at(0, 2), at(0, -2)
			}
		}
	default:
		d = map[string]tilemap.Coord{"N": at(0, 1), "NE": at(1, 1), "E": at(1, 0), "SE": at(1, -1), "S": at(0, -1), "SW": at(-1, -1), "W": at(-1, 0), "NW": at(-1, 1)}
	}
	return d
}
