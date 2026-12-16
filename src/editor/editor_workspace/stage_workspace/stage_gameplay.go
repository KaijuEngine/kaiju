package stage_workspace

import (
	"errors"

	"kaijuengine.com/editor/authoring"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
)

// FitSelection uses the same detached edit as stage.generate_collision.
// The palette never overwrites an existing rigid body.
func (w *StageWorkspace) FitSelection() error {
	m := w.stageView.Manager()
	selected := m.Selection()
	if len(selected) != 1 {
		return errors.New("select a single mesh or empty hierarchy")
	}
	history := w.ed.History()
	if history.IsInTransaction() {
		return errors.New("finish the current edit before fitting bounds")
	}
	project := w.ed.Project()
	doc := authoring.Document{Files: project.FileSystem(), Cache: project.CacheDatabase(), Stage: m.Snapshot()}
	if _, err := doc.GenerateCollision(map[string]any{"id": selected[0].StageData.Description.Id}, true); err != nil {
		return err
	}
	history.BeginTransaction()
	if err := m.ApplyStage(project, doc.Stage); err != nil {
		history.RollbackTransaction()
		return err
	}
	history.CommitTransaction()
	return nil
}

func (w *StageWorkspace) CreateStageReference() (*editor_stage_manager.StageEntity, bool) {
	key := pod.QualifiedNameForLayout(gameplay.StageReference{})
	manager := w.stageView.Manager()
	selection := manager.Selection()
	if len(selection) != 1 {
		return w.createDataBoundEntity("Stage Reference", key)
	}
	target := selection[0]
	g, ok := w.ed.Project().EntityDataBinding(key)
	if !ok {
		return nil, false
	}
	w.ed.History().BeginTransaction()
	defer w.ed.History().CommitTransaction()
	link := manager.AddEntity(target.Name()+" reference", target.Transform.WorldPosition())
	binding := w.attachEntityData(link, g)
	binding.SetFieldByName("Target", engine.EntityId(target.StageData.Description.Id))
	binding.SetFieldByName("Role", target.Name())
	manager.ClearSelection()
	manager.SelectEntity(link)
	return link, true
}
