package stage_workspace

import (
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/encoding/pod"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	"kaijuengine.com/matrix"
)

func (w *StageWorkspace) CreateNewGameplay(kind string) (*editor_stage_manager.StageEntity, bool) {
	switch kind {
	case "Stage Reference":
		key := pod.QualifiedNameForLayout(gameplay.StageReference{})
		manager := w.stageView.Manager()
		selection := manager.Selection()
		if len(selection) != 1 {
			return w.createDataBoundEntity(kind, key)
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
	case "Cover":
		return w.createDataBoundEntity(kind, pod.QualifiedNameForLayout(gameplay.Cover{}))
	case "Pickup":
		return w.createDataBoundEntity(kind, pod.QualifiedNameForLayout(gameplay.Pickup{}))
	case "Patrol":
		waypoint, ok := w.ed.Project().EntityDataBinding(pod.QualifiedNameForLayout(gameplay.Waypoint{}))
		if !ok {
			return nil, false
		}
		w.ed.History().BeginTransaction()
		defer w.ed.History().CommitTransaction()
		guard, ok := w.createDataBoundEntity(kind, pod.QualifiedNameForLayout(gameplay.Patrol{}))
		if ok {
			w.addPatrolRoute(guard, waypoint)
		}
		return guard, ok
	}
	return nil, false
}

func (w *StageWorkspace) addPatrolRoute(guard *editor_stage_manager.StageEntity, waypoint codegen.GeneratedType) {
	m := w.stageView.Manager()
	for i, name := range []string{"Waypoint 1", "Waypoint 2"} {
		stop := m.AddEntity(name, guard.Transform.WorldPosition())
		m.SetEntityParent(stop, guard)
		stop.Transform.SetLocalPosition(matrix.Vec3{matrix.Float(2 - 4*i), 0, 0})
		w.attachEntityData(stop, waypoint).SetFieldByName("Order", i+1)
	}
}
