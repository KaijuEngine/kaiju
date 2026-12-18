package authoring

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
)

// TileEdit describes a single gesture in layer coordinates. Stamps are sparse,
// relative to their anchor. From and To include both endpoints.
type TileEdit struct {
	Seed     int                    `json:"seed,omitempty"`
	Density  int                    `json:"density,omitempty"`
	Template string                 `json:"template,omitempty"`
	Mask     map[tilemap.Coord]bool `json:"-"`
	Tool     string                 `json:"tool"`
	Path     []tilemap.Coord        `json:"path,omitempty"`
	Stamp    []tilemap.Cell         `json:"stamp,omitempty"`
	From     tilemap.Coord          `json:"from"`
	To       tilemap.Coord          `json:"to"`
	Rotation int                    `json:"rotation,omitempty"`
	FlipX    bool                   `json:"flipX,omitempty"`
	FlipY    bool                   `json:"flipY,omitempty"`
}

// TileChange stores both poses for undo. An empty Tile means vacant. The
// coordinates are populated even on the vacant side.
type TileChange struct {
	Before tilemap.Cell `json:"before"`
	After  tilemap.Cell `json:"after"`
}

// Bound work independently of the map extent. A malformed drag must not
// allocate the entire sparse grid or partially apply a stroke.
const maxTileWrites = 1 << 18

func tileBounds(a, b tilemap.Coord) (lo, hi tilemap.Coord, err error) {
	if !a.Valid() || !b.Valid() {
		return lo, hi, errors.New("tile coordinate outside supported range")
	}
	lo = tilemap.Coord{X: min(a.X, b.X), Y: min(a.Y, b.Y)}
	hi = tilemap.Coord{X: max(a.X, b.X), Y: max(a.Y, b.Y)}
	if hi.Y-lo.Y+1 > maxTileWrites/(hi.X-lo.X+1) {
		err = errors.New("tile selection too large")
	}
	return
}

// CopyTiles returns the occupied cells relative to the lower-left corner.
func CopyTiles(cells tilemap.Cells, from, to tilemap.Coord) ([]tilemap.Cell, error) {
	return CopyTileSelection(cells, from, to, nil)
}
func CopyTileSelection(cells tilemap.Cells, from, to tilemap.Coord, mask map[tilemap.Coord]bool) ([]tilemap.Cell, error) {
	lo, hi, err := tileBounds(from, to)
	if err != nil {
		return nil, err
	}
	// An empty selection is an empty array, including over Lua and JSON.
	stamp := []tilemap.Cell{}
	for y := lo.Y; y <= hi.Y; y++ {
		for x := lo.X; x <= hi.X; x++ {
			if c, ok := cells[tilemap.Coord{X: x, Y: y}]; ok && (mask == nil || mask[c.Coord()]) {
				c.X -= lo.X
				c.Y -= lo.Y
				stamp = append(stamp, c)
			}
		}
	}
	return stamp, nil
}

// TileStamp transforms both the footprint and each tile's orientation. Flips
// precede clockwise turns. A single reflection reverses an existing turn.
func TileStamp(edit TileEdit, at tilemap.Coord) ([]tilemap.Cell, error) {
	if !at.Valid() || len(edit.Stamp) == 0 || len(edit.Stamp) > maxTileWrites {
		return nil, errors.New("expected a bounded tile stamp and anchor")
	}
	if !validTurn(edit.Rotation) {
		return nil, errors.New("rotation must be 0, 90, 180 or 270 degrees")
	}
	out := slices.Clone(edit.Stamp)
	seen := make(map[tilemap.Coord]bool, len(out))
	for i := range out {
		c := &out[i]
		if !c.Coord().Valid() || c.Tile == "" || !validTurn(c.Rotation) {
			return nil, fmt.Errorf("invalid stamp cell %d", i+1)
		}
		if seen[c.Coord()] {
			return nil, errors.New("duplicate stamp coordinate")
		}
		seen[c.Coord()] = true
		if edit.FlipX {
			c.X = -c.X
			c.FlipX = !c.FlipX
		}
		if edit.FlipY {
			c.Y = -c.Y
			c.FlipY = !c.FlipY
		}
		if edit.FlipX != edit.FlipY {
			c.Rotation = -c.Rotation
		}
		c.Rotation = (360 + c.Rotation + edit.Rotation) % 360
		for turn := 0; turn < edit.Rotation; turn += 90 {
			c.X, c.Y = c.Y, -c.X
		}
		c.X += at.X
		c.Y += at.Y
		if !c.Coord().Valid() {
			return nil, errors.New("stamp extends outside supported range")
		}
	}
	return out, nil
}

