package mesh_terrain_workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/automation"
	"kaijuengine.com/editor/editor_overlay/confirm_prompt"
	"kaijuengine.com/editor/editor_overlay/content_selector"
	"kaijuengine.com/editor/editor_overlay/file_browser"
	"kaijuengine.com/editor/editor_workspace"
	terrain "kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	db "kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/localization"
	km "kaijuengine.com/rendering/loaders/kaiju_mesh"
)

func (w *Workspace) canSwitchDocument() bool {
	if w.preview != nil {
		w.status(w.messages().Label("editor.terrain.applyOrDiscardTheCurrentPreviewBefore", "Apply or discard the current preview before switching terrain."))
		return false
	}
	if w.terrainInteracting() {
		w.status(w.messages().Label("editor.terrain.finishTheCurrentTerrainInteractionBeforeSwitching", "Finish the current terrain interaction before switching terrain."))
		return false
	}
	return true
}

func (w *Workspace) confirmReplace(apply func()) {
	if !w.canSwitchDocument() {
		return
	}
	if !w.session.Dirty {
		apply()
		return
	}
	w.ed.BlurInterface()
	_, err := confirm_prompt.Show(w.Host, confirm_prompt.Config{
		Title:       w.messages().Label("editor.terrain.saveTerrainChanges", "Save terrain changes?"),
		Description: w.messages().FormatLabel("editor.terrain.saveChangesToNameBeforeSwitchingTerrain", "Save changes to {name} before switching terrain?", localization.Args{"name": w.session.Doc.Name}),
		ConfirmText: w.messages().Label("editor.terrain.save", "Save"),
		DiscardText: w.messages().Label("editor.terrain.discard", "Discard"),
		CancelText:  w.messages().Label("editor.terrain.cancel", "Cancel"),
		OnConfirm: func() {
			w.ed.FocusInterface()
			if w.Save() == nil {
				apply()
			}
		},
		OnDiscard: func() { w.ed.FocusInterface(); apply() },
		OnCancel:  w.ed.FocusInterface,
	})
	if err != nil {
		w.ed.FocusInterface()
		w.status(w.terrainDiagnostic(err))
	}
}

func (w *Workspace) fresh() (*terrain.Session, error) {
	name := "Terrain"
	files := w.ed.ProjectFileSystem()
	for i := 2; files.FileExists(w.newSourcePath(name)); i++ {
		name = fmt.Sprintf("Terrain %d", i)
	}
	s, err := terrain.New(name, terrain.Mesh{})
	if err != nil {
		return nil, err
	}
	s.MarkClean()
	return s, nil
}
func (w *Workspace) newDocument() {
	w.confirmReplace(func() {
		s, err := w.fresh()
		if err != nil {
			w.status(w.terrainDiagnostic(err))
			return
		}
		w.replace(s)
		w.status(w.messages().Label("editor.terrain.chooseAStartingSurfaceAndClickApply", "Choose a starting surface and click Apply."))
	})
}
func (w *Workspace) chooseTerrain() {
	if !w.canSwitchDocument() {
		return
	}
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.ed, "Terrain", func(id string) {
		w.ed.FocusInterface()
		cc, err := w.ed.Cache().Read(id)
		if err != nil || cc.Missing || !cc.IsTerrain() {
			w.status(w.messages().Label("editor.terrain.theSelectedTerrainIsNoLongerAvailable", "The selected terrain is no longer available. Reopen the picker."))
			return
		}
		w.OpenTerrainSource(cc.Path)
	}, w.ed.FocusInterface)
	if err != nil {
		w.ed.FocusInterface()
		w.status(w.terrainDiagnostic(err))
	}
}

// OpenTerrainSource handles an artist selection in either the Terrain picker
// or the Content Browser. Reselecting a dirty source keeps its live edits.
func (w *Workspace) OpenTerrainSource(path string) {
	if w.EditingTerrain(path) && (w.session.Dirty || w.preview != nil) {
		w.status(w.messages().FormatLabel("editor.terrain.alreadyEditingName", "Already editing {name}.", localization.Args{"name": w.session.Doc.Name}))
		return
	}
	w.confirmReplace(func() {
		s, err := terrain.Open(w.ed.ProjectFileSystem().Root, path)
		if err != nil {
			w.status(w.messages().FormatLabel("editor.terrain.couldNotOpenPathError", "Could not open {path}. {error}", localization.Args{"path": path, "error": err.Error()}))
			return
		}
		w.replace(s)
		w.status(w.messages().FormatLabel("editor.terrain.openedName", "Opened {name}", localization.Args{"name": s.Path}))
	})
}

