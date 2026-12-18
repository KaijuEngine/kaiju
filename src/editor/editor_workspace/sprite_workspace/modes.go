package sprite_workspace

import "kaijuengine.com/matrix"

func (w *Workspace) resetModes() {
	w.mode = ""
	w.stack = layerEditor{}
	w.rig = rigEditor{}
	w.animation = clipEditor{}
	w.tiles = tileEditor{}
	w.borders = borderEditor{}
	w.artwork = nil
	w.artJob = nil
	for _, field := range []string{"artworkSource", "artworkPath"} {
		w.field(field, "")
	}
	w.text("artworkChanges", " ")
}

func (w *Workspace) canvasSize() matrix.Vec2i {
	switch w.mode {
	case "animate":
		return w.clipSize()
	case "geometry", "rig":
		if w.rig.layer > 0 {
			return w.doc.Regions[0].Size
		}
		f := w.doc.Regions[w.index].Source
		return matrix.Vec2i{f[2], f[3]}
	case "tileset":
		return w.tileRegion().Size
	case "borders":
		return w.doc.Regions[w.index].Size
	case "layers":
		return w.doc.Regions[0].Size
	}
	return w.model.Size()
}

func (w *Workspace) changeMode(mode string) {
	w.animation.playing = false
	w.stopRigEdit()
	w.view.draw = false
	w.view.drag = ""
	w.mode = mode
	if mode != "artwork" {
		w.artwork = nil
		w.artJob = nil
	}
	if w.model != nil {
		w.view.fit(w.canvasSize())
	}
	w.refresh()
	switch mode {
	case "geometry":
		w.status("Choose a region or layer. Generate a grid, then drag vertices or edit triangles by number.")
	case "rig":
		w.status("Add bones and drag their endpoints. Use Weights to bind a mesh, then Motion or Poses for playback.")
	case "animate":
		w.status("Drag a region to the canvas to append or onto a frame to insert. Use + Frame to add the selection.")
	case "tileset":
		w.status("Choose a region and add a tile, or add all unused regions. Select a tile in the palette below.")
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
	for _, id := range []string{"borders", "layers", "animate", "tileset"} {
		w.el(id).UI.SetDisabled(!ready || w.preview != nil)
		w.el(id).UI.SetVisibility(w.mode == "" || w.mode == id)
		w.active(id, w.mode == id)
	}
	w.active("importArt", w.mode == "artwork")
	w.el("layerFields").UI.SetVisibility(w.mode == "layers")
	w.el("preview").UI.SetVisibility(ready && w.mode != "layers" && !w.rigMode())
	w.el("rigModes").UI.SetVisibility(ready && (w.mode == "" || w.rigMode()))
	w.el("rigFields").UI.SetVisibility(w.rigMode())
	for _, id := range []string{"geometry", "rig"} {
		w.el(id).UI.SetDisabled(w.preview != nil)
		w.active(id, w.mode == id)
	}
	w.el("rigDone").UI.SetVisibility(w.rigMode())
	w.el("borderFields").UI.SetVisibility(w.mode == "borders")
	w.el("artworkFields").UI.SetVisibility(w.mode == "artwork")
	if w.mode == "artwork" && w.artwork == nil {
		w.showArtworkPage(0)
	}
	animated := ready && w.mode == "animate"
	w.el("clipFields").UI.SetVisibility(animated)
	w.el("clipStrip").UI.SetVisibility(animated)
	tiled := ready && w.mode == "tileset"
	w.el("tileFields").UI.SetVisibility(tiled)
	w.el("tileStrip").UI.SetVisibility(tiled)
	if animated != w.el("canvas").HasClass("animating") || tiled != w.el("canvas").HasClass("tiling") {
		if tiled {
			w.Doc.SetElementClasses(w.el("canvas"), "tiling")
		} else if animated {
			w.Doc.SetElementClasses(w.el("canvas"), "animating")
		} else {
			w.Doc.SetElementClasses(w.el("canvas"))
		}
	}
	if ready {
		switch w.mode {
		case "animate":
			w.refreshClip()
		case "geometry", "rig":
			w.refreshRig()
		case "tileset":
			w.refreshTile()
		case "layers":
			w.refreshLayers()
		case "borders":
			w.refreshBorders()
		}
	}
}