func validTurn(degrees int) bool {
	return degrees >= 0 && degrees < 360 && degrees%90 == 0
}

// Walk each crossed row/column of the dominant axis, including the endpoint.
// The previous sample is already painted, so skip it at segment joins.
func tileLine(a, b tilemap.Coord, visit func(tilemap.Coord) error) error {
	dx, dy := max(a.X, b.X)-min(a.X, b.X), min(a.Y, b.Y)-max(a.Y, b.Y)
	sx, sy := cmp.Compare(b.X, a.X), cmp.Compare(b.Y, a.Y)
	balance := dx + dy
	for a != b {
		twice := balance * 2
		if twice >= dy {
			balance += dy
			a.X += sx
		}
		if twice <= dx {
			balance += dx
			a.Y += sy
		}
		if err := visit(a); err != nil {
			return err
		}
	}
	return nil
}

func floodTiles(cells tilemap.Cells, seed, lo, hi tilemap.Coord, g grid.GridEntityData, mask map[tilemap.Coord]bool, paint func(tilemap.Coord) error) error {
	inside := func(p tilemap.Coord) bool {
		return (mask == nil || mask[p]) && p.X >= lo.X && p.X <= hi.X && p.Y >= lo.Y && p.Y <= hi.Y
	}
	if !inside(seed) {
		return errors.New("fill seed outside selection")
	}
	match := cells[seed].Tile
	seen := map[tilemap.Coord]bool{seed: true}
	queue := []tilemap.Coord{seed}
	for i := 0; i < len(queue); i++ {
		if len(queue) > maxTileWrites {
			return errors.New("connected selection too large")
		}
		p := queue[i]
		if err := paint(p); err != nil {
			return err
		}
		for _, n := range g.Neighbors(p) {
			if inside(n) && !seen[n] && cells[n].Tile == match {
				seen[n] = true
				queue = append(queue, n)
			}
		}
	}
	return nil
}

// PaintTiles resolves the complete delta before touching the destination.
// A failed transform, overflow or missing tile leaves the map unchanged.
func PaintTiles(cells tilemap.Cells, doc visual2d.SpriteDocument, edit TileEdit) ([]TileChange, error) {
	return PaintGrid(cells, doc, edit, grid.GridEntityData{})
}