// TerrainSourceState identifies the applied source without copying its meshes
// or exposing the live session to an automation script.
func (w *Workspace) TerrainSourceState() map[string]any {
	s := w.session
	return map[string]any{"id": s.Doc.ID, "assetId": w.assetID, "path": s.Path, "dirty": s.Dirty, "revision": automation.TerrainRevision(s)}
}

func (w *Workspace) CheckSave(asCopy bool) error {
	return w.CheckSaveTo(asCopy, "")
}

func (w *Workspace) CheckSaveTo(asCopy bool, folder string) error {
	_, err := w.saveDestination(asCopy, folder)
	return err
}

func (w *Workspace) Save() error   { return w.SaveTo(false, "") }
func (w *Workspace) SaveAs() error { return w.SaveTo(true, "") }
func (w *Workspace) SaveTo(asCopy bool, folder string) error {
	if err := w.save(asCopy, folder); err != nil {
		w.status(w.terrainDiagnostic(err))
		return err
	}
	w.status(w.messages().FormatLabel("editor.terrain.savedPath", "Saved {path}", localization.Args{"path": w.session.Path}))
	return nil
}

func (w *Workspace) save(asCopy bool, folder string) error {
	p, err := w.saveDestination(asCopy, folder)
	if err != nil {
		return err
	}
	previous := w.session.Path
	cc, err := db.SaveTerrain(w.ed.ProjectFileSystem(), w.ed.Cache(), w.session, p)
	if err != nil && w.session.Path == previous {
		return err
	}
	// A successful copy can be on disk even if its metadata could not be
	// indexed. Never follow the old asset's GUID in the copied session.
	fresh := w.assetID != cc.Id()
	w.assetID = cc.Id()
	w.resetFolder()
	if w.assetID != "" {
		if fresh {
			w.ed.Events().OnContentAdded.Execute([]string{w.assetID})
		}
		w.ed.Events().OnContentChangesSaved.Execute(w.assetID)
	}
	if w.opened {
		w.showDocument()
	}
	return err
}
func (w *Workspace) UnsavedChanges() []editor_workspace.PendingChange {
	if w.session == nil || !w.session.Dirty {
		return nil
	}
	return []editor_workspace.PendingChange{{Name: w.DisplayName() + " · " + w.session.Doc.Name, Save: func(done func(error)) { done(w.Save()) }}}
}

func (w *Workspace) CheckCompile() error {
	if err := w.CheckSave(false); err != nil {
		return err
	}
	if len(w.session.Mesh.Indices) == 0 {
		return errors.New("Add a surface before building terrain sections.")
	}
	if w.session.Dirty || w.session.Path == "" {
		return errors.New("Save the current Mesh Terrain edits before building terrain sections.")
	}
	return nil
}

func (w *Workspace) Compile() (publish.Result, error) {
	err := w.CheckCompile()
	if err == nil {
		err = w.session.CheckSaved(w.ed.ProjectFileSystem().Root)
	}
	var result publish.Result
	if err == nil {
		result, err = editor_workspace.CompileMeshTerrain(w.ed, &w.session.Doc)
	}
	if err != nil {
		w.status(w.terrainDiagnostic(err))
		return publish.Result{}, err
	}
	w.status(w.messages().FormatLabel("editor.terrain.compiledSectionsSectionsInContentMeshTerrainStage", "Compiled {sections} sections in Content/MeshTerrain. Stage unchanged.", localization.Args{"sections": result.Sections}))
	return result, nil
}

func (w *Workspace) CheckPublish() error {
	if err := w.CheckCompile(); err != nil {
		return err
	}
	if w.ed.History().IsInTransaction() {
		return errors.New("Finish the current Stage edit before publishing.")
	}
	return w.ed.StageView().Manager().CheckStageReady()
}

// The artist's Publish button also saves the source. Automation uses separate
// actions so a request to publish cannot silently commit unsaved artist edits.
func (w *Workspace) publish() {
	if len(w.session.Mesh.Indices) > 0 && (w.session.Dirty || w.session.Path == "") {
		if err := w.Save(); err != nil {
			return
		}
	}
	w.Publish()
}

