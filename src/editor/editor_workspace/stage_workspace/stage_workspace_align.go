/******************************************************************************/
/* stage_workspace_align.go                                                   */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"weak"

	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/profiler/tracing"
)

func (w *StageWorkspace) AlignEntityWithView(entity *editor_stage_manager.StageEntity) bool {
	defer tracing.NewRegion("StageWorkspace.AlignEntityWithView").End()
	if w == nil || w.Host == nil || entity == nil || entity.IsDeleted() || entity.IsLocked() {
		return false
	}
	cam := w.Host.PrimaryCamera()
	position := cam.Position()
	// Ordinary objects point local +Z down the view. A camera looks along
	// local -Z, so its +Z must point back toward the viewer.
	zAxis := cameras.ViewForward(cam)
	if len(entity.DataBindingsByKey(engine_entity_data_camera.BindingKey())) > 0 {
		zAxis = zAxis.Negative()
	}
	rotation := viewAlignedRotation(cam.Up(), zAxis)
	posHistory := &detailTransformHistory{
		manager:       w.stageView.Manager(),
		host:          w.Host,
		entities:      []*editor_stage_manager.StageEntity{entity},
		transformType: transformHistoryTypePosition,
		prevValues:    []matrix.Vec3{entity.Transform.Position()},
	}
	rotHistory := &detailTransformHistory{
		manager:       w.stageView.Manager(),
		host:          w.Host,
		entities:      []*editor_stage_manager.StageEntity{entity},
		transformType: transformHistoryTypeRotation,
		prevValues:    []matrix.Vec3{entity.Transform.Rotation()},
	}
	history := w.ed.History()
	history.BeginTransaction()
	defer history.CommitTransaction()
	entity.Transform.SetWorldPosition(position)
	entity.Transform.SetWorldRotation(rotation)
	posHistory.nextValues = []matrix.Vec3{entity.Transform.Position()}
	rotHistory.nextValues = []matrix.Vec3{entity.Transform.Rotation()}
	history.Add(posHistory)
	history.Add(rotHistory)
	w.stageView.Manager().RefitBVH(entity)
	w.stageView.Manager().OnTransformsChanged.Execute()
	for _, db := range entity.DataBindings() {
		data_binding_renderer.Updated(db, weak.Make(w.Host), entity)
	}
	return true
}

func (w *StageWorkspace) AlignSelectedEntityWithView() (*editor_stage_manager.StageEntity, bool) {
	defer tracing.NewRegion("StageWorkspace.AlignSelectedEntityWithView").End()
	if w == nil || w.stageView == nil {
		return nil, false
	}
	selection := w.stageView.Manager().Selection()
	if len(selection) != 1 {
		return nil, false
	}
	entity := selection[0]
	return entity, w.AlignEntityWithView(entity)
}

func viewAlignedRotation(up, zAxis matrix.Vec3) matrix.Vec3 {
	view := matrix.Mat4LookAt(matrix.Vec3Zero(), zAxis.Negative(), up)
	return matrix.QuaternionFromMat4(view.Transpose()).ToEuler()
}
