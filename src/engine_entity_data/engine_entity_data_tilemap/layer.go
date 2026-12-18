package engine_entity_data_tilemap

import (
	"errors"
	"log/slog"
	"maps"
	"reflect"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func (LayerEntityData) EntityDataInitPhase() engine.EntityDataPhase {
	return engine.EntityDataPhaseDefault + 1
}

func (d LayerEntityData) Init(e *engine.Entity, h *engine.Host) {
	g := GridFor(e.Parent)
	if g == nil {
		slog.Error("tile layer requires a grid parent", "entity", e.Name())
		return
	}
	layer := NewLayer(h, e, string(e.Id()))
	if err := layer.Refresh(*g, d); err != nil {
		slog.Error("loading tiles", "entity", e.Name(), "error", err)
		return
	}
	e.AddNamedData(LayerBindingKey(), layer)
	e.OnActivate.Add(layer.SyncVisibility)
	e.OnDeactivate.Add(layer.SyncVisibility)
	e.OnDestroy.Add(layer.Close)
}

func LayerFor(e *engine.Entity) *Layer {
	if e != nil {
		for _, data := range e.NamedData(LayerBindingKey()) {
			if l, ok := data.(*Layer); ok {
				return l
			}
		}
	}
	return nil
}

type chunk struct {
	cells tilemap.Cells
	draw  rendering.Drawing
}

// Layer owns only disposable meshes. The entity owns all transforms.
type Layer struct {
	host     *engine.Host
	entity   *engine.Entity
	id       string
	chunks   map[tilemap.Coord]chunk
	grid     GridEntityData
	settings LayerEntityData
	doc      visual2d.SpriteDocument
	rows     bool
	edited   bool
}

func NewLayer(h *engine.Host, e *engine.Entity, id string) *Layer {
	return &Layer{host: h, entity: e, id: id, chunks: make(map[tilemap.Coord]chunk)}
}

func (l *Layer) Grid() GridEntityData { return l.grid }
func (l *Layer) Bounds(cells tilemap.Cells) (matrix.Vec2, matrix.Vec2, bool) {
	return l.grid.Bounds(l.doc, cells)
}
func (l *Layer) Settings() LayerEntityData {
	if l.edited {
		l.settings.Cells, _ = l.Cells().Encode()
		l.edited = false
	}
	return l.settings
}

// A lower row in the chunk to the right may overlap a higher row to
// the left. Use row strips for palettes that can overhang on both axes.
// The storage and inspection grid always remains 32 by 32.
func (g GridEntityData) needsRows(doc visual2d.SpriteDocument) bool {
	var over [2]bool
	for _, t := range doc.Tiles {
		r, _ := doc.Region(t.Region)
		var extent matrix.Vec2
		for i := range 2 {
			a := matrix.Float(r.Trim[i]) - t.Pivot[i]
			extent[i] = max(matrix.Abs(a), matrix.Abs(a+matrix.Float(r.Source[i+2])))
		}
		if t.AllowRotate {
			radius := max(extent[0], extent[1])
			extent = matrix.Vec2{radius, radius}
		}
		for i := range 2 {
			over[i] = over[i] || matrix.Abs(t.Offset[i])+extent[i] > g.CellSize[i]*doc.PixelsPerUnit/2
		}
	}
	return over[0] && over[1]
}

func batchKey(p tilemap.Coord, rows bool) tilemap.Coord {
	key := p.Chunk()
	if rows {
		key.Y = p.Y
	}
	return key
}
func (l *Layer) Cell(p tilemap.Coord) (tilemap.Cell, bool) {
	c, ok := l.chunks[batchKey(p, l.rows)].cells[p]
	return c, ok
}
func (l *Layer) Tile(id string) (visual2d.Tile, bool) { return l.doc.Tile(id) }
func (l *Layer) Cells() tilemap.Cells {
	out := make(tilemap.Cells)
	for _, c := range l.chunks {
		maps.Copy(out, c.cells)
	}
	return out
}

func (l *Layer) Drawings() []rendering.Drawing {
	out := make([]rendering.Drawing, 0, len(l.chunks))
	for _, p := range tilemap.Sorted(l.chunks) {
		out = append(out, l.chunks[p].draw)
	}
	return out
}

func (l *Layer) Close() {
	for _, c := range l.chunks {
		sprite.ReleaseDrawing(l.host, c.draw)
	}
	clear(l.chunks)
}

func (l *Layer) SyncVisibility() {
	for _, c := range l.chunks {
		if l.settings.Visible && l.entity.IsActive() {
			c.draw.ShaderData.Activate()
		} else {
			c.draw.ShaderData.Deactivate()
		}
	}
}

// Refresh stages edits before replacing any drawing, so a bad stroke leaves
// the previous render intact. Stage and game use identical chunk geometry.
func (l *Layer) Refresh(g GridEntityData, d LayerEntityData) error {
	if err := g.Validate(); err != nil {
		return err
	}
	doc, cells, err := d.Resolve(l.host.AssetDatabase().Read)
	if err != nil {
		return err
	}
	reuse := g == l.grid && d.Tileset == l.settings.Tileset && reflect.DeepEqual(l.doc, doc) && d.DrawOrder("", tilemap.Coord{}) == l.settings.DrawOrder("", tilemap.Coord{})
	rows := g.needsRows(doc)
	next := make(map[tilemap.Coord]tilemap.Cells)
	for p, c := range cells {
		key := batchKey(p, rows)
		if next[key] == nil {
			next[key] = make(tilemap.Cells)
		}
		next[key][p] = c
	}
	changed := make(map[tilemap.Coord]chunk)
	for key, group := range next {
		if reuse && maps.Equal(group, l.chunks[key].cells) {
			continue
		}
		draw, err := g.draw(l.host, l.entity, d.DrawOrder(l.id, key), doc, group, matrix.ColorWhite())
		if err != nil {
			for _, c := range changed {
				sprite.ReleaseDrawing(l.host, c.draw)
			}
			return err
		}
		changed[key] = chunk{group, draw}
	}
	for key, c := range l.chunks {
		if _, ok := next[key]; !ok {
			sprite.ReleaseDrawing(l.host, c.draw)
			delete(l.chunks, key)
		}
	}
	l.settings, l.grid, l.doc = d, g, doc
	l.rows, l.edited = rows, false
	for key, c := range changed {
		l.replace(key, c)
	}
	l.SyncVisibility()
	return nil
}

func (l *Layer) replace(key tilemap.Coord, c chunk) {
	if old, ok := l.chunks[key]; ok {
		sprite.ReleaseDrawing(l.host, old.draw)
	}
	if len(c.cells) == 0 {
		delete(l.chunks, key)
		return
	}
	l.chunks[key] = c
	if !l.settings.Visible || !l.entity.IsActive() {
		c.draw.ShaderData.Deactivate()
	}
	l.host.Drawings.AddDrawing(c.draw)
}

func (l *Layer) SetCell(c tilemap.Cell) error { return l.edit(c.Coord(), &c) }
func (l *Layer) Erase(p tilemap.Coord) error  { return l.edit(p, nil) }

func (l *Layer) edit(p tilemap.Coord, value *tilemap.Cell) error {
	if !p.Valid() {
		return errors.New("tile coordinates out of range")
	}
	old, ok := l.Cell(p)
	if (value == nil && !ok) || (value != nil && ok && old == *value) {
		return nil
	}
	key := batchKey(p, l.rows)
	cells := maps.Clone(l.chunks[key].cells)
	if cells == nil {
		cells = make(tilemap.Cells)
	}
	if value == nil {
		delete(cells, p)
	} else {
		cells[p] = *value
	}
	if err := cells.Validate(l.doc); err != nil {
		return err
	}
	c := chunk{cells: cells}
	if len(cells) != 0 {
		draw, err := l.grid.draw(l.host, l.entity, l.settings.DrawOrder(l.id, key), l.doc, cells, matrix.ColorWhite())
		if err != nil {
			return err
		}
		c.draw = draw
	}
	l.replace(key, c)
	l.edited = true
	return nil
}
