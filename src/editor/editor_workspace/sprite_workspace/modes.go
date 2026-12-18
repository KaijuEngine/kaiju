package sprite_workspace

import "kaijuengine.com/matrix"

func (w *Workspace) resetModes() {
	w.mode = ""
	w.stack = layerEditor{}
	w.animation = clipEditor{}
	w.borders = borderEditor{}
	w.artwork = nil
	for _, field := range []string{"artworkSource", "artworkPath"} {
		w.field(field, "")
	}
	w.text("artworkChanges", " ")
}

func (w *Workspace) canvasSize() matrix.Vec2i {
	switch w.mode {
	case "animate":
		return w.clipSize()
	case "borders":
		return w.doc.Regions[w.index].Size
	case "layers":
		return w.doc.Regions[0].Size
	}
	return w.model.Size()
}

func (w *Workspace) changeMode(mode string) {
	w.animation.playing = false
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
	case "animate":
		w.status("Drag a region to the canvas to append or onto a frame to insert. Use + Frame to add the selection.")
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
	for _, id := range []string{"borders", "layers", "animate"} {
		w.el(id).UI.SetDisabled(!ready || w.preview != nil)
		w.el(id).UI.SetVisibility(w.mode == "" || w.mode == id)
		w.active(id, w.mode == id)
	}
	w.active("importArt", w.mode == "artwork")
	w.el("layerFields").UI.SetVisibility(w.mode == "layers")
	w.el("preview").UI.SetVisibility(ready && w.mode != "layers")
	w.el("borderFields").UI.SetVisibility(w.mode == "borders")
	w.el("artworkFields").UI.SetVisibility(w.mode == "artwork")
	animated := ready && w.mode == "animate"
	w.el("clipFields").UI.SetVisibility(animated)
	w.el("clipStrip").UI.SetVisibility(animated)
	if animated != w.el("canvas").HasClass("animating") {
		if animated {
			w.Doc.SetElementClasses(w.el("canvas"), "animating")
		} else {
			w.Doc.SetElementClasses(w.el("canvas"))
		}
	}
	if ready {
		switch w.mode {
		case "animate":
			w.refreshClip()
		case "layers":
			w.refreshLayers()
		case "borders":
			w.refreshBorders()
		}
	}
}
