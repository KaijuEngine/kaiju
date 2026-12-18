package stage_workspace

import (
	"fmt"
	"weak"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/systems/tilemap"
)

// Import only the new children. Replacing the layer binding during conversion
// would invalidate earlier stroke mementos that still refer to it.
func (t *tilePainter) placeEntities(edit authoring.TileEdit) error {
	w := t.w
	m, p := w.stageView.Manager(), w.ed.Project()
	doc := authoring.Document{Files: p.FileSystem(), Cache: p.CacheDatabase(), Stage: m.Snapshot()}
	created, changes, err := doc.TileEntities(t.e.StageData.Description.Id, edit, true)
	if err != nil {
		return err
	}
	history := w.ed.History()
	history.BeginTransaction()
	first := len(m.List())
	if err = m.ImportChildren(p, t.e, created); err != nil {
		history.RollbackTransaction()
		return err
	}
	if len(changes) > 0 {
		h := &tileHistory{host: w.Host, e: t.e, binding: t.binding, changes: changes}
		applyTileHistory(t.cells, changes, true)
		raw, err := h.store(t.cells)
		if err != nil {
			applyTileHistory(t.cells, changes, false)
			history.RollbackTransaction()
			return err
		}
		t.layer.Cells = raw
		history.Add(h)
	}
	// ImportChildren appends the entire subtree. As with Stage loading,
	// attach its previews only after all references can resolve.
	for _, e := range m.List()[first:] {
		for _, binding := range e.DataBindings() {
			data_binding_renderer.Attached(binding, weak.Make(w.Host), m, e)
		}
	}
	history.CommitTransaction()
	t.clearGhost()
	t.status(fmt.Sprintf("Placed %d editable entities", len(created)))
	return nil
}

func (t *tilePainter) terrainGhost(edit authoring.TileEdit) tilemap.Cells {
	if len(edit.Path) > 4096 {
		return nil
	}
	pending, issues, err := authoring.TerrainStroke(t.cells, t.doc, edit, t.grid)
	if err != nil {
		t.status(err.Error())
		return nil
	}
	if len(issues) > 0 {
		t.status(issues[0].Message)
		return nil
	}
	t.status("")
	for p, c := range pending {
		if c.Tile == "" {
			delete(pending, p)
		}
	}
	return pending
}