func (w *Workspace) Publish() (publish.Result, error) {
	err := w.CheckPublish()
	if err == nil {
		err = w.session.CheckSaved(w.ed.ProjectFileSystem().Root)
	}
	if err != nil {
		w.status(w.terrainDiagnostic(err))
		return publish.Result{}, err
	}
	result, err := editor_workspace.PublishMeshTerrain(w.ed, &w.session.Doc)
	if err != nil {
		w.status(w.terrainDiagnostic(err))
		return result, err
	}
	w.status(w.messages().FormatLabel("editor.terrain.publishedSectionsSectionsAndPlantsPlantsSave", "Published {sections} sections and {plants} plants. Save the Stage to keep the changes.", localization.Args{"sections": result.Sections, "plants": result.Foliage}))
	return result, nil
}

func (w *Workspace) assetLabel(button, id, fallback string) {
	text := terrainLabel(w.messages(), fallback)
	if id != "" {
		text = id
		ref := km.ParseMeshRef(id)
		if cc, err := w.ed.Cache().Read(ref.Asset); err == nil && cc.Config.Name != "" {
			text = cc.Config.Name
			if ref.Key != "" {
				text += " / " + ref.Key
			}
		} else if button == "plantMesh" {
			doc := authoring.Document{Cache: w.ed.Cache()}
			if _, name, ok := doc.TerrainPrimitive(id); ok {
				text = name
			}
		}
	}
	w.label(button, text)
	title := "Choose a project material from Material Studio."
	if strings.HasPrefix(button, "terrainRVT") {
		title = "Write published sections to this runtime virtual texture. Fit its Stage volume to the terrain root."
	}
	if strings.HasPrefix(button, "plantRVT") {
		title = "Choose a runtime virtual texture for published placements of this species. Clear the first target to remove all outputs."
	}
	if button == "plantMesh" {
		title = "Choose a foliage mesh from Content."
	}
	title = terrainFeedback(w.messages(), title)
	if id != "" {
		title += " " + id
	}
	w.el(button).Parent.Value().SetAttribute("title", title)
}

func (w *Workspace) applyAsset(field, id string) {
	if id == "" && (field == "plantMesh" || field == "addPlant") {
		w.status(w.messages().Label("editor.terrain.chooseAFoliageMeshOrRemoveThe", "Choose a foliage mesh or remove the species."))
		return
	}
	doc := authoring.Document{Files: w.ed.ProjectFileSystem(), Cache: w.ed.Cache()}
	name := ""
	if id != "" {
		var err error
		switch field {
		case "terrainRVT", "terrainRVT2", "terrainRVT3", "terrainRVT4", "plantRVT", "plantRVT2", "plantRVT3", "plantRVT4":
			_, err = doc.OpenRVT("", id)
		case "material", "plantMaterial", "waterMaterial":
			id, err = doc.TerrainMaterial(id)
		case "plantMesh", "addPlant":
			id, name, err = doc.TerrainMesh(id)
		}
		if err != nil {
			w.status(w.terrainDiagnostic(err))
			return
		}
	}
	switch field {
	case "terrainRVT":
		w.outcome(w.session.Edit(func(d *terrain.Document) error {
			d.RuntimeVirtualTexture = id
			if id == "" {
				d.AdditionalVirtualTextures = [3]string{}
			}
			return nil
		}), "Terrain virtual texture updated. Publish to refresh the Stage.")
	case "terrainRVT2", "terrainRVT3", "terrainRVT4":
		w.outcome(w.session.Edit(func(d *terrain.Document) error { d.AdditionalVirtualTextures[field[len(field)-1]-'2'] = id; return nil }), "Additional virtual texture updated.")
	case "material":
		w.outcome(w.session.Edit(func(d *terrain.Document) error { d.Material = id; return nil }), "Terrain material updated.")
	case "waterMaterial":
		op := w.op
		op.WaterMaterial = id
		if err := w.installToolInput(op); err != nil {
			w.status(w.terrainDiagnostic(err))
		}
	case "texture":
		w.loadTexture(id)
	case "source":
		op := w.op
		op.Source = nil
		if id != "" {
			m, err := publish.Convert(w.ed.ProjectFileSystem(), w.ed.Cache(), id)
			if err != nil {
				w.status(w.terrainDiagnostic(err))
				return
			}
			op.Source = &m
		}
		if err := w.installToolInput(op); err != nil {
			w.status(w.terrainDiagnostic(err))
		}
	case "plantRVT", "plantRVT2", "plantRVT3", "plantRVT4":
		w.editSpecies(func(v any) error {
			f := v.(*terrain.Foliage)
			if field == "plantRVT" {
				f.RuntimeVirtualTexture = id
				if id == "" {
					f.AdditionalVirtualTextures = [3]string{}
				}
			} else {
				f.AdditionalVirtualTextures[field[len(field)-1]-'2'] = id
			}
			return nil
		})
	case "plantMesh", "plantMaterial":
		w.editSpecies(func(v any) error {
			f := v.(*terrain.Foliage)
			if field == "plantMesh" {
				f.Mesh = id
			} else {
				f.Material = id
			}
			return nil
		})
	case "addPlant":
		w.plants.selected = nil
		if name == "" {
			name = "Species"
		}
		err := w.session.Edit(func(d *terrain.Document) error {
			f := terrain.Foliage{Name: name, Mesh: id, Density: .05, DensityAdjustmentFactor: 1, Spacing: 1, MaxSlope: 45, MinScale: .8, MaxScale: 1.2, AlignNormal: true, RandomYaw: true, Seed: len(d.Foliage) + 1}
			d.Foliage = append(d.Foliage, f)
			return nil
		})
		if err == nil {
			w.species = len(w.session.Doc.Foliage) - 1
		}
		w.outcome(err, "Added "+name+".")
	}
}

