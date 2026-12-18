package engine_entity_data_tilemap

import (
	"errors"
	"iter"
	"maps"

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
func tileQuad(doc visual2d.SpriteDocument, size matrix.Vec2i, c tilemap.Cell, t visual2d.Tile) (visual2d.Quad, error) {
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
	q.Center = offset.Scale(1 / doc.PixelsPerUnit)
	return q, nil
}

// Bounds includes the union of all animation poses. Each combination of
// tile ID and transform is evaluated only once per chunk.
func (g GridEntityData) Bounds(doc visual2d.SpriteDocument, cells tilemap.Cells) (lo, hi matrix.Vec2, ok bool) {
	return g.boundsFor(doc, maps.All(cells))
}

// Accept a packed chunk iterator as well as a map so a bounds change does
// not require materializing offscreen cell maps.
func (g GridEntityData) boundsFor(doc visual2d.SpriteDocument, cells iter.Seq2[tilemap.Coord, tilemap.Cell]) (lo, hi matrix.Vec2, ok bool) {
	type envelope struct{ a, b matrix.Vec2 }
	cache := make(map[tilemap.Cell]envelope)
	for p, c := range cells {
		c.X, c.Y = 0, 0
		box, found := cache[c]
		if !found {
			tile, exists := doc.Tile(c.Tile)
			if !exists {
				return lo, hi, false
			}
			for n, id := range doc.TileRegions(tile) {
				tile.Region = id
				q, err := tileQuad(doc, matrix.Vec2i{1<<31 - 1, 1<<31 - 1}, c, tile)
				if err != nil {
					return lo, hi, false
				}
				if c.Rotation%180 != 0 {
					q.Size[0], q.Size[1] = q.Size[1], q.Size[0]
				}
				a, b := q.Center.Subtract(q.Size.Scale(.5)), q.Center.Add(q.Size.Scale(.5))
				for i := range 2 {
					if n == 0 || a[i] < box.a[i] {
						box.a[i] = a[i]
					}
					if n == 0 || b[i] > box.b[i] {
						box.b[i] = b[i]
					}
				}
			}
			cache[c] = box
		}
		center := g.Center(p)
		for i := range 2 {
			a, b := center[i]+box.a[i], center[i]+box.b[i]
			if !ok || a < lo[i] {
				lo[i] = a
			}
			if !ok || b > hi[i] {
				hi[i] = b
			}
		}
		ok = true
	}
	return
}

func (g GridEntityData) Geometry(doc visual2d.SpriteDocument, size matrix.Vec2i, cells tilemap.Cells, tint matrix.Color) ([]rendering.Vertex, []uint32, error) {
	keys := g.Sorted(cells)
	quads := make([]visual2d.Quad, len(keys))
	cache := make(map[tilemap.Cell]visual2d.Quad)
	for i, p := range keys {
		c := cells[p]
		c.X, c.Y = 0, 0
		q, found := cache[c]
		if !found {
			t, ok := doc.Tile(c.Tile)
			if !ok {
				return nil, nil, errors.New("unknown tile")
			}
			var err error
			q, err = tileQuad(doc, size, c, t)
			if err != nil {
				return nil, nil, err
			}
			cache[c] = q
		}
		q.Center = q.Center.Add(g.Center(p))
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

func (d LayerEntityData) Overrides(doc visual2d.SpriteDocument) (sprite.Overrides, error) {
	return sprite.ParseOverrides(string(d.Material), d.MaterialParameters, d.MaterialResponses, func(id string) bool {
		_, ok := doc.Tile(id)
		return ok
	})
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
	inputs, err := d.Overrides(doc)
	if err != nil {
		return rendering.Drawing{}, err
	}
	// A multi-tile brush with different keys shares the base appearance.
	key := ""
	for i, p := range g.Sorted(cells) {
		k := inputs.Key(cells[p].Tile)
		if i > 0 && k != key {
			key = ""
			break
		}
		key = k
	}
	return g.draw(h, e, d.DrawOrder(string(e.Id()), tilemap.Coord{}), doc, cells, tint, string(d.Material), inputs, key)
}

func (g GridEntityData) draw(h *engine.Host, e *engine.Entity, order rendering.DrawOrder, doc visual2d.SpriteDocument, cells tilemap.Cells, tint matrix.Color, material string, inputs sprite.Overrides, key string) (rendering.Drawing, error) {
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
	draw, err := sprite.GeometryDrawing(h, &e.Transform, tex, material, order, matrix.Vec4{0, 0, 1, 1}, verts, ids)
	if err != nil {
		return rendering.Drawing{}, err
	}
	if err := inputs.Apply(draw.ShaderData, key); err != nil {
		sprite.ReleaseDrawing(h, draw)
		return rendering.Drawing{}, err
	}
	return draw, nil
}
