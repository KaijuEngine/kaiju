// Package sprite_workspace edits source regions without modifying their texture.
package sprite_workspace

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"path"
	"slices"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_workspace"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/editor/editor_workspace_registry"
	"kaijuengine.com/editor/project"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine/systems/visual2d"
	"kaijuengine.com/engine/ui/markup/document"
)

const ID = "sprite"
const pageSize = 64

func init() { editor_workspace_registry.Register(&Workspace{}) }

type Workspace struct {
	common_workspace.CommonWorkspace
	ed          editor_workspace.WorkspaceEditorInterface
	model       *authoring.SpriteEditor
	doc         visual2d.SpriteDocument
	index, page int
	regions     *common_workspace.Collection
	preview     *authoring.SlicePreview
	source      *image.NRGBA
	view        canvas
	mode        string
	borders     borderEditor
	artwork     *authoring.ArtworkPreview
	artRequest  authoring.ArtworkRequest
	artJob      <-chan artworkResult
	artPage     int
	stack       layerEditor
	animation   clipEditor
	tiles       tileEditor
	rig         rigEditor
}

func (*Workspace) ID() string                         { return ID }
func (*Workspace) IsRequired() bool                   { return false }
func (*Workspace) DisplayName() string                { return "Sprite" }
func (*Workspace) Hotkeys() []common_workspace.HotKey { return nil }

func (w *Workspace) Initialize(ed editor_workspace.WorkspaceEditorInterface) error {
	w.ed = ed
	err := w.InitializeWithUI(ed.Host(), "editor/ui/workspace/sprite_workspace.go.html", nil, map[string]func(*document.Element){
		"command": w.command, "editField": w.editField, "selectRegion": w.selectRegion,
		"borderAction": w.borderAction, "layerAction": w.layerAction,
		"clipAction": w.clipAction, "clipDrag": w.clipDrag, "clipDrop": w.clipDrop,
		"tileAction":      w.tileAction,
		"rigAction":       w.rigAction,
		"terrainAction":   w.terrainAction,
		"tileShapeAction": w.tileShapeAction,
	})
	if err != nil {
		return err
	}
	w.el("regionRow").UI.Hide()
	w.initRigFields()
	for id, value := range map[string]string{"cellX": "32", "cellY": "32", "marginX": "0", "marginY": "0", "offsetX": "0", "offsetY": "0", "spacingX": "0", "spacingY": "0", "threshold": "0", "prefix": "Region"} {
		w.field(id, value)
	}
	w.refresh()
	return nil
}
func (w *Workspace) Open()     { w.CommonOpen(); w.view.dirty = true }
func (w *Workspace) Close()    { w.rig.stroke = nil; w.view.drag = ""; w.CommonClose() }
func (w *Workspace) Blur()     { w.rig.stroke = nil; w.view.drag = ""; w.CommonWorkspace.Blur() }
func (w *Workspace) Shutdown() { w.CommonShutdown(); *w = Workspace{} }

func (w *Workspace) el(id string) *document.Element {
	e, ok := w.Doc.GetElementById(id)
	if !ok {
		panic("Sprite Studio missing " + id)
	}
	return e
}
func (w *Workspace) text(id, s string) { w.el(id).InnerLabel().SetText(s) }
func (w *Workspace) status(s string)   { w.text("status", s) }
func (w *Workspace) report(err error) {
	if err != nil {
		w.status(err.Error())
	}
}
func (w *Workspace) input(id string) string { return strings.TrimSpace(w.el(id).UI.ToInput().Text()) }
func (w *Workspace) field(id string, v any) { w.el(id).UI.ToInput().SetTextWithoutEvent(fmt.Sprint(v)) }
func (w *Workspace) active(id string, on bool) {
	if on {
		w.Doc.SetElementClasses(w.el(id), "active")
	} else {
		w.Doc.SetElementClasses(w.el(id))
	}
}

func (w *Workspace) HasUnsavedChanges() bool {
	return w.model != nil && (w.model.Dirty() || w.preview != nil)
}
func (w *Workspace) EditingSprite(id string) bool {
	return w.HasUnsavedChanges() && (id == w.doc.ContentID || id == w.model.Path())
}

func (w *Workspace) CheckContentGuidChange(c project.ContentGuidChange) error {
	if w.HasUnsavedChanges() && (slices.Contains(w.doc.TextureIDs(), c.From) || c.From == w.doc.ContentID) {
		return errors.New("finish edits in Sprite Studio before changing this ID")
	}
	return nil
}
func (w *Workspace) ContentGuidChanged(c project.ContentGuidChange) {
	if w.model == nil || (!slices.Contains(w.doc.TextureIDs(), c.From) && c.From != w.doc.ContentID) {
		return
	}
	id := w.doc.ContentID
	if c.From == id {
		id = c.To
	}
	w.report(w.load(id))
}