func (w *Workspace) asset(field string, clear bool) {
	if w.proposal != nil {
		w.status(w.messages().Label("editor.terrain.acceptOrDiscardTheAIProposalFirst", "Accept or discard the AI proposal first."))
		return
	}
	if clear {
		w.applyAsset(field, "")
		return
	}
	kind := "Mesh"
	if field == "material" || field == "plantMaterial" || field == "waterMaterial" {
		kind = "Material"
	} else if strings.HasPrefix(field, "terrainRVT") || strings.HasPrefix(field, "plantRVT") {
		kind = "RVT"
	} else if field == "texture" {
		kind = "Texture"
	}
	w.ed.BlurInterface()
	_, err := content_selector.Show(w.ed, kind, func(id string) {
		w.ed.FocusInterface()
		w.applyAsset(field, id)
	}, w.ed.FocusInterface)
	if err != nil {
		w.ed.FocusInterface()
		w.status(w.terrainDiagnostic(err))
	}
}

func (w *Workspace) loadTexture(id string) {
	var raster *terrain.Raster
	if id != "" {
		var err error
		raster, err = publish.ReadRaster(w.ed.ProjectFileSystem(), w.ed.Cache(), "", id, 0, 0)
		if err != nil {
			w.status(w.terrainDiagnostic(err))
			return
		}
	}
	op := w.op
	op.Raster = raster
	if err := w.installToolInput(op); err != nil {
		w.status(w.terrainDiagnostic(err))
	}
}

func loadImage(file string, width, height int) (*terrain.Raster, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return terrain.ReadRaster(f, filepath.Ext(file), width, height)
}
func (w *Workspace) readRaster() {
	if w.proposal != nil {
		w.status(w.messages().Label("editor.terrain.acceptOrDiscardTheAIProposalFirst", "Accept or discard the AI proposal first."))
		return
	}
	w.ed.BlurInterface()
	_, err := file_browser.Show(w.Host, file_browser.Config{
		Title: w.messages().Label("editor.terrain.chooseAHeightOrBrushImage", "Choose a height or brush image"), OnlyFiles: true, ExtFilter: terrain.RasterExtensions(),
		StartingPath: w.ed.ProjectFileSystem().Name(), OnCancel: w.ed.FocusInterface,
		OnConfirm: func(paths []string) {
			w.ed.FocusInterface()
			if len(paths) == 0 {
				return
			}
			width, _ := strconv.Atoi(w.el("rawWidth").UI.ToInput().Text())
			height, _ := strconv.Atoi(w.el("rawHeight").UI.ToInput().Text())
			raster, err := loadImage(paths[0], width, height)
			if err != nil {
				w.status(w.terrainDiagnostic(err))
				return
			}
			op := w.op
			op.Raster = raster
			if err := w.installToolInput(op); err != nil {
				w.status(w.terrainDiagnostic(err))
				return
			}
			w.status(w.messages().FormatLabel("editor.terrain.loadedName", "Loaded {name}.", localization.Args{"name": filepath.Base(paths[0])}))
		},
	})
	if err != nil {
		w.ed.FocusInterface()
		w.status(w.terrainDiagnostic(err))
	}
}
