package sprite_workspace

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
)

func (w *Workspace) selectRegion(e *document.Element) {
	idx, err := strconv.Atoi(e.Attribute("data-index"))
	if err == nil {
		w.selectIndex(idx)
	}
}
func (w *Workspace) selectIndex(index int) {
	if index < 0 || index >= len(w.doc.Regions) || w.preview != nil {
		return
	}
	w.index = index
	if w.rigMode() {
		w.stopRigEdit()
		w.rig.layer = 0
		w.view.fit(w.canvasSize())
	}
	w.refreshRegion()
	w.refreshModes()
	if len(w.doc.Regions) <= pageSize {
		w.el("entries").UIPanel.ScrollToChild(w.el("entries").Children[1+w.index].UI)
	}
}

func (w *Workspace) editField(e *document.Element) {
	if w.model == nil {
		return
	}
	if w.preview != nil {
		w.refresh()
		w.status("Apply or cancel the slice preview before editing.")
		return
	}
	d := w.model.Document()
	err := changeField(&d, w.index, e.Attribute("id"), w.input(e.Attribute("id")))
	if err == nil {
		err = w.model.Edit(d)
	}
	w.refresh()
	w.report(err)
}

func changeField(d *visual2d.SpriteDocument, index int, field, text string) error {
	r := &d.Regions[index]
	switch field {
	case "name":
		r.Name = text
	case "pivotX", "pivotY", "ppu":
		n, err := strconv.ParseFloat(text, 32)
		if err != nil {
			return errors.New("Enter a number.")
		}
		switch field {
		case "pivotX":
			r.Pivot[0] = matrix.Float(n)
		case "pivotY":
			r.Pivot[1] = matrix.Float(n)
		case "ppu":
			d.PixelsPerUnit = matrix.Float(n)
		}
	default:
		i := slices.Index([]string{"x", "y", "width", "height"}, field)
		n, err := strconv.ParseInt(text, 10, 32)
		if i < 0 || err != nil {
			return errors.New("Enter a pixel coordinate or size.")
		}
		if i >= 2 && r.Source[i] != int32(n) {
			// Resizing changes the visible extent. Keep any authored whitespace
			// on both sides of the region and leave the pivot in logical pixels.
			logical := int64(r.Size[i-2]) - int64(r.Source[i]) + n
			if logical <= 0 || logical > 1<<31-1 {
				return errors.New("Invalid pixel extent.")
			}
			r.Size[i-2] = int32(logical)
		}
		r.Source[i] = int32(n)
	}
	return nil
}

