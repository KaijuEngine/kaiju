package engine_entity_data_tilemap

import (
	"errors"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/textures"
)

// The palette's source size and offset stay in pixels even on a rectangular
// grid. A tile may extend past any edge of the cell or chunk.
func (g GridEntityData) quad(doc visual2d.SpriteDocument, size matrix.Vec2i, c tilemap.Cell) (visual2d.Quad, error) {
	t, ok := doc.Tile(c.Tile)
	if !ok {
		return visual2d.Quad{}, errors.New("unknown tile")
	}
	r, ok := doc.Region(t.Region)
	if !ok {
		return visual2d.Quad{}, errors.New("unknown tile region")
	}
	region := r.Frame
	region.Pivot = t.Pivot
	q, err := region.Quad(size, doc.PixelsPerUnit, c.FlipX, c.FlipY)
	if err != nil {
		return q, err
	}
	center := matrix.Vec2{matrix.Float(region.Trim[0]) + matrix.Float(region.Source[2])/2, matrix.Float(region.Trim[1]) + matrix.Float(region.Source[3])/2}
	offset := t.Point(center, c.Rotation/90, c.FlipX, c.FlipY)
	offset[1] = -offset[1]
	q.Center = g.Local(c.Coord()).Add(g.CellSize.Scale(.5)).Add(offset.Scale(1 / doc.PixelsPerUnit))
	return q, nil
}

func (g GridEntityData) Bounds(doc visual2d.SpriteDocument, cells tilemap.Cells) (lo, hi matrix.Vec2, ok bool) {
	for _, c := range cells {
		q, err := g.quad(doc, matrix.Vec2i{1<<31 - 1, 1<<31 - 1}, c)
		if err != nil {
			return lo, hi, false
		}
		if c.Rotation%180 != 0 {
			q.Size[0], q.Size[1] = q.Size[1], q.Size[0]
		}
		a, b := q.Center.Subtract(q.Size.Scale(.5)), q.Center.Add(q.Size.Scale(.5))
		for i := range 2 {
			if !ok || a[i] < lo[i] {
				lo[i] = a[i]
			}
			if !ok || b[i] > hi[i] {
				hi[i] = b[i]
			}
		}
		ok = true
	}
	return
}

func (g GridEntityData) Geometry(doc visual2d.SpriteDocument, size matrix.Vec2i, cells tilemap.Cells, tint matrix.Color) ([]rendering.Vertex, []uint32, error) {
	keys := tilemap.Sorted(cells)
	quads := make([]visual2d.Quad, len(keys))
	for i, p := range keys {
		q, err := g.quad(doc, size, cells[p])
		if err != nil {
			return nil, nil, err
		}
		quads[i] = q
	}
	verts, ids := sprite.Geometry([]sprite.Part{{Patches: quads, Tint: tint}})
	for i, p := range keys {
		c := cells[p]
		if c.Rotation == 0 {
			continue
		}
		center := quads[i].Center
		for j := range 4 {
			v := &verts[i*4+j].Position
			x, y := v[0]-center[0], v[1]-center[1]
			for range c.Rotation / 90 {
				x, y = y, -x
			}
			v[0], v[1] = center[0]+x, center[1]+y
		}
	}
	return verts, ids, nil
}

func (d LayerEntityData) DrawOrder(id string, chunk tilemap.Coord) rendering.DrawOrder {
	return rendering.DrawOrder{Layer: d.SortingLayer, LayerName: d.LayerName, Order: d.Order, Entity: id, Part: chunk.Y*65536 + chunk.X + 32768}
}

// Preview creates a single disposable drawing for a brush preview. The caller
// owns submission and sprite.ReleaseDrawing.
func (g GridEntityData) Preview(h *engine.Host, e *engine.Entity, d LayerEntityData, doc visual2d.SpriteDocument, cells tilemap.Cells, tint matrix.Color) (rendering.Drawing, error) {
	if err := g.Validate(); err != nil {
		return rendering.Drawing{}, err
	}
	if err := cells.Validate(doc); err != nil {
		return rendering.Drawing{}, err
	}
	return g.draw(h, e, d.DrawOrder(string(e.Id()), tilemap.Coord{}), doc, cells, tint)
}

func (g GridEntityData) draw(h *engine.Host, e *engine.Entity, order rendering.DrawOrder, doc visual2d.SpriteDocument, cells tilemap.Cells, tint matrix.Color) (rendering.Drawing, error) {
	if len(cells) == 0 {
		return rendering.Drawing{}, errors.New("no tile geometry")
	}
	tex, err := h.TextureCache().Texture(doc.Texture, textures.TextureFilterLinear)
	if err != nil {
		return rendering.Drawing{}, err
	}
	verts, ids, err := g.Geometry(doc, matrix.Vec2i{int32(tex.Width), int32(tex.Height)}, cells, tint)
	if err != nil {
		return rendering.Drawing{}, err
	}
	return sprite.GeometryDrawing(h, &e.Transform, tex, "", order, matrix.Vec4{0, 0, 1, 1}, verts, ids)
}
