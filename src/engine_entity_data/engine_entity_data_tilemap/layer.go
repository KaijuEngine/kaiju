package engine_entity_data_tilemap

import (
	"errors"
	"log/slog"
	"maps"
	"reflect"

	"kaijuengine.com/engine"
	"kaijuengine.com/engine/geometry"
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
	for _, data := range e.NamedData(ColliderBindingKey()) {
		if d, ok := data.(TileColliderEntityData); ok {
			if err := layer.ConfigureCollider(&d); err != nil {
				slog.Error("loading tile collider", "entity", e.Name(), "error", err)
				return
			}
		}
	}
	if err := layer.Refresh(*g, d); err != nil {
		slog.Error("loading tiles", "entity", e.Name(), "error", err)
		return
	}
	e.AddNamedData(LayerBindingKey(), layer)
	if layer.collider != nil {
		layer.collider.bind(e, h)
	}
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

// Layer keeps compact logical pages separate from resident drawing batches.
type Layer struct {
	host                           *engine.Host
	entity                         *engine.Entity
	id                             string
	chunks                         map[tilemap.Coord]chunk
	grid                           GridEntityData
	settings                       LayerEntityData
	doc                            visual2d.SpriteDocument
	pages                          map[tilemap.Coord]*chunkPage
	counts                         StreamStats
	rows                           bool
	animation                      tileAnimation
	collider                       *Collider
	isolated, streaming, scheduled bool
	lastView                       streamView
	views                          []rendering.RenderViewFrame
	planes                         []geometry.Frustum
	// DrawingsChanged lets an editor refresh pick geometry after streaming.
	DrawingsChanged func()
}

func NewLayer(h *engine.Host, e *engine.Entity, id string) *Layer {
	return &Layer{host: h, entity: e, id: id, chunks: make(map[tilemap.Coord]chunk)}
}

func (l *Layer) Grid() GridEntityData { return l.grid }
func (l *Layer) Bounds(cells tilemap.Cells) (matrix.Vec2, matrix.Vec2, bool) {
	return l.grid.Bounds(l.doc, cells)
}
func (l *Layer) Settings() LayerEntityData {
	d := l.settings
	if d.Cells == "" && len(l.pages) > 0 {
		d.Cells, _ = l.Cells().Encode()
	}
	return d
}

// A lower row in the chunk to the right may overlap a higher row to
// the left. Use row strips for palettes that can overhang on both axes.
// The storage and inspection grid always remains 32 by 32.
func (g GridEntityData) needsRows(doc visual2d.SpriteDocument) bool {
	if g.Projection != "" && g.Projection != "orthogonal" {
		return true
	}
	var over [2]bool
	var regions map[string]*visual2d.Region
	if len(doc.Tiles) > 64 {
		regions = make(map[string]*visual2d.Region, len(doc.Regions))
		for i := range doc.Regions {
			regions[doc.Regions[i].ID] = &doc.Regions[i]
		}
	}
	for _, t := range doc.Tiles {
		for _, id := range doc.TileRegions(t) {
			var r visual2d.Region
			if regions == nil {
				r, _ = doc.Region(id)
			} else if p := regions[id]; p != nil {
				r = *p
			}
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
func (l *Layer) Tile(id string) (visual2d.Tile, bool) { return l.doc.Tile(id) }

func (l *Layer) Visible() bool {
	return l.settings.Visible && !l.isolated && l.entity.IsActive() && !l.collisionOnly()
}

func (l *Layer) SetIsolatedOut(hidden bool) {
	l.isolated = hidden
	l.SyncVisibility()
}

func (l *Layer) Drawings() []rendering.Drawing {
	out := make([]rendering.Drawing, 0, len(l.chunks))
	for _, p := range tilemap.Sorted(l.chunks) {
		out = append(out, l.chunks[p].draw)
	}
	return out
}

func (l *Layer) Ready() bool { return l.pages != nil }

func (l *Layer) Close() {
	l.stopTileAnimations()
	if c := l.collider; c != nil && c.release != nil {
		c.release()
	}
	l.collider = nil
	l.streaming = false
	l.pages = nil
	l.settings = LayerEntityData{}
	l.doc = visual2d.SpriteDocument{}
	l.counts = StreamStats{}
	l.lastView = streamView{}
	for _, c := range l.chunks {
		sprite.ReleaseDrawing(l.host, c.draw)
	}
	clear(l.chunks)
}

func (l *Layer) SyncVisibility() {
	for _, c := range l.chunks {
		if l.Visible() {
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
	reuse := g == l.grid && d.Tileset == l.settings.Tileset && reflect.DeepEqual(l.doc, doc) && g.DrawOrder(d, "", tilemap.Coord{}) == g.DrawOrder(l.settings, "", tilemap.Coord{})
	reuse = reuse && d.Material == l.settings.Material && d.MaterialParameters == l.settings.MaterialParameters && d.MaterialResponses == l.settings.MaterialResponses
	if d.Stream {
		d.Cells = ""
	}
	pages := packPages(cells, doc)
	if err := l.reconcile(pages, g, d, doc, reuse, l.view(d)); err != nil {
		return err
	}
	l.streaming = d.Stream
	if l.streaming && !l.scheduled {
		l.scheduled = true
		l.host.RunBeforeRender(l.beforeRender)
	}
	l.SyncVisibility()
	return nil
}

func (l *Layer) replace(key tilemap.Coord, c chunk) {
	if old, ok := l.chunks[key]; ok {
		l.untrackAnimations(key)
		sprite.ReleaseDrawing(l.host, old.draw)
	}
	if len(c.cells) == 0 {
		delete(l.chunks, key)
		return
	}
	l.chunks[key] = c
	l.trackAnimations(key)
	if !l.Visible() {
		c.draw.ShaderData.Deactivate()
	}
	l.host.Drawings.AddDrawing(c.draw)
}

// ReplaceCells accepts a complete, already decoded selection of authored
// cells. Retain identical pages and only regenerate changed resident batches.
func (l *Layer) ReplaceCells(cells tilemap.Cells) error {
	if l.pages == nil {
		return errors.New("uninitialized tile layer")
	}
	if err := cells.Validate(l.doc); err != nil {
		return err
	}
	d := l.settings
	d.Cells = ""
	return l.reconcile(packPages(cells, l.doc), l.grid, d, l.doc, true, l.view(d))
}

func (l *Layer) SetCell(c tilemap.Cell) error {
	if c.Tile == "" {
		return errors.New("tile ID required")
	}
	return l.SetCells(tilemap.Cells{c.Coord(): c})
}

func (l *Layer) Erase(p tilemap.Coord) error {
	return l.SetCells(tilemap.Cells{p: {X: p.X, Y: p.Y}})
}

// SetCells applies one sparse change set atomically. An empty tile ID clears
// a cell. Only touched pages are decoded, even for offscreen edits.
func (l *Layer) SetCells(changes tilemap.Cells) error {
	if len(changes) == 0 {
		return nil
	}
	if l.pages == nil {
		return errors.New("uninitialized tile layer")
	}
	// Validate additions before applying any deletion. Keep the common
	// paint-only case allocation free here.
	paint := changes
	var hasDeletes bool
	for p, c := range changes {
		if !p.Valid() || p != c.Coord() {
			return errors.New("invalid tile coordinate")
		}
		if c.Tile == "" {
			if !hasDeletes {
				paint = maps.Clone(changes)
				hasDeletes = true
			}
			delete(paint, p)
		}
	}
	if err := paint.Validate(l.doc); err != nil {
		return err
	}
	next := maps.Clone(l.pages)
	for key, patch := range packPages(changes, l.doc) {
		var before []packedCell
		if old := l.pages[key]; old != nil {
			before = old.records
		}
		patch.records = mergeRecords(before, patch.records)
		if len(patch.records) == 0 {
			delete(next, key)
		} else {
			next[key] = patch
		}
	}
	d := l.settings
	d.Cells = ""
	return l.reconcile(next, l.grid, d, l.doc, true, l.view(d))
}