func (w *Workspace) command(e *document.Element) {
	id := e.Attribute("id")
	switch id {
	case "importArt", "layers", "animate", "tileset":
		if w.preview != nil {
			w.status("Apply or cancel the slice preview first.")
			return
		}
		mode := "artwork"
		if id != "importArt" {
			mode = id
		}
		if w.mode == mode {
			mode = ""
		}
		w.changeMode(mode)
		return
	case "artworkPreview", "artworkApply", "artworkCancel", "artworkPrev", "artworkNext":
		w.artworkCommand(id)
		return
	case "open":
		w.pick("Sprite")
		return
	case "new":
		w.pick("Texture")
		return
	}
	if w.model == nil {
		return
	}
	switch id {
	case "fit":
		w.view.fit(w.canvasSize())
		return
	case "one":
		w.view.zoomAt(w.view.area.Scale(.5), 1)
		return
	case "in", "out":
		factor := matrix.Float(2)
		if id == "out" {
			factor = .5
		}
		w.view.zoomAt(w.view.area.Scale(.5), w.view.scale*factor)
		return
	case "grid":
		w.view.grid = !w.view.grid
		w.active("grid", w.view.grid)
		w.view.dirty = true
		return
	case "save":
		w.report(w.Save())
		return
	case "undo":
		w.Undo()
		return
	case "redo":
		w.Redo()
		return
	case "reload":
		w.revert()
		return
	case "cancel":
		w.cancelPreview()
		return
	case "apply":
		if w.preview == nil {
			return
		}
		n := len(w.doc.Regions)
		if err := w.model.Apply(w.preview); err != nil {
			w.report(err)
			return
		}
		w.index = 0
		if w.view.draw {
			w.index = n
		}
		w.cancelPreview()
		w.status("Slice applied. Save to publish the new regions.")
		return
	}
	if w.preview != nil {
		w.status("Apply or cancel the current preview first.")
		return
	}
	switch id {
	case "regionNumber":
		n, err := strconv.Atoi(w.input("regionNumber"))
		if err != nil || n < 1 || n > len(w.doc.Regions) {
			w.status(fmt.Sprintf("Enter a region number from 1 to %d.", len(w.doc.Regions)))
			return
		}
		w.selectIndex(n - 1)
	case "prev":
		w.selectIndex((w.page - 1) * pageSize)
	case "next":
		w.selectIndex((w.page + 1) * pageSize)
	case "rect":
		w.view.draw = !w.view.draw
		w.active("rect", w.view.draw)
		if w.view.draw {
			w.status("Drag a rectangle to append a region. Escape cancels.")
		} else {
			w.status("Select a region or drag the pivot.")
		}
	case "single", "sheet", "alpha":
		if id == "sheet" {
			id = "grid"
		}
		w.report(w.beginSlice(authoring.SliceOptions{Mode: id}))
	case "rename":
		w.report(w.model.Rename(w.input("prefix"), 1))
		w.refresh()
	case "duplicate":
		if _, err := w.model.Duplicate(w.doc.Regions[w.index].ID); err != nil {
			w.report(err)
			return
		}
		w.index = len(w.doc.Regions)
		w.refresh()
	case "remove":
		d := w.model.Document()
		d.Regions = slices.Delete(d.Regions, w.index, w.index+1)
		w.report(w.model.Edit(d))
		w.refresh()
	case "centerPivot", "bottomPivot":
		d := w.model.Document()
		r := &d.Regions[w.index]
		r.Pivot = matrix.Vec2FromArray(r.Size).Scale(.5)
		if id == "bottomPivot" {
			r.Pivot[1] = matrix.Float(r.Size[1])
		}
		w.report(w.model.Edit(d))
		w.refresh()
	}
}

func (w *Workspace) cancelPreview() {
	w.preview = nil
	w.view.drag = ""
	w.view.draw = false
	w.refresh()
	w.status("Select a region or drag the pivot.")
}

func (w *Workspace) beginSlice(o authoring.SliceOptions) error {
	if o.Mode == "grid" {
		for _, field := range []struct {
			name string
			pair *matrix.Vec2i
		}{
			{"cell", &o.Cell}, {"margin", &o.Margin}, {"offset", &o.Offset}, {"spacing", &o.Spacing},
		} {
			for i, axis := range []string{"X", "Y"} {
				v, err := strconv.ParseInt(w.input(field.name+axis), 10, 32)
				if err != nil {
					return fmt.Errorf("invalid %s %s", field.name, axis)
				}
				field.pair[i] = int32(v)
			}
		}
	}
	n, err := strconv.ParseUint(w.input("threshold"), 10, 8)
	if err != nil {
		return errors.New("Alpha limit must be between 0 and 255.")
	}
	o.Threshold = uint8(n)
	o.Trim = w.el("trim").UI.ToCheckbox().IsChecked()
	p, err := w.model.Preview(o)
	if err != nil {
		return err
	}
	w.preview = p
	w.view.draw = o.Mode == "rect"
	w.view.dirty = true
	w.el("review").UI.Show()
	w.el("apply").UI.SetDisabled(len(p.Conflicts) != 0)
	for _, t := range p.TileChanges {
		if t.Removed {
			w.el("apply").UI.SetDisabled(true)
			w.status(fmt.Sprintf("Tile %q would lose its region. Cancel and reassign the tile before slicing.", t.Name))
			return nil
		}
	}
	if len(p.Conflicts) > 0 {
		w.status(fmt.Sprintf("%d ambiguous matches. Cancel and edit the conflicting regions first.", len(p.Conflicts)))
	} else if len(p.TileChanges) > 0 {
		w.status(fmt.Sprintf("Preview · %d regions · %d tile sources changed · %d old IDs removed.", len(p.Regions), len(p.TileChanges), len(p.Removed)))
	} else {
		w.status(fmt.Sprintf("Preview · %d regions · %d old IDs removed. Apply or cancel.", len(p.Regions), len(p.Removed)))
	}
	return nil
}
