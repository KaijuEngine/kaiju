package stage_workspace

import (
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

type tilePainter struct {
	w             *StageWorkspace
	e             *editor_stage_manager.StageEntity
	binding       *entity_data_binding.EntityDataEntry
	grid          grid.GridEntityData
	layer         grid.LayerEntityData
	doc           visual2d.SpriteDocument
	cells         tilemap.Cells
	state         tileState
	scroll        float32
	sheet         *rendering.Texture
	regions       map[string]matrix.Vec4
	contentScroll *[2]float32
	gesture       *tileGesture
	pending       <-chan fillResult
	ghost         rendering.Drawing
	ghostCell     tilemap.Coord
}
type tileState struct {
	chunks, solo bool
	mask         map[tilemap.Coord]bool
	brush        authoring.TileEdit
	selected     bool
	from, to     tilemap.Coord
}

type tileGesture struct {
	edit    authoring.TileEdit
	history *tileHistory
}

func (s tileState) begin(at tilemap.Coord) authoring.TileEdit {
	b := s.brush
	switch b.Tool {
	case "select", "rectangle", "clear", "line", "ellipse", "pattern", "scatter":
		b.From, b.To = at, at
	case "move", "duplicate", "fill", "replace":
		b.Mask = s.mask
		b.From, b.To = s.from, s.to
		b.Path = []tilemap.Coord{at}
	default:
		b.Path = []tilemap.Coord{at}
	}
	return b
}
func extendTilePath(b *authoring.TileEdit, at tilemap.Coord) {
	switch b.Tool {
	case "select", "rectangle", "clear", "line", "ellipse", "pattern", "scatter":
		b.To = at
	case "brush", "erase", "terrain", "terrainErase", "entity":
		if b.Path[len(b.Path)-1] != at {
			b.Path = append(b.Path, at)
		}
	default:
		b.Path[0] = at
	}
}

func (t *tilePainter) cursor(v *editor_stage_view.StageView) (tilemap.Coord, bool) {
	m := &t.w.Host.Window.Mouse
	p, size := v.ViewportMousePosition(m), v.ViewportSize()
	if p[0] < 0 || p[1] < 0 || p[0] >= size[0] || p[1] >= size[1] {
		return tilemap.Coord{}, false
	}
	return t.grid.RayCell(t.e.Transform.WorldMatrix(), v.Camera().RayCast(m))
}

// The live layer only changes on release. A cancelled gesture, picker or
// selection therefore has no history entry and never dirties the renderer.
func (t *tilePainter) UpdateViewportTool(v *editor_stage_view.StageView) bool {
	if t.pending != nil {
		return true
	}
	at, ok := t.cursor(v)
	if !ok {
		v.CancelToolStroke()
		return true
	}
	m := &t.w.Host.Window.Mouse
	if !v.ToolStrokeActive() {
		if !m.Pressed(hid.MouseButtonLeft) {
			return true
		}
		if t.state.brush.Tool == "connected" {
			mask, lo, hi, err := authoring.ConnectedTiles(t.cells, t.grid, at)
			if err != nil {
				t.status(err.Error())
				return true
			}
			t.state.mask, t.state.from, t.state.to, t.state.selected = mask, lo, hi, true
			t.status("Connected cells selected. Choose Replace, Copy, Move or Duplicate.")
			return true
		}
		if t.state.brush.Tool == "pick" {
			if cell, ok := t.cells[at]; ok {
				t.state.brush = authoring.TileEdit{Tool: "brush", Stamp: []tilemap.Cell{{Tile: cell.Tile}}, Rotation: cell.Rotation, FlipX: cell.FlipX, FlipY: cell.FlipY}
				t.syncPalette()
			} else {
				t.status("No tile here")
			}
			return true
		}
		if err := t.readBrushValues(); err != nil {
			t.status(err.Error())
			return true
		}
		h := &tileHistory{host: t.w.Host, e: t.e, binding: t.binding}
		if v.BeginToolStroke(h) {
			t.gesture = &tileGesture{edit: t.state.begin(at), history: h}
			t.clearGhost()
		}
		return true
	}
	g := t.gesture
	extendTilePath(&g.edit, at)
	if !m.Released(hid.MouseButtonLeft) {
		return true
	}
	t.gesture = nil
	t.clearGhost()
	if g.edit.Tool == "select" {
		t.state.mask = nil
		t.state.from, t.state.to, t.state.selected = g.edit.From, g.edit.To, true
		v.CancelToolStroke()
		t.status("Choose Fill, Move, Duplicate or Copy")
		return true
	}
	if g.edit.Tool == "entity" || g.edit.Tool == "convert" {
		v.CancelToolStroke()
		if err := t.placeEntities(g.edit); err != nil {
			t.status(err.Error())
		}
		return true
	}
	if largeFill(g.edit, len(t.cells)) {
		v.CancelToolStroke()
		t.startFill(g.edit)
		return true
	}
	changes, err := authoring.PaintGrid(t.cells, t.doc, g.edit, t.grid)
	if err == nil && len(changes) > 0 {
		var raw string
		raw, err = g.history.store(t.cells)
		if err == nil {
			t.layer.Cells = raw
			g.history.record(changes)
			if g.edit.Tool == "move" {
				t.state.followMove(g.edit)
				t.syncPalette()
			}
			t.status("")
			return true
		}
		applyTileHistory(t.cells, changes, false)
	}
	if err != nil {
		t.status(err.Error())
	}
	v.CancelToolStroke()
	return true
}

// The destination is now the active selection. Keep its empty border, even
// for a sparse selection, and avoid repeating a transform on the next move.
func (s *tileState) followMove(edit authoring.TileEdit) {
	a, b := edit.From, edit.To
	dx, dy := max(a.X, b.X)-min(a.X, b.X), max(a.Y, b.Y)-min(a.Y, b.Y)
	if edit.FlipX {
		dx = -dx
	}
	if edit.FlipY {
		dy = -dy
	}
	for range edit.Rotation / 90 {
		dx, dy = dy, -dx
	}
	p := edit.Path[0]
	s.from = tilemap.Coord{X: p.X + min(dx, 0), Y: p.Y + min(dy, 0)}
	s.to = tilemap.Coord{X: p.X + max(dx, 0), Y: p.Y + max(dy, 0)}
	if s.mask != nil {
		s.mask = map[tilemap.Coord]bool{}
		placed, _ := authoring.TileStamp(edit, p)
		for _, c := range placed {
			s.mask[c.Coord()] = true
		}
	}
	s.brush.Rotation, s.brush.FlipX, s.brush.FlipY = 0, false, false
}

// Retain just the changed cells. Re-read the current binding on undo/redo,
// so unrelated changes (including other chunks) do not get overwritten.
type tileHistory struct {
	host    *engine.Host
	e       *editor_stage_manager.StageEntity
	binding *entity_data_binding.EntityDataEntry
	changes []authoring.TileChange
	runs    []tileRun
}

func (h *tileHistory) store(cells tilemap.Cells) (string, error) {
	raw, err := cells.Encode()
	if err != nil {
		return "", err
	}
	return h.storeEncoded(cells, raw, nil)
}
func (h *tileHistory) storeEncoded(cells tilemap.Cells, raw string, commit func() error) (string, error) {
	if commit == nil {
		commit = func() error { return data_binding_renderer.UpdatedTileCells(h.binding, h.host, h.e, cells) }
	}
	old := h.binding.FieldValueByName("Cells")
	if err := h.binding.TrySetFieldByName("Cells", raw); err != nil {
		return "", err
	}
	if err := commit(); err != nil {
		h.binding.SetFieldByName("Cells", old)
		return "", err
	}
	return raw, nil
}
func applyTileHistory(cells tilemap.Cells, changes []authoring.TileChange, redo bool) {
	for _, change := range changes {
		cell := change.Before
		if redo {
			cell = change.After
		}
		if cell.Tile == "" {
			delete(cells, cell.Coord())
		} else {
			cells[cell.Coord()] = cell
		}
	}
}
func (h *tileHistory) apply(redo bool) {
	if len(h.changes) == 0 && len(h.runs) == 0 || !slices.Contains(h.e.DataBindings(), h.binding) {
		return
	}
	raw, _ := h.binding.FieldValueByName("Cells").(string)
	cells, err := tilemap.Decode(raw)
	if err != nil {
		return
	}
	h.replay(cells, redo)
	h.store(cells)
}
func (h *tileHistory) Undo()   { h.apply(false) }
func (h *tileHistory) Redo()   { h.apply(true) }
func (h *tileHistory) Delete() {}
func (h *tileHistory) Exit()   {}
