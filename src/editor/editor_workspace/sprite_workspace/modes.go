package sprite_workspace

import "kaijuengine.com/matrix"

func (w *Workspace) resetModes() {
	w.mode = ""
	w.stack = layerEditor{}
	w.borders = borderEditor{}
	w.artwork = nil
	for _, field := range []string{"artworkSource", "artworkPath"} {
		w.field(field, "")
	}
	w.text("artworkChanges", " ")
}

func (w *Workspace) canvasSize() matrix.Vec2i {
	switch w.mode {
	case "borders":
		return w.doc.Regions[w.index].Size
	case "layers":
		return w.doc.Regions[0].Size
	}
	return w.model.Size()
}

func (w *Workspace) changeMode(mode string) {
	w.view.draw = false
	w.view.drag = ""
	w.mode = mode
	if mode != "artwork" {
		w.artwork = nil
	}
	if w.model != nil {
		w.view.fit(w.canvasSize())
	}
	w.refresh()
	switch mode {
	case "layers":
		w.status("Choose a region or image. Visible changes only the current variation. Offset and pivot use source pixels.")
	case "artwork":
		w.status("Preview a project-relative source or comma-separated Content images before applying.")
	case "":
		w.status("Wheel to zoom, middle drag to pan. Drag the cross to move a pivot.")
	}
}

func (w *Workspace) refreshModes() {
	ready := w.model != nil
	for _, id := range []string{"edit", "slice", "rect", "grid"} {
		w.el(id).UI.SetVisibility(ready && w.mode == "")
	}
	for _, id := range []string{"borders", "layers"} {
		w.el(id).UI.SetDisabled(!ready || w.preview != nil)
		w.el(id).UI.SetVisibility(w.mode == "" || w.mode == id)
		w.active(id, w.mode == id)
	}
	w.active("importArt", w.mode == "artwork")
	w.el("layerFields").UI.SetVisibility(w.mode == "layers")
	w.el("preview").UI.SetVisibility(ready && w.mode != "layers")
	w.el("borderFields").UI.SetVisibility(w.mode == "borders")
	w.el("artworkFields").UI.SetVisibility(w.mode == "artwork")
	if ready {
		switch w.mode {
		case "layers":
			w.refreshLayers()
		case "borders":
			w.refreshBorders()
		}
	}
}
