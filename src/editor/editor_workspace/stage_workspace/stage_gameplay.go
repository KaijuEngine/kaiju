package stage_workspace

import (
	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/engine/encoding/pod"
	gameplay "kaijuengine.com/engine_entity_data/engine_entity_data_gameplay"
	"kaijuengine.com/matrix"
)

func (w *StageWorkspace) CreateNewGameplay(kind string) (*editor_stage_manager.StageEntity, bool) {
	switch kind {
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
