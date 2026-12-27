package editor_workspace

import (
	"errors"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/mesh_terrain"
	"kaijuengine.com/editor/mesh_terrain/publish"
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
	for _, pages := range result.WeightMaps {
		ids = append(ids, pages...)
	}
	if len(ids) > 0 {
		ed.Events().OnContentAdded.Execute(ids)
	}
}

// PublishMeshTerrain imports immutable geometry and applies the editable
// hierarchy in a single undo step. Saving the Stage is a separate action.
func PublishMeshTerrain(ed WorkspaceEditorInterface, doc *mesh_terrain.Document) (publish.Result, error) {
	history := ed.History()
	if history.IsInTransaction() {
		return publish.Result{}, errors.New("finish the current Stage edit before publishing")
	}
	m := ed.StageView().Manager()
	if err := m.CheckStageReady(); err != nil {
		return publish.Result{}, err
	}
	d := &authoring.Document{Files: ed.ProjectFileSystem(), Cache: ed.Cache(), Stage: m.Snapshot(), Bindings: ed.Project().EntityData()}
	result, err := publish.Publish(d, doc)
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