// Prepare the model before the previous workspace closes. Selecting another
// region of the same dirty document must not reload it from disk.
func (w *Workspace) PrepareRelatedAsset(cc db.CachedContent, region string) (func() error, error) {
	if w.HasUnsavedChanges() {
		if cc.Id() != w.doc.ContentID {
			return nil, errors.New("save or revert the current sprite first")
		}
		return w.prepare(w.model, region)
	}
	fs, cache := w.ed.ProjectFileSystem(), w.ed.Cache()
	var model *authoring.SpriteEditor
	var err error
	switch cc.Config.Type {
	case (db.Texture{}).TypeName():
		stem := strings.TrimSuffix(cc.Path, path.Ext(cc.Path))
		dest := stem + ".sprite"
		for n := 2; fs.FileExists(dest); n++ {
			dest = fmt.Sprintf("%s_%d.sprite", stem, n)
		}
		model, err = authoring.NewSprite(fs, cache, cc.Id(), dest)
	case (db.Sprite{}).TypeName():
		model, err = authoring.OpenSprite(fs, cache, cc.Id())
	default:
		return nil, errors.New("choose a sprite or source texture")
	}
	if err != nil {
		return nil, err
	}
	return w.prepare(model, region)
}

func (w *Workspace) prepare(model *authoring.SpriteEditor, region string) (func() error, error) {
	doc := model.Document()
	idx := 0
	tileIndex := -1
	if key, ok := strings.CutPrefix(region, "tile:"); ok {
		if model == w.model && w.preview != nil {
			return nil, errors.New("apply or cancel the current slice preview before editing tiles")
		}
		tileIndex = slices.IndexFunc(doc.Tiles, func(t visual2d.Tile) bool { return t.ID == key })
		if tileIndex < 0 {
			return nil, fmt.Errorf("missing tile %q in %s", key, model.Path())
		}
		region = doc.Tiles[tileIndex].Region
	}
	if region != "" {
		idx = slices.IndexFunc(doc.Regions, func(r visual2d.Region) bool { return r.ID == region })
		if idx < 0 {
			return nil, fmt.Errorf("missing region %q in %s", region, model.Path())
		}
	}
	return func() error {
		if model != w.model {
			w.resetModes()
			w.model = model
			w.preview = nil
			w.view = canvas{grid: true}
			src := model.Image()
			w.source = image.NewNRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
			draw.Draw(w.source, w.source.Bounds(), src, src.Bounds().Min, draw.Src)
			w.status("Wheel to zoom, middle drag to pan. Drag the cross to move a pivot.")
		}
		w.index = idx
		if tileIndex >= 0 {
			w.tiles = tileEditor{index: tileIndex}
			w.doc = doc
			w.changeMode("tileset")
		} else {
			if w.mode == "tileset" && region != "" {
				w.mode = ""
			}
			w.refresh()
		}
		return nil
	}, nil
}

func (w *Workspace) load(id string) error {
	model, err := authoring.OpenSprite(w.ed.ProjectFileSystem(), w.ed.Cache(), id)
	if err != nil {
		return err
	}
	install, err := w.prepare(model, "")
	if err != nil {
		return err
	}
	return install()
}
func (w *Workspace) pick(kind string) {
	if w.HasUnsavedChanges() {
		w.status("Save or revert the current sprite first.")
		return
	}
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.ed, kind, func(id string) {
		w.ed.FocusInterface()
		if id == "" {
			return
		}
		cc, err := w.ed.Cache().Read(id)
		if err == nil {
			var install func() error
			install, err = w.PrepareRelatedAsset(cc, "")
			if err == nil {
				err = install()
			}
		}
		w.report(err)
	}, w.ed.FocusInterface)
	if err != nil {
		w.ed.FocusInterface()
		w.report(err)
	}
}
func (w *Workspace) revert() {
	reload := func() {
		if _, err := w.ed.Cache().Read(w.doc.ContentID); err != nil {
			w.model = nil
			w.resetModes()
			w.source = nil
			w.preview = nil
			w.doc = visual2d.SpriteDocument{}
			w.refresh()
			w.status("Draft discarded.")
		} else {
			w.report(w.load(w.doc.ContentID))
		}
	}
	if !w.HasUnsavedChanges() {
		reload()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{Title: "Revert sprite?", Description: "Discard unsaved region changes and the pending slice preview.", ConfirmText: "Revert", CancelText: "Cancel", OnCancel: w.ed.FocusInterface, OnConfirm: func() { w.ed.FocusInterface(); reload() }})
	if err != nil {
		w.ed.FocusInterface()
		w.report(err)
	}
}

