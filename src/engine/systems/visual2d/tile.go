package visual2d

import (
	"fmt"
	"maps"
	"strings"
	"unicode/utf8"

	"kaijuengine.com/matrix"
)

// Tile is a local palette entry. Position its pivot at the center of the cell
// plus Offset. Both properties use source pixels, with positive Y down.
// Collision is a project-defined shape key. Metadata is opaque to rendering.
type Tile struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Region      string            `json:"region"`
	Offset      matrix.Vec2       `json:"offset"`
	Pivot       matrix.Vec2       `json:"pivot"`
	AllowRotate bool              `json:"allowRotate,omitempty"`
	AllowFlipX  bool              `json:"allowFlipX,omitempty"`
	AllowFlipY  bool              `json:"allowFlipY,omitempty"`
	Metadata    map[string]string `json:"metadata,omitempty"`
	Collision   string            `json:"collision,omitempty"`
	Clip        string            `json:"clip,omitempty"`
	Terrain     string            `json:"terrain,omitempty"`
	Neighbors   map[string]string `json:"neighbors,omitempty"`
	Weight      int               `json:"weight,omitempty"`
}

func (d SpriteDocument) Tile(id string) (Tile, bool) {
	for _, t := range d.Tiles {
		if t.ID == id {
			return t, true
		}
	}
	return Tile{}, false
}

func (t Tile) Clone() Tile {
	t.Metadata = maps.Clone(t.Metadata)
	t.Neighbors = maps.Clone(t.Neighbors)
	return t
}

// TileRegions includes all poses relevant to bounds and draw order. The
// ordinary region remains the static thumbnail and brush image.
func (d SpriteDocument) TileRegions(t Tile) []string {
	if t.Clip != "" {
		if c, ok := d.Clip(t.Clip); ok {
			ids := make([]string, 0, len(c.Frames)+1)
			ids = append(ids, t.Region)
			for _, f := range c.Frames {
				if f.Region != t.Region {
					ids = append(ids, f.Region)
				}
			}
			return ids
		}
	}
	return []string{t.Region}
}

// Allows tests a clockwise quarter-turn count in [0,3] and two local flips.
func (t Tile) Allows(turns int, flipX, flipY bool) bool {
	return (turns == 0 || t.AllowRotate && turns > 0 && turns < 4) && (!flipX || t.AllowFlipX) && (!flipY || t.AllowFlipY)
}

// Point maps an untrimmed region pixel to an offset from the cell center.
// Flip in local axes before rotating around the pivot. Call Allows before use.
func (t Tile) Point(pixel matrix.Vec2, turns int, flipX, flipY bool) matrix.Vec2 {
	v := pixel.Subtract(t.Pivot)
	if flipX {
		v[0] = -v[0]
	}
	if flipY {
		v[1] = -v[1]
	}
	switch turns {
	case 1:
		v = matrix.Vec2{-v[1], v[0]}
	case 2:
		v = matrix.Vec2{-v[0], -v[1]}
	case 3:
		v = matrix.Vec2{v[1], -v[0]}
	}
	return v.Add(t.Offset)
}

func (d SpriteDocument) validateTiles(regions map[string]bool) error {
	tiles := d.Tiles
	if len(tiles) > MaxSpriteRegions {
		return fmt.Errorf("too many tiles in sprite")
	}
	seen := make(map[string]bool, len(tiles))
	clips := make(map[string]bool, len(d.Clips))
	for _, c := range d.Clips {
		clips[c.ID] = true
	}
	valid := func(s string) bool {
		return utf8.ValidString(s) && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\x00\r\n")
	}
	for _, t := range tiles {
		if !ValidID(t.ID) || seen[t.ID] {
			return fmt.Errorf("invalid or duplicate tile ID %q", t.ID)
		}
		seen[t.ID] = true
		if t.Clip != "" && !clips[t.Clip] {
			return fmt.Errorf("tile %q references missing clip %q", t.Name, t.Clip)
		}
		if t.Weight < 0 || t.Weight > 1000000 {
			return fmt.Errorf("tile %q variant weight must be 0 to 1000000", t.Name)
		}
		if t.Terrain == "" {
			if len(t.Neighbors) > 0 || t.Weight != 0 {
				return fmt.Errorf("tile %q needs a terrain for neighbor rules or weights", t.Name)
			}
		} else if !ValidID(t.Terrain) || TerrainCondition(t.Terrain) {
			return fmt.Errorf("invalid or reserved terrain name %q on tile %q", t.Terrain, t.Name)
		}
		for direction, test := range t.Neighbors {
			if !TerrainDirection(direction) || !ValidID(test) {
				return fmt.Errorf("invalid neighbor rule %q = %q on tile %q", direction, test, t.Name)
			}
		}
		if !valid(t.Name) {
			return fmt.Errorf("expected a name for tile %q", t.ID)
		}
		if !regions[t.Region] {
			return fmt.Errorf("tile %q references missing region %q", t.Name, t.Region)
		}
		for _, v := range []matrix.Vec2{t.Offset, t.Pivot} {
			if !finite(v[0]) || !finite(v[1]) {
				return fmt.Errorf("invalid pivot or offset in tile %q", t.Name)
			}
		}
		if t.Collision != "" && !ValidID(t.Collision) {
			return fmt.Errorf("invalid collision key for tile %q", t.Name)
		}
		for k, v := range t.Metadata {
			if !valid(k) || !utf8.ValidString(v) {
				return fmt.Errorf("invalid metadata on tile %q", t.Name)
			}
		}
	}
	return nil
}

func TerrainDirection(s string) bool {
	switch s {
	case "N", "NE", "E", "SE", "S", "SW", "W", "NW":
		return true
	}
	return false
}

func TerrainCondition(s string) bool {
	switch s {
	case "same", "other", "different", "empty", "occupied":
		return true
	}
	return false
}
