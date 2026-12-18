//go:build debug && editor

package stage_workspace

import (
	"kaijuengine.com/engine/systems/tilemap"
	"kaijuengine.com/engine/ui/markup/document"
)

// TilePaintElement exposes ordinary controls to the native integration harness.
func (w *StageWorkspace) TilePaintElement(id string) *document.Element {
	if e, ok := w.detailsDoc.GetElementById(id); ok {
		return e
	}
	return w.contentUI.element(id)
}

// Run the same released-gesture path for a rectangle larger than a screen.
func (w *StageWorkspace) BeginTileRegion(from, to tilemap.Coord) bool {
	t := w.tileUI.active
	if t == nil || t.pending != nil || t.state.brush.Tool != "rectangle" {
		return false
	}
	edit := t.state.begin(from)
	extendTilePath(&edit, to)
	if !largeFill(edit, len(t.cells)) {
		return false
	}
	t.startFill(edit)
	return true
}

func (w *StageWorkspace) TileRegionPending() bool {
	t := w.tileUI.active
	return t != nil && t.pending != nil
}
