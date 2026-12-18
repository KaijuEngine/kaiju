package authoring

import (
	"cmp"
	"errors"
	"slices"

	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
)

// PaintTileRegion applies a bounded bulk edit without expanding a path or
// building a second, dense map of pending cells. Validate the complete
// request first so out-of-range edits never leave partial results.
func PaintTileRegion(cells tilemap.Cells, doc visual2d.SpriteDocument, edit TileEdit) ([]TileChange, error) {
	if cells == nil || !edit.From.Valid() || !edit.To.Valid() {
		return nil, errors.New("invalid tile storage or rectangle")
	}
	const maxRegionWrites = 1 << 20
	left, right := min(edit.From.X, edit.To.X), max(edit.From.X, edit.To.X)
	bottom, top := min(edit.From.Y, edit.To.Y), max(edit.From.Y, edit.To.Y)
	if edit.Tool == "clear" {
		// Empty space has no cost or undo entry, including for huge selections.
		var removed []TileChange
		for p, c := range cells {
			if p.X < left || p.Y < bottom || p.X > right || p.Y > top {
				continue
			}
			if len(removed) >= maxRegionWrites {
				return nil, errors.New("too many cells in selection")
			}
			removed = append(removed, TileChange{Before: c, After: tilemap.Cell{X: p.X, Y: p.Y}})
		}
		slices.SortFunc(removed, func(a, b TileChange) int {
			return cmp.Or(cmp.Compare(a.Before.Y, b.Before.Y), cmp.Compare(a.Before.X, b.Before.X))
		})
		for _, change := range removed {
			delete(cells, change.Before.Coord())
		}
		return removed, nil
	}
	if edit.Tool != "rectangle" || top-bottom+1 > maxRegionWrites/(right-left+1) {
		return nil, errors.New("expected a rectangle of at most 1048576 cells")
	}
	stamp, err := TileStamp(edit, tilemap.Coord{})
	if err != nil {
		return nil, err
	}
	if len(stamp) != 1 || stamp[0].Coord() != (tilemap.Coord{}) {
		return nil, errors.New("rectangle requires one tile at the anchor")
	}
	if err = (tilemap.Cells{{}: stamp[0]}).Validate(doc); err != nil {
		return nil, err
	}
	changes := make([]TileChange, 0, (right-left+1)*(top-bottom+1))
	// Walk contiguous chunk spans in canonical row order, including negative
	// coordinates. The caller receives one delta covering every dirty chunk.
	for y := bottom; y <= top; y++ {
		for x := left; x <= right; {
			chunk := (tilemap.Coord{X: x}).Chunk()
			end := min(right, (chunk.X+1)*tilemap.ChunkSize-1)
			for ; x <= end; x++ {
				p := tilemap.Coord{X: x, Y: y}
				before, after := cells[p], stamp[0]
				before.X, before.Y = x, y
				after.X, after.Y = x, y
				if before != after {
					changes = append(changes, TileChange{Before: before, After: after})
					cells[p] = after
				}
			}
		}
	}
	return changes, nil
}
