package authoring

import (
	"errors"
	"fmt"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
)

// ConnectedTiles selects only edge-connected occupied cells of the same type.
// An empty seed never walks an unbounded area.
func ConnectedTiles(cells tilemap.Cells, g grid.GridEntityData, seed tilemap.Coord) (map[tilemap.Coord]bool, tilemap.Coord, tilemap.Coord, error) {
	if !seed.Valid() || cells[seed].Tile == "" {
		return nil, seed, seed, errors.New("choose an occupied cell")
	}
	selected := map[tilemap.Coord]bool{}
	lo, hi := seed, seed
	limit := tilemap.MaxCoordinate
	err := floodTiles(cells, seed, tilemap.Coord{X: -limit, Y: -limit}, tilemap.Coord{X: limit, Y: limit}, g, nil, func(p tilemap.Coord) error {
		selected[p] = true
		lo.X, lo.Y = min(lo.X, p.X), min(lo.Y, p.Y)
		hi.X, hi.Y = max(hi.X, p.X), max(hi.Y, p.Y)
		return nil
	})
	return selected, lo, hi, err
}

// SplitMix64 finalizer. Variation depends only on the coordinate and seed,
// so splitting a large area into adjacent strokes gives identical results.
func scatterHash(seed int, p tilemap.Coord) uint64 {
	n := uint64(seed)*0x9e3779b97f4a7c15 + uint64(uint32(p.X))<<32 + uint64(uint32(p.Y))
	n = (n ^ (n >> 30)) * 0xbf58476d1ce4e5b9
	n = (n ^ (n >> 27)) * 0x94d049bb133111eb
	return n ^ (n >> 31)
}

func areaBrush(cells tilemap.Cells, edit TileEdit, lo, hi tilemap.Coord, stamp []tilemap.Cell, pending tilemap.Cells) error {
	one := stamp[0]
	var match string
	var pattern tilemap.Cells
	a, b := one.Coord(), one.Coord()
	switch edit.Tool {
	case "ellipse", "replace":
		if len(stamp) != 1 {
			return errors.New("choose one tile for ellipse or replace")
		}
		if edit.Tool == "replace" {
			seed := edit.Path[0]
			if seed.X < lo.X || seed.X > hi.X || seed.Y < lo.Y || seed.Y > hi.Y || (edit.Mask != nil && !edit.Mask[seed]) {
				return errors.New("replace seed outside selection")
			}
			match = cells[seed].Tile
		}
	case "pattern":
		pattern = tilemap.Cells{}
		for _, c := range stamp {
			a.X, a.Y = min(a.X, c.X), min(a.Y, c.Y)
			b.X, b.Y = max(b.X, c.X), max(b.Y, c.Y)
			pattern[c.Coord()] = c
		}
	case "scatter":
		if edit.Density == 0 {
			edit.Density = 50
		}
		if edit.Density < 1 || edit.Density > 100 {
			return errors.New("scatter density must be 1 to 100")
		}
	}
	w, h := int64(hi.X-lo.X+1), int64(hi.Y-lo.Y+1)
	for y := lo.Y; y <= hi.Y; y++ {
		for x := lo.X; x <= hi.X; x++ {
			p := tilemap.Coord{X: x, Y: y}
			if edit.Mask != nil && !edit.Mask[p] {
				continue
			}
			c := one
			switch edit.Tool {
			case "replace":
				if cells[p].Tile != match {
					continue
				}
			case "ellipse":
				// Test cell centers against the ellipse inscribed in the inclusive box.
				dx, dy := int64(x-lo.X)*2+1-w, int64(y-lo.Y)*2+1-h
				if dx*dx*h*h+dy*dy*w*w > w*w*h*h {
					continue
				}
			case "pattern":
				c = pattern[tilemap.Coord{X: a.X + (x-lo.X)%(b.X-a.X+1), Y: a.Y + (y-lo.Y)%(b.Y-a.Y+1)}]
				if c.Tile == "" {
					continue
				}
			case "scatter":
				n := scatterHash(edit.Seed, p)
				if int(n%100) >= edit.Density {
					continue
				}
				c = stamp[(n/100)%uint64(len(stamp))]
			}
			c.X, c.Y = x, y
			pending[p] = c
		}
	}
	return nil
}

// TerrainStroke resolves the paint preview without mutating any cells.
func TerrainStroke(cells tilemap.Cells, doc visual2d.SpriteDocument, edit TileEdit, g grid.GridEntityData) (tilemap.Cells, []TerrainIssue, error) {
	terrain := ""
	if edit.Tool == "terrain" {
		if len(edit.Stamp) != 1 {
			return nil, nil, errors.New("choose a single terrain tile")
		}
		tile, ok := doc.Tile(edit.Stamp[0].Tile)
		if !ok || tile.Terrain == "" {
			return nil, nil, errors.New("choose a tile with terrain rules")
		}
		terrain = tile.Terrain
	}
	if len(edit.Path) == 0 || len(edit.Path) > maxTileWrites {
		return nil, nil, errors.New("expected a bounded terrain path")
	}
	var points []tilemap.Coord
	appendPoint := func(p tilemap.Coord) error {
		if len(points) >= maxTileWrites || !p.Valid() {
			return fmt.Errorf("terrain stroke exceeds limits at (%d,%d)", p.X, p.Y)
		}
		points = append(points, p)
		return nil
	}
	for i, p := range edit.Path {
		if !p.Valid() {
			return nil, nil, errors.New("invalid terrain cell")
		}
		var err error
		if i == 0 {
			err = appendPoint(p)
		} else {
			err = tileLine(edit.Path[i-1], p, appendPoint)
		}
		if err != nil {
			return nil, nil, err
		}
	}
	return ResolveTerrain(doc, cells, points, terrain, edit.Seed, g)
}
