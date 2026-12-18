package stage_workspace

import (
	"maps"
	"slices"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/systems/visual2d"
	grid "kaijuengine.com/engine_entity_data/engine_entity_data_tilemap"
)

// A full row of identical transitions only needs one before/after pose.
// Preserve sparse changes individually when runs would cost more.
type tileRun struct {
	first authoring.TileChange
	last  int
}

func (h *tileHistory) record(changes []authoring.TileChange) {
	h.changes = changes
	if len(changes) < 64 {
		return
	}
	var runs []tileRun
	for _, change := range changes {
		x := change.Before.X
		if len(runs) > 0 {
			r := &runs[len(runs)-1]
			if x == r.last+1 {
				next := r.first
				next.Before.X, next.After.X = x, x
				if next == change {
					r.last = x
					continue
				}
			}
		}
		runs = append(runs, tileRun{change, x})
		if len(runs) > len(changes)/2 {
			return
		}
	}
	h.runs = make([]tileRun, len(runs))
	copy(h.runs, runs)
	h.changes = nil
}
func (h *tileHistory) replay(cells tilemap.Cells, redo bool) {
	applyTileHistory(cells, h.changes, redo)
	for _, r := range h.runs {
		c := r.first.Before
		if redo {
			c = r.first.After
		}
		for ; c.X <= r.last; c.X++ {
			if c.Tile == "" {
				delete(cells, c.Coord())
			} else {
				cells[c.Coord()] = c
			}
		}
	}
}

type fillResult struct {
	raw     string
	cells   tilemap.Cells
	history *tileHistory
	commit  func() error
	err     error
}

func largeFill(e authoring.TileEdit, n int) bool {
	switch e.Tool {
	case "clear", "rectangle", "fill", "replace", "pattern", "scatter", "ellipse":
		w := int64(max(e.To.X, e.From.X)-min(e.To.X, e.From.X)) + 1
		h := int64(max(e.To.Y, e.From.Y)-min(e.To.Y, e.From.Y)) + 1
		return n > 16384 || w*h > 4096
	}
	return false
}

func buildFill(before tilemap.Cells, doc visual2d.SpriteDocument, g grid.GridEntityData, e authoring.TileEdit, build grid.ReplacementBuilder) (result fillResult) {
	cells := maps.Clone(before)
	changes, err := authoring.PaintGrid(cells, doc, e, g)
	if err != nil || len(changes) == 0 {
		result.err = err
		return
	}
	result.cells = cells
	result.history = &tileHistory{}
	result.history.record(changes)
	if result.raw, result.err = cells.Encode(); result.err == nil && build != nil {
		result.commit, result.err = build(cells)
	}
	return
}

func (t *tilePainter) startFill(edit authoring.TileEdit) {
	// The active painter blocks new writes. Undo, renderer reload or a layer
	// edit replaces the map and discards the pending channel on the host.
	job := make(chan fillResult, 1)
	t.pending = job
	before, doc, g := t.cells, t.doc, t.grid
	edit.Path = slices.Clone(edit.Path)
	edit.Stamp = slices.Clone(edit.Stamp)
	edit.Mask = maps.Clone(edit.Mask)
	build := data_binding_renderer.TileReplacementBuilder(t.binding, t.e)
	t.status("Preparing fill. Escape cancels.")
	go func() { job <- buildFill(before, doc, g, edit, build) }()
}

func (t *tilePainter) finishFill() {
	select {
	case r := <-t.pending:
		t.pending = nil
		if r.err != nil {
			t.status(r.err.Error())
			return
		}
		if r.history == nil {
			t.status("No cells changed")
			return
		}
		history := t.w.ed.History()
		if history.IsInTransaction() || history.AreAdditionsLocked() {
			t.status("History busy. Fill cancelled.")
			return
		}
		h := r.history
		h.host, h.e, h.binding = t.w.Host, t.e, t.binding
		if _, err := h.storeEncoded(r.cells, r.raw, r.commit); err != nil {
			t.status(err.Error())
			return
		}
		t.cells, t.layer.Cells = r.cells, r.raw
		history.Add(h)
		t.status("")
	default:
	}
}
