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
	return t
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

func validateTiles(tiles []Tile, regions map[string]bool) error {
	if len(tiles) > MaxSpriteRegions {
		return fmt.Errorf("too many tiles in sprite")
	}
	seen := make(map[string]bool, len(tiles))
	valid := func(s string) bool {
		return utf8.ValidString(s) && strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\x00\r\n")
	}
	for _, t := range tiles {
		if !ValidID(t.ID) || seen[t.ID] {
			return fmt.Errorf("invalid or duplicate tile ID %q", t.ID)
		}
		seen[t.ID] = true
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