func (w *Workspace) Save() error {
	if w.model == nil {
		return errors.New("open a sprite first")
	}
	if w.preview != nil {
		return errors.New("apply or cancel the slice preview before saving")
	}
	_, lookup := w.ed.Cache().Read(w.doc.ContentID)
	if err := w.model.Save(); err != nil {
		w.report(err)
		return err
	}
	w.refresh()
	id := w.doc.ContentID
	if lookup != nil {
		w.ed.Events().OnContentAdded.Execute([]string{id})
	} else {
		w.ed.Events().OnContentRefreshed.Execute([]string{id})
	}
	w.ed.Events().OnContentChangesSaved.Execute(id)
	w.status("Saved " + w.model.Path())
	return nil
}
func (w *Workspace) Undo() {
	w.stopRigEdit()
	w.animation.playing = false
	if w.model != nil && w.model.Undo() {
		w.preview = nil
		w.refresh()
		w.status("Undo")
	}
}
func (w *Workspace) Redo() {
	w.stopRigEdit()
	w.animation.playing = false
	if w.model != nil && w.model.Redo() {
		w.preview = nil
		w.refresh()
		w.status("Redo")
	}
}

func (w *Workspace) refresh() {
	defer w.refreshModes()
	has := w.model != nil
	w.el("empty").UI.SetVisibility(!has)
	for _, id := range []string{"edit", "slice", "preview", "canvas"} {
		w.el(id).UI.SetVisibility(has)
	}
	for _, id := range []string{"undo", "redo", "reload", "fit", "one", "in", "out", "grid", "rect", "save"} {
		w.el(id).UI.SetDisabled(!has)
	}
	w.el("review").UI.SetVisibility(w.preview != nil)
	if !has {
		w.text("path", "Sprite Studio")
		w.text("coordinates", " ")
		w.list()
		return
	}
	w.doc = w.model.Document()
	name := w.model.Path()
	if w.model.Dirty() {
		name += " *"
	}
	w.text("path", name)
	size := w.model.Size()
	w.text("coordinates", fmt.Sprintf("%d × %d px", size[0], size[1]))
	w.index = max(0, min(w.index, len(w.doc.Regions)-1))
	w.refreshRegion()
}

func (w *Workspace) refreshRegion() {
	w.page = w.index / pageSize
	r := w.doc.Regions[w.index]
	w.field("name", r.Name)
	for i, id := range []string{"x", "y", "width", "height"} {
		w.field(id, r.Source[i])
	}
	w.field("pivotX", r.Pivot[0])
	w.field("pivotY", r.Pivot[1])
	w.field("ppu", w.doc.PixelsPerUnit)
	w.list()
	w.view.dirty = true
	w.active("grid", w.view.grid)
	w.active("rect", w.view.draw)
}
func (w *Workspace) list() {
	count := len(w.doc.Regions)
	w.text("count", fmt.Sprintf("Regions  ·  %d", count))
	w.el("paging").UI.SetVisibility(count > pageSize)
	w.el("virtualRegions").UI.SetVisibility(count > pageSize)
	w.el("entries").UI.SetVisibility(count <= pageSize)
	start := w.page * pageSize
	end := min(count, start+pageSize)
	w.el("prev").UI.SetDisabled(start == 0)
	w.el("next").UI.SetDisabled(end == count)
	if count > pageSize {
		w.field("regionNumber", w.index+1)
		if w.regions == nil {
			w.regions = common_workspace.NewCollection(&w.UiMan, w.el("virtualRegions").UI, false, func(i int) common_workspace.CollectionItem {
				return common_workspace.CollectionItem{Name: w.doc.Regions[i].Name, Selected: i == w.index}
			}, w.selectIndex, w.dragRegion)
		}
		w.regions.Reload(count)
		w.regions.Reveal(w.index)
		return
	}
	if w.regions != nil {
		w.regions.Reload(0)
	}
	list, template := w.el("entries"), w.el("regionRow")
	for len(list.Children)-1 < end-start {
		w.Doc.DuplicateElementWithoutApplyStyles(template)
	}
	for i, row := range list.Children[1:] {
		idx := i + start
		row.UI.SetVisibility(idx < end)
		if idx >= end {
			continue
		}
		row.SetAttribute("data-index", fmt.Sprint(idx))
		row.InnerLabel().SetText(w.doc.Regions[idx].Name)
		if idx == w.index {
			w.Doc.SetElementClassesWithoutApply(row, "entry", "active")
		} else {
			w.Doc.SetElementClassesWithoutApply(row, "entry")
		}
	}
	w.Doc.ApplySubtreeStyles(list)
}
