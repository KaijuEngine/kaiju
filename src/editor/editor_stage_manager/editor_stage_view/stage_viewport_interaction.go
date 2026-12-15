/******************************************************************************/
/* stage_viewport_interaction.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package editor_stage_view

import (
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/profiler/tracing"
)

func (v *StageView) processViewportInteractions(proj *project.Project) {
	defer tracing.NewRegion("StageWorkspace.processViewportInteractions").End()
	m := &v.host.Window.Mouse
	kb := &v.host.Window.Keyboard
	insideViewport := v.viewportContainsScreenPosition(m.ScreenPosition())
	if !insideViewport && !v.selectTool.IsActive() && !v.transformTool.IsActive() &&
		!v.transformMan.IsBusy() && !v.vertexSnap.IsBusy() {
		v.transformMan.drawIdle()
		return
	}
	if v.toolOwner != nil && v.toolOwner.UpdateViewportTool(v) {
		return
	}
	if v.vertexSnap.Update(v.host) {
		v.transformMan.drawIdle()
		return
	}
	if v.transformTool.Update() {
		v.transformMan.drawIdle()
		return
	}
	v.transformMan.Update(v.host, proj)
	if v.transformMan.IsBusy() {
		return
	}
	// A modal can restore focus on release. Only pick if the selection
	// tool received the press, before Update ends the gesture.
	wasSelecting := v.selectTool.IsActive()
	boxSelected := v.selectTool.Update()
	if wasSelecting && m.Released(hid.MouseButtonLeft) && !boxSelected {
		ray := v.activeCamera().RayCast(m)
		mode := stageSelectionMode(kb)
		point := v.ViewportMousePosition(m)
		if v.stagePicking.RequestClick(point, mode, ray) {
			return
		}
		if mode == editor_stage_manager.SelectionModeAppend {
			v.manager.TryAppendSelect(ray)
		} else if mode == editor_stage_manager.SelectionModeToggle {
			v.manager.TryToggleSelect(ray)
		} else {
			v.manager.TrySelect(ray)
		}
	}
}

func (v *StageView) isCamera3D() bool {
	return v.activeCamera().Mode() == editor_controls.EditorCameraMode3d
}
