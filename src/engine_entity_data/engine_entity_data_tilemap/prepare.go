package engine_entity_data_tilemap

import (
	"errors"
	"iter"

	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/matrix"
)

// On a linear projected row, identical poses between two endpoints
// cannot extend the bounds. Alternating column heights require every cell.
func (page *chunkPage) extrema(key tilemap.Coord, g GridEntityData, doc visual2d.SpriteDocument) iter.Seq2[tilemap.Coord, tilemap.Cell] {
	linear := !g.columns()
	return func(yield func(tilemap.Coord, tilemap.Cell) bool) {
		for i := 0; i < len(page.records); {
			r := page.records[i]
			end := i
			for linear && end+1 < len(page.records) {
				next := page.records[end+1]
				if next.slot/tilemap.ChunkSize != r.slot/tilemap.ChunkSize || next.tile != r.tile || next.turns != r.turns || next.flips != r.flips {
					break
				}
				end++
			}
			c := r.unpack(key, doc)
			if !yield(c.Coord(), c) {
				return
			}
			if end > i {
				c = page.records[end].unpack(key, doc)
				if !yield(c.Coord(), c) {
					return
				}
			}
			i = end + 1
		}
	}
}
func (page *chunkPage) measure(key tilemap.Coord, g GridEntityData, doc visual2d.SpriteDocument) bool {
	lo, hi, ok := g.boundsFor(doc, page.extrema(key, g, doc))
	if !ok {
		return false
	}
	page.bounds = geometry.AABBFromMinMax(matrix.Vec3{lo[0], lo[1], 0}, matrix.Vec3{hi[0], hi[1], 0})
	return true
}

// ReplacementBuilder snapshots an immutable tileset on the host thread.
// The returned builder validates, packs and measures a private page set on
// a worker. Only its final commit may touch the layer and GPU on the host.
type ReplacementBuilder func(tilemap.Cells) (commit func() error, err error)

func (l *Layer) ReplacementBuilder() ReplacementBuilder {
	if !l.Ready() || len(l.doc.Tiles) == 0 {
		return nil
	}
	doc, g := l.doc, l.grid
	return func(cells tilemap.Cells) (func() error, error) {
		if err := cells.Validate(doc); err != nil {
			return nil, err
		}
		pages := packPages(cells, doc)
		for k, p := range pages {
			if !p.measure(k, g, doc) {
				return nil, errors.New("missing tile bounds")
			}
		}
		return func() error {
			if !l.Ready() || l.grid != g || len(l.doc.Tiles) == 0 || &doc.Tiles[0] != &l.doc.Tiles[0] {
				return errors.New("tile layer changed while preparing paint")
			}
			d := l.settings
			d.Cells = ""
			return l.reconcile(pages, g, d, doc, true, l.view(d))
		}, nil
	}
}
