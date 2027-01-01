package mesh_terrain_workspace

import (
	"fmt"
	"reflect"
	"strconv"

	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

// The editor and terrain.inspector use one-based row-major sample numbers.
// A closed panel or a tool with no image has no selected sample.
func (w *Workspace) rasterSelection() int {
	r := w.op.Raster
	if !w.rasterOpen || r == nil {
		return 0
	}
	return min(max(1, w.rasterSample), len(r.Values))
}

func (w *Workspace) selectRaster(sample int) {
	w.rasterSample = sample
	w.rasterOpen = sample > 0
	if w.opened {
		w.showRaster()
	}
}

func (w *Workspace) showRaster() {
	r := w.op.Raster
	if w.el("rasterPanel").HasClass("hidden") {
		w.rasterOpen, w.rasterSample = false, 0
		return
	}
	caption, action := w.messages().Label("editor.terrain.input.image", "Load image"), w.messages().Label("editor.terrain.input.raster", "New raster")
	if r != nil {
		caption = fmt.Sprintf("%d × %d", r.Width, r.Height)
		action = w.messages().Label("editor.terrain.input.edit", "Edit pixels")
	}
	if w.rasterOpen {
		action = w.messages().Label("editor.terrain.input.close", "Close pixel editor")
	}
	w.label("raster", caption)
	w.label("rasterToggle", action)
	w.show("rasterBlank", w.rasterOpen && r == nil, "group")
	w.show("rasterEditor", w.rasterOpen && r != nil, "group")
	w.rasterSample = w.rasterSelection()
	if w.rasterSample == 0 {
		return
	}
	i := w.rasterSample - 1
	w.el("rasterIndex").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(i + 1))
	w.el("rasterX").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(1 + i%r.Width))
	w.el("rasterY").UI.ToInput().SetTextWithoutEvent(strconv.Itoa(1 + i/r.Width))
	w.el("rasterSample").UI.ToInput().SetTextWithoutEvent(fieldText(reflect.ValueOf(r.Values[i])))
	w.el("rasterColor").UI.ToInput().SetTextWithoutEvent(fieldText(reflect.ValueOf(r.Pixel(i))))
}

func (w *Workspace) rasterValue(action string) {
	if action == "toggle" {
		w.rasterOpen = !w.rasterOpen
		w.showRaster()
		return
	}
	if !w.rasterOpen || w.proposal != nil {
		return
	}
	number := func(id string) int {
		n, err := strconv.Atoi(w.el(id).UI.ToInput().Text())
		if err != nil {
			return 0
		}
		return n
	}
	r := w.op.Raster
	if r == nil {
		if action != "create" {
			return
		}
		blank, err := terrain.NewRaster(number("rasterWidth"), number("rasterHeight"))
		if err != nil {
			w.status(w.inputDiagnostic(err))
			return
		}
		op := w.op
		op.Raster = blank
		if err := w.installToolInput(op); err != nil {
			w.status(w.inputDiagnostic(err))
		}
		return
	}
	i := w.rasterSelection() - 1
	if w.navigate("raster", action, &i, len(r.Values)) {
		w.selectRaster(i + 1)
		return
	}
	switch action {
	case "xy":
		x, y := number("rasterX"), number("rasterY")
		if x < 1 || x > r.Width || y < 1 || y > r.Height {
			w.status(w.messages().FormatLabel("editor.terrain.input.bounds", "Enter X from 1 to {width} and Y from 1 to {height}.", localization.Args{"width": r.Width, "height": r.Height}))
			w.showRaster()
			return
		}
		w.selectRaster((y-1)*r.Width + x)
	case "edit", "color":
		edit := terrain.InputEdit{Kind: "sample", Index: i + 1}
		var err error
		if action == "color" {
			edit.Color = new(matrix.Color)
			err = setValue(reflect.ValueOf(edit.Color).Elem(), w.el("rasterColor").UI.ToInput().Text())
			if err == nil && *edit.Color == r.Pixel(i) {
				return
			}
		} else {
			edit.Value = new(matrix.Float)
			err = setValue(reflect.ValueOf(edit.Value).Elem(), w.el("rasterSample").UI.ToInput().Text())
			if err == nil && *edit.Value == r.Values[i] {
				return
			}
		}
		if err != nil {
			w.status(w.inputDiagnostic(err))
			w.showRaster()
			return
		}
		op, err := terrain.EditOperationInputs(w.op, []terrain.InputEdit{edit})
		if err == nil {
			err = w.installToolInput(op)
		}
		if err != nil {
			w.status(w.inputDiagnostic(err))
			w.showRaster()
			return
		}
		w.status(w.messages().Label("editor.terrain.editedTheRasterDraftApplyOrUpdate", "Edited the raster draft. Apply or update the operation to keep the change."))
	}
}
