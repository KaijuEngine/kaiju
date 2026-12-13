/******************************************************************************/
/* stage_workspace_camera_preview.go                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
)

const (
	stageCameraPreviewInsetX = 12.0
)

type stageWorkspaceCameraPreview struct {
	image *ui.Image
}

func (p *stageWorkspaceCameraPreview) init(uiMan *ui.Manager, stageView *editor_stage_view.StageView, w *StageWorkspace) {
	image := uiMan.Add().ToImage()
	image.Init(nil)
	image.Base().Layout().SetPositioning(ui.PositioningAbsolute)
	image.Base().Layout().SetZ(3)
	image.Base().ToPanel().AllowClickThrough()
	image.Base().ToPanel().SetBorderSize(2, 2, 2, 2)
	image.Base().ToPanel().SetBorderColor(
		matrix.NewColor(0.67, 0.67, 0.67, 1),
		matrix.NewColor(0.67, 0.67, 0.67, 1),
		matrix.NewColor(0.67, 0.67, 0.67, 1),
		matrix.NewColor(0.67, 0.67, 0.67, 1),
	)
	p.image = image
	stageView.SetCameraPreviewUI(image.Base())
	p.updatePlacement(w)
}

func (p *stageWorkspaceCameraPreview) updatePlacement(w *StageWorkspace) {
	if p.image == nil {
		return
	}
	area := w.stageViewport.area
	bottomPane := w.stageViewport.focusedView
	if w.stageViewport.layoutMode == stageViewportLayoutQuad {
		bottomPane = editor_stage_view.StageViewportFront
	}
	if o := w.stageViewport.geometry[bottomPane]; o != nil && o.showStats {
		area.height -= 32 * w.Host.UIScale()
	}
	inset := w.Host.Window.ScalePixels(stageCameraPreviewInsetX)
	scale := min(w.Host.UIScale(), (area.width-2*inset)/260, (area.height-2*inset)/146)
	if scale <= 0 {
		return
	}
	size := matrix.NewVec2(260, 146).Scale(scale)
	applyStageWorkspaceUIBounds(p.image.Base(), stageWorkspaceUIBounds{
		left:   area.left + area.width - inset - size.X(),
		top:    area.top + area.height - inset - size.Y(),
		width:  size.X(),
		height: size.Y(),
	}, 3)
	if p.image.Base().IsActive() {
		p.image.Base().Clean()
	}
}

func (p *stageWorkspaceCameraPreview) hide() {
	if p.image != nil {
		p.image.Base().Hide()
	}
}
