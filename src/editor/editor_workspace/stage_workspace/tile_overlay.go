package stage_workspace

import (
	"fmt"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d/sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func (t *tilePainter) clearGhost() {
	if t.ghost.ShaderData != nil {
		sprite.ReleaseDrawing(t.w.Host, t.ghost)
		t.ghost = rendering.Drawing{}
	}
}

func (t *tilePainter) paint(v *editor_stage_view.StageView) {
	layer, ok := data_binding_renderer.TileLayer(t.e)
	cfg, hasGrid := data_binding_renderer.TileGrid(t.e)
	if !ok || !hasGrid || cfg.Validate() != nil || layer.Tileset != t.layer.Tileset ||
		!slices.Contains(t.e.DataBindings(), t.binding) || !tileEditable(t.e, layer) {
		v.StopInteractiveTool()
		return
	}
	if layer != t.layer || cfg != t.grid {
		if t.pending != nil {
			t.pending = nil
			t.status("Layer changed. Fill cancelled.")
		}
		v.CancelToolStroke()
		cells, err := tilemap.Decode(layer.Cells)
		if err != nil || cells.Validate(t.doc) != nil {
			v.StopInteractiveTool()
			return
		}
		t.layer, t.grid, t.cells = layer, cfg, cells
		t.clearGhost()
	}
	if t.pending != nil {
		t.finishFill()
	}
	if !v.ToolStrokeActive() && t.gesture != nil {
		t.gesture = nil
		t.clearGhost()
	}
	c := &t.w.tileUI.overlay
	c.Begin(t.w.Host, v, v.ViewportSize())
	defer c.End()
	collider := data_binding_renderer.TileCollider(t.e)
	if collider != nil {
		stats := collider.Stats()
		for _, loop := range collider.Outlines() {
			t.worldOutline(v, loop.Points, loop.Closed, matrix.Color{.33, 1, .48, 1})
		}
		c.Label(matrix.Vec2{12, 104}.Scale(t.w.Host.Window.UIScale()), fmt.Sprintf("Collision   %d outlines   %d edges   %d holes", stats.Contours, stats.Edges, stats.Holes), matrix.ColorWhite())
	}
	if t.state.mask != nil && len(t.state.mask) <= 512 {
		for _, p := range tilemap.Sorted(t.state.mask) {
			t.outline(v, p, p, matrix.Color{1, .78, .13, 1})
		}
	} else if t.state.selected {
		t.outline(v, t.state.from, t.state.to, matrix.Color{1, .78, .13, 1})
	}
	at, ok := t.cursor(v)
	if !ok {
		t.clearGhost()
		return
	}
	msg := fmt.Sprintf("(%d, %d)", at.X, at.Y)
	if cell, found := t.cells[at]; found {
		tile, _ := t.doc.Tile(cell.Tile)
		msg += fmt.Sprintf("   %s   %d°", tile.Name, cell.Rotation)
		if collider != nil {
			if tile.Collision != "" {
				msg += "   Shape " + tile.Collision
			} else {
				msg += "   No collision"
			}
		}
		if cell.FlipX {
			msg += "   Flip X"
		}
		if cell.FlipY {
			msg += "   Flip Y"
		}
	}
	c.Label(matrix.Vec2{12, 12}.Scale(t.w.Host.Window.UIScale()), msg, matrix.ColorWhite())
	from := at
	color := matrix.Color{.2, .9, 1, 1}
	tool := t.state.brush.Tool
	if t.gesture != nil && (tool == "select" || tool == "rectangle" || tool == "clear" || tool == "ellipse" || tool == "pattern" || tool == "scatter") {
		from = t.gesture.edit.From
	}
	if tool == "erase" {
		color = matrix.Color{1, .25, .26, 1}
	}
	t.outline(v, from, at, color)
	t.paintChunks(v, at)
	if tool == "pick" || tool == "select" || tool == "erase" || tool == "clear" || tool == "connected" || tool == "convert" || tool == "entity" && t.state.brush.Template != "" {
		return
	}
	if collider != nil && collider.Stats().CollisionOnly {
		t.clearGhost()
		for _, cell := range t.previewCells(at) {
			shape, err := t.grid.TileOutline(t.doc, cell)
			if err != nil || len(shape.Points) == 0 {
				msg := "Choose a tile with a collision shape"
				if err != nil {
					msg = err.Error()
				}
				c.Label(matrix.Vec2{12, 134}.Scale(t.w.Host.Window.UIScale()), msg, matrix.ColorWhite())
				break
			}
			t.worldOutline(v, shape.Points, shape.Closed, color)
		}
		return
	}
	if t.ghost.ShaderData != nil && t.ghostCell == at {
		return
	}
	t.clearGhost()
	ghost := t.previewCells(at)
	if len(ghost) == 0 {
		return
	}
	// Draw the translucent stamp above opaque cells already on this layer.
	if layer.Order < 1<<31-1 {
		layer.Order++
	}
	if draw, err := cfg.Preview(t.w.Host, &t.e.Entity, layer, t.doc, ghost, matrix.Color{1, 1, 1, .65}); err == nil {
		t.ghost, t.ghostCell = draw, at
		t.w.Host.Drawings.AddDrawing(draw)
	}
}

// Use the same path interpolation and transforms as release. Large strokes
// still preview the moving tip without allocating the full map per frame.
func (t *tilePainter) previewCells(at tilemap.Coord) tilemap.Cells {
	const maxPreview = 4096
	preview := t.state.begin(at)
	if preview.Tool == "terrain" || preview.Tool == "terrainErase" {
		if t.gesture != nil {
			preview = t.gesture.edit
			extendTilePath(&preview, at)
		}
		return t.terrainGhost(preview)
	}
	if t.gesture != nil && (preview.Tool == "brush" || preview.Tool == "rectangle" || preview.Tool == "ellipse" || preview.Tool == "line" || preview.Tool == "pattern" || preview.Tool == "scatter") {
		drag := t.gesture.edit
		extendTilePath(&drag, at)
		if previewFits(drag, maxPreview) {
			cells := tilemap.Cells{}
			if _, err := authoring.PaintTiles(cells, t.doc, drag); err == nil {
				return cells
			}
		}
	}
	if preview.Tool == "move" || preview.Tool == "duplicate" {
		stamp, err := authoring.CopyTileSelection(t.cells, preview.From, preview.To, preview.Mask)
		if err != nil {
			return nil
		}
		preview.Stamp = stamp
	}
	stamp, err := authoring.TileStamp(preview, at)
	if err != nil {
		return nil
	}
	ghost := make(tilemap.Cells, len(stamp))
	for _, cell := range stamp {
		ghost[cell.Coord()] = cell
	}
	return ghost
}

func previewFits(b authoring.TileEdit, limit int) bool {
	distance := func(a, b int) int { return max(a, b) - min(a, b) }
	if b.Tool == "rectangle" || b.Tool == "line" || b.Tool == "ellipse" || b.Tool == "pattern" || b.Tool == "scatter" {
		return distance(b.From.Y, b.To.Y)+1 <= limit/(distance(b.From.X, b.To.X)+1)
	}
	n := 1
	for i := 1; i < len(b.Path); i++ {
		a, p := b.Path[i-1], b.Path[i]
		n += max(distance(a.X, p.X), distance(a.Y, p.Y))
		if n > limit {
			return false
		}
	}
	return len(b.Stamp) <= limit/n
}

func (t *tilePainter) outline(v *editor_stage_view.StageView, a, b tilemap.Coord, color matrix.Color) {
	t.worldOutline(v, t.grid.Outline(a, b), true, color)
}

func (t *tilePainter) worldOutline(v *editor_stage_view.StageView, corners []matrix.Vec2, closed bool, color matrix.Color) {
	points := make([]matrix.Vec2, len(corners))
	camera := v.Camera().Camera()
	world := t.e.Transform.WorldMatrix()
	size := v.ViewportSize()
	projection := camera.Projection()
	for i, corner := range corners {
		p, ok := matrix.Mat4ToScreenSpace(world.TransformPoint(matrix.Vec3{corner[0], corner[1], 0}), camera.View(), projection, matrix.Vec4{0, 0, size[0], size[1]})
		if !ok {
			return
		}
		if projection[matrix.Mat4x1y1] < 0 {
			p[1] = size[1] - p[1]
		}
		points[i] = p.AsVec2()
	}
	for i, p := range points {
		if !closed && i+1 == len(points) {
			break
		}
		q := points[(i+1)%len(points)]
		if max(p[0], q[0]) < 0 || min(p[0], q[0]) > size[0] || max(p[1], q[1]) < 0 || min(p[1], q[1]) > size[1] {
			continue
		}
		t.w.tileUI.overlay.Line(p, q, t.w.Host.Window.ScalePixels(2), color)
	}
}