// PaintGrid uses the same projection as Stage picking and runtime queries.
func PaintGrid(cells tilemap.Cells, doc visual2d.SpriteDocument, edit TileEdit, g grid.GridEntityData) ([]TileChange, error) {
	if cells == nil {
		return nil, errors.New("missing tile storage")
	}
	switch edit.Tool {
	case "rectangle", "clear":
		return PaintTileRegion(cells, doc, edit)
	case "line":
		if !edit.From.Valid() || !edit.To.Valid() {
			return nil, errors.New("invalid line endpoints")
		}
		edit.Tool = "brush"
		edit.Path = []tilemap.Coord{edit.From, edit.To}
		edit.From, edit.To = tilemap.Coord{}, tilemap.Coord{}
	case "terrain", "terrainErase":
		pending, issues, err := TerrainStroke(cells, doc, edit, g)
		if err != nil {
			return nil, err
		}
		if len(issues) > 0 {
			return nil, errors.New(issues[0].Message)
		}
		return applyTileDelta(cells, pending), nil
	}
	if len(edit.Path) > maxTileWrites {
		return nil, errors.New("tile path too long")
	}
	for _, p := range edit.Path {
		if !p.Valid() {
			return nil, errors.New("tile path outside supported range")
		}
	}
	lo, hi, err := tileBounds(edit.From, edit.To)
	if err != nil {
		return nil, err
	}
	pending := tilemap.Cells{}
	clearAt := func(p tilemap.Coord) { pending[p] = tilemap.Cell{X: p.X, Y: p.Y} }
	switch edit.Tool {
	case "brush", "erase":
		if len(edit.Path) == 0 {
			return nil, errors.New("paint path required")
		}
	case "move", "duplicate", "paste", "fill", "replace":
		if len(edit.Path) != 1 {
			return nil, errors.New("expected one destination or seed")
		}
	case "ellipse", "pattern", "scatter":
	default:
		return nil, fmt.Errorf("unknown tile tool %q", edit.Tool)
	}
	if edit.Tool == "move" || edit.Tool == "duplicate" {
		if !validTurn(edit.Rotation) {
			return nil, errors.New("rotation must be 0, 90, 180 or 270 degrees")
		}
		edit.Stamp, err = CopyTileSelection(cells, lo, hi, edit.Mask)
		if err != nil {
			return nil, err
		}
		if len(edit.Stamp) == 0 {
			return nil, nil
		}
		if edit.Tool == "move" {
			for _, c := range edit.Stamp {
				clearAt(tilemap.Coord{X: lo.X + c.X, Y: lo.Y + c.Y})
			}
		}
	}
	var stamp []tilemap.Cell
	if edit.Tool != "erase" {
		stamp, err = TileStamp(edit, tilemap.Coord{})
		if err != nil {
			return nil, err
		}
		check := make(tilemap.Cells, len(stamp))
		for _, c := range stamp {
			check[c.Coord()] = c
		}
		if err = check.Validate(doc); err != nil {
			return nil, err
		}
	}
	// One anchor for the first sample and one per step on the dominant
	// axis. Reject oversized drags before building a large pending map.
	// Rectangles and fills already have a bounded area and one tile per
	// anchor. Move, duplicate and paste each place one bounded stamp.
	if edit.Tool == "brush" || edit.Tool == "erase" {
		remaining := maxTileWrites/max(1, len(stamp)) - 1
		for i := 1; i < len(edit.Path); i++ {
			a, b := edit.Path[i-1], edit.Path[i]
			remaining -= max(max(a.X, b.X)-min(a.X, b.X), max(a.Y, b.Y)-min(a.Y, b.Y))
			if remaining < 0 {
				return nil, errors.New("stroke too large")
			}
		}
	}
	paint := func(at tilemap.Coord) error {
		if edit.Tool == "erase" {
			clearAt(at)
			return nil
		}
		for _, c := range stamp {
			c.X += at.X
			c.Y += at.Y
			if !c.Coord().Valid() {
				return errors.New("stroke extends outside supported range")
			}
			pending[c.Coord()] = c
		}
		return nil
	}
	switch edit.Tool {
	case "fill":
		if len(stamp) != 1 || stamp[0].Coord() != (tilemap.Coord{}) {
			return nil, errors.New("fill requires one tile at the anchor")
		}
		if err = floodTiles(cells, edit.Path[0], lo, hi, g, edit.Mask, paint); err != nil {
			return nil, err
		}
	case "ellipse", "scatter", "pattern", "replace":
		if err = areaBrush(cells, edit, lo, hi, stamp, pending); err != nil {
			return nil, err
		}
	default:
		if err = paint(edit.Path[0]); err != nil {
			return nil, err
		}
		for i := 1; i < len(edit.Path); i++ {
			if err = tileLine(edit.Path[i-1], edit.Path[i], paint); err != nil {
				return nil, err
			}
		}
	}
	return applyTileDelta(cells, pending), nil
}
func applyTileDelta(cells, pending tilemap.Cells) []TileChange {
	changes := make([]TileChange, 0, len(pending))
	for p, after := range pending {
		before := cells[p]
		before.X, before.Y = p.X, p.Y
		if before == after {
			continue
		}
		if after.Tile == "" {
			delete(cells, p)
		} else {
			cells[p] = after
		}
		changes = append(changes, TileChange{Before: before, After: after})
	}
	slices.SortFunc(changes, func(a, b TileChange) int {
		return cmp.Or(cmp.Compare(a.After.Y, b.After.Y), cmp.Compare(a.After.X, b.After.X))
	})
	return changes
}
