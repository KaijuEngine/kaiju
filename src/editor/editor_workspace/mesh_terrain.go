package editor_workspace

import (
	"errors"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/matrix"
)

// CompileMeshTerrain builds the same section assets as Publish without
// reading a Stage snapshot, changing the selection or opening a transaction.
func CompileMeshTerrain(ed WorkspaceEditorInterface, doc *mesh_terrain.Document) (publish.Result, error) {
	d := &authoring.Document{Files: ed.ProjectFileSystem(), Cache: ed.Cache()}
	result, err := publish.Compile(d, doc)
	notifyTerrainAssets(ed, result)
	return result, err
}

func notifyTerrainAssets(ed WorkspaceEditorInterface, result publish.Result) {
	ids := append([]string(nil), result.Assets...)
	ids = append(ids, result.WaterAssets...)
	ids = append(ids, result.CollisionAssets...)
	ids = append(ids, result.HLODAssets...)
	for _, pages := range result.WeightMaps {
		ids = append(ids, pages...)
	}
	for _, pages := range result.HLODWeightMaps {
		ids = append(ids, pages...)
	}
	if len(ids) > 0 {
		ed.Events().OnContentAdded.Execute(ids)
	}
}

// PublishMeshTerrain imports immutable geometry and applies the editable
// hierarchy in a single undo step. Saving the Stage is a separate action.
func PublishMeshTerrain(ed WorkspaceEditorInterface, doc *mesh_terrain.Document) (publish.Result, error) {
	return applyMeshTerrain(ed, func(d *authoring.Document) (publish.Result, error) {
		return publish.Publish(d, doc)
	})
}

// CheckTerrainDrop prevents a placement from silently using an older version
// of the source that the artist is editing in the Terrain tab.
func CheckTerrainDrop(ed WorkspaceEditorInterface, path string) error {
	workspace, _ := ed.Workspace("mesh-terrain")
	if w, ok := workspace.(interface {
		UnsavedWorkspace
		EditingTerrain(string) bool
	}); ok && w.EditingTerrain(path) && len(w.UnsavedChanges()) != 0 {
		return errors.New("save the changes in Terrain before placing this asset on Stage")
	}
	return nil
}

// DropMeshTerrain takes the Content entry resolved at release. Only the
// derived assets are written. The new hierarchy is a pending Stage edit.
func DropMeshTerrain(ed WorkspaceEditorInterface, cc *content_database.CachedContent, point matrix.Vec3) (publish.Result, error) {
	if !cc.IsTerrain() || cc.Missing || cc.Virtual || cc.Product != "" || cc.Id() == "" {
		return publish.Result{}, errors.New("expected a saved Terrain asset")
	}
	if err := cc.ImportError(); err != nil {
		return publish.Result{}, err
	}
	if err := CheckTerrainDrop(ed, cc.Path); err != nil {
		return publish.Result{}, err
	}
	return applyMeshTerrain(ed, func(d *authoring.Document) (publish.Result, error) {
		doc, err := mesh_terrain.ReadDocument(d.Files.Root, cc.Path)
		if err != nil {
			return publish.Result{}, err
		}
		return publish.PublishAt(d, doc, point)
	})
}

func applyMeshTerrain(ed WorkspaceEditorInterface, build func(*authoring.Document) (publish.Result, error)) (publish.Result, error) {
	history := ed.History()
	if history.IsInTransaction() {
		return publish.Result{}, errors.New("finish the current Stage edit before publishing")
	}
	m := ed.StageView().Manager()
	if err := m.CheckStageReady(); err != nil {
		return publish.Result{}, err
	}
	d := &authoring.Document{Files: ed.ProjectFileSystem(), Cache: ed.Cache(), Stage: m.Snapshot(), Bindings: ed.Project().EntityData()}
	result, err := build(d)
	notifyTerrainAssets(ed, result)
	if err != nil {
		return result, err
	}
	history.BeginTransaction()
	if err = m.ApplyStage(ed.Project(), d.Stage); err != nil {
		history.RollbackTransaction()
		return result, err
	}
	m.ClearSelection()
	m.SelectEntityById(result.Root)
	history.CommitTransaction()
	return result, nil
}
