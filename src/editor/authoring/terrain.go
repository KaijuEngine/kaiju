package authoring

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"

	"kaijuengine.com/engine/systems/tilemap"
	v "kaijuengine.com/engine/systems/visual2d"
)

// A missing rule is a preview diagnostic. The caller must not commit a
// partial terrain stroke if any coordinate has no match.
type TerrainIssue struct {
	X       int    `json:"x"`
	Y       int    `json:"y"`
	Terrain string `json:"terrain"`
	Message string `json:"message"`
}

type TerrainMatch struct {
	Matched    bool     `json:"matched"`
	Tile       string   `json:"tile,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	Message    string   `json:"message,omitempty"`
}

type terrainPalette struct {
	labels   map[string]string
	variants map[string][]*v.Tile
}

func terrainRules(doc v.SpriteDocument) terrainPalette {
	p := terrainPalette{labels: make(map[string]string, len(doc.Tiles)), variants: map[string][]*v.Tile{}}
	for i := range doc.Tiles {
		t := &doc.Tiles[i]
		if t.Terrain == "" {
			p.labels[t.ID] = "occupied"
			continue
		}
		p.labels[t.ID] = t.Terrain
		p.variants[t.Terrain] = append(p.variants[t.Terrain], t)
	}
	for _, set := range p.variants {
		// Search more specific rules first. Stable IDs make ties independent
		// of palette order.
		slices.SortFunc(set, func(a, b *v.Tile) int {
			if n := len(b.Neighbors) - len(a.Neighbors); n != 0 {
				return n
			}
			return cmp.Compare(a.ID, b.ID)
		})
	}
	return p
}

// A named terrain is an exact match. Untyped, occupied neighbors match
// "occupied" but do not count as a named terrain for an "other" transition.
func terrainTest(test, center, neighbor string) bool {
	switch test {
	case "same":
		return neighbor == center
	case "empty":
		return neighbor == ""
	case "occupied":
		return neighbor != ""
	case "other":
		return neighbor != "" && neighbor != "occupied" && neighbor != center
	case "different":
		return neighbor != center
	default:
		return neighbor == test
	}
}

func terrainRoll(p tilemap.Coord, seed int, terrain string) uint64 {
	var buf [24]byte
	binary.LittleEndian.PutUint64(buf[:8], uint64(seed))
	binary.LittleEndian.PutUint64(buf[8:16], uint64(p.X))
	binary.LittleEndian.PutUint64(buf[16:], uint64(p.Y))
	h := sha256.New()
	h.Write(buf[:])
	h.Write([]byte(terrain))
	return binary.LittleEndian.Uint64(h.Sum(nil))
}

func (r terrainPalette) match(at tilemap.Coord, seed int, terrain string, neighbors map[string]string) TerrainMatch {
	var result TerrainMatch
	best := -1
	var total uint64
	var local [8]*v.Tile
	choices := local[:0]
	for _, t := range r.variants[terrain] {
		score := len(t.Neighbors)
		if score < best {
			break
		}
		matches := true
		for direction, test := range t.Neighbors {
			actual, available := neighbors[direction]
			if !available || !terrainTest(test, terrain, actual) {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		best = score
		choices = append(choices, t)
		total += uint64(max(1, t.Weight))
	}
	if len(choices) == 0 {
		var context []string
		for _, dir := range []string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"} {
			if label := neighbors[dir]; label != "" {
				context = append(context, dir+"="+label)
			}
		}
		around := "no occupied neighbors"
		if len(context) != 0 {
			around = strings.Join(context, ", ")
		}
		result.Message = fmt.Sprintf("No matching %q terrain rule at (%d, %d) with %s.", terrain, at.X, at.Y, around)
		return result
	}
	roll := uint64(0)
	if len(choices) > 1 {
		roll = terrainRoll(at, seed, terrain) % total
	}
	for _, t := range choices {
		result.Candidates = append(result.Candidates, t.ID)
		if !result.Matched {
			weight := uint64(max(1, t.Weight))
			if roll < weight {
				result.Matched = true
				result.Tile = t.ID
			} else {
				roll -= weight
			}
		}
	}
	return result
}

// PreviewTerrain evaluates a hypothetical eight-neighbor layout. Omitted
// neighbors are empty, while "occupied" represents an untyped tile.
func PreviewTerrain(doc v.SpriteDocument, terrain string, neighbors map[string]string, at tilemap.Coord, seed int) (TerrainMatch, error) {
	if !at.Valid() || !v.ValidID(terrain) || v.TerrainCondition(terrain) {
		return TerrainMatch{}, errors.New("expected a terrain and valid tile coordinates")
	}
	layout := map[string]string{"N": "", "NE": "", "E": "", "SE": "", "S": "", "SW": "", "W": "", "NW": ""}
	for direction, label := range neighbors {
		if !v.TerrainDirection(direction) {
			return TerrainMatch{}, fmt.Errorf("unknown terrain direction %q", direction)
		}
		switch label {
		case "same":
			label = terrain
		case "empty":
			label = ""
		case "other", "different":
			return TerrainMatch{}, fmt.Errorf("give %s a specific neighboring terrain", direction)
		default:
			if label != "" && !v.ValidID(label) {
				return TerrainMatch{}, fmt.Errorf("invalid %s neighbor %q", direction, label)
			}
		}
		layout[direction] = label
	}
	return terrainRules(doc).match(at, seed, terrain, layout), nil
}

type TerrainGrid interface {
	Validate() error
	NeighborOffsets(tilemap.Coord) map[string]tilemap.Coord
}

// ResolveTerrain first overlays every painted label, then resolves each touched
// cell and its one-ring neighbors from that frozen layout. This includes cells
// across chunk boundaries. Empty terrain erases. Empty Tile in the sparse
// output means delete. No preview, invalid request or diagnostic mutates cells.
func ResolveTerrain(doc v.SpriteDocument, cells tilemap.Cells, painted []tilemap.Coord, terrain string, seed int, grid TerrainGrid) (tilemap.Cells, []TerrainIssue, error) {
	if err := grid.Validate(); err != nil {
		return nil, nil, err
	}
	if len(painted) > maxTileWrites {
		return nil, nil, errors.New("terrain path too long")
	}
	rules := terrainRules(doc)
	if terrain != "" && len(rules.variants[terrain]) == 0 {
		return nil, nil, fmt.Errorf("unknown terrain %q", terrain)
	}
	touched := make(map[tilemap.Coord]bool, len(painted))
	region := make(map[tilemap.Coord]bool, len(painted))
	for _, p := range painted {
		if !p.Valid() {
			return nil, nil, errors.New("terrain outside supported range")
		}
		if touched[p] {
			continue
		}
		touched[p] = true
		region[p] = true
		for _, q := range grid.NeighborOffsets(p) {
			if q.Valid() && cells[q].Tile != "" {
				region[q] = true
			}
		}
		if len(region) > maxTileWrites {
			return nil, nil, errors.New("terrain stroke and neighbors exceed the tile edit limit")
		}
	}
	label := func(p tilemap.Coord) string {
		if touched[p] {
			return terrain
		}
		return rules.labels[cells[p].Tile]
	}
	changes := tilemap.Cells{}
	var issues []TerrainIssue
	for _, p := range tilemap.Sorted(region) {
		old, occupied := cells[p]
		current := label(p)
		if current == "" {
			if touched[p] && occupied {
				changes[p] = tilemap.Cell{X: p.X, Y: p.Y}
			}
			continue
		}
		if current == "occupied" {
			continue
		}
		neighbors := make(map[string]string, 8)
		for dir, q := range grid.NeighborOffsets(p) {
			neighbors[dir] = label(q)
		}
		match := rules.match(p, seed, current, neighbors)
		if !match.Matched {
			issues = append(issues, TerrainIssue{X: p.X, Y: p.Y, Terrain: current, Message: match.Message})
			continue
		}
		next := tilemap.Cell{X: p.X, Y: p.Y, Tile: match.Tile}
		if old != next && (touched[p] || old.Tile != match.Tile) {
			changes[p] = next
		}
	}
	return changes, issues, nil
}
