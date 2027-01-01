/******************************************************************************/
/* stage_workspace_camera_preview.go                                          */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"fmt"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
)

const (
	stageCameraPreviewInsetX = 12.0
)

type stageWorkspaceCameraPreview struct {
	image   *ui.Image
	caption *ui.Panel
	label   *ui.Label
	last    editor_stage_view.CameraPreviewStatus
}

func (p *stageWorkspaceCameraPreview) init(uiMan *ui.Manager, stageView *editor_stage_view.StageView, w *StageWorkspace) {
	image := uiMan.Add().ToImage()
	image.Init(nil)
	image.Base().Layout().SetPositioning(ui.PositioningAbsolute)
	image.Base().Layout().SetZ(3)
	image.Base().ToPanel().AllowClickThrough()
	image.Base().ToPanel().SetBorderSize(2, 2, 2, 2)
	edge := editor_theme.Edge
	image.Base().ToPanel().SetBorderColor(edge, edge, edge, edge)
	p.image = image
	p.caption = uiMan.Add().ToPanel()
	p.caption.Init(nil, ui.ElementTypePanel)
	p.caption.DontFitContent()
	p.caption.AllowClickThrough()
	p.caption.SetColor(editor_theme.Header)
	p.caption.Base().Hide()
	p.label = uiMan.Add().ToLabel()
	p.label.Init("")
	p.label.SetColor(editor_theme.Text)
	p.label.SetBGColor(editor_theme.Header)
	p.label.SetWrap(false)
	p.label.Hide()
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
	aspect := w.stageView.CameraPreviewAspect()
	width, _ := w.stageView.CameraPreviewInsetSize()
	width *= w.Host.UIScale()
	status := w.stageView.CameraPreviewStatus()
	captionHeight := float32(0)
	if status.Pinned {
		width = area.width * .58
		captionHeight = 22 * w.Host.UIScale()
	} else {
		p.caption.Base().Hide()
		p.label.Hide()
	}
	width = min(width, area.width-2*inset, (area.height-2*inset-captionHeight)*aspect)
	if width <= 0 {
		p.caption.Base().Hide()
		p.label.Hide()
		return
	}
	size := matrix.NewVec2(width, width/aspect)
	applyStageWorkspaceUIBounds(p.image.Base(), stageWorkspaceUIBounds{
		left:   float32(matrix.Float(area.left+area.width-inset) - size.X()),
		top:    float32(matrix.Float(area.top+area.height-inset) - size.Y()),
		width:  float32(size.X()),
		height: float32(size.Y()),
	}, 3)
	if p.image.Base().IsActive() {
		p.image.Base().Clean()
	}
	if status.Pinned && p.image.Base().IsActive() {
		if status != p.last {
			m := w.messages()
			source := m.Label("editor.stage.ui.engineDefault", "Engine default")
			if status.MainCount > 1 {
				source = m.FormatLabel("editor.stage.ui.mainCameras", "{count} main cameras · {name}", localization.Args{"count": status.MainCount, "name": status.Name})
			} else if status.Source == "main" {
				source = m.Label("editor.stage.ui.main", "Main") + " · " + status.Name
			}
			p.label.SetText(fmt.Sprintf(" %s   %d × %d ", source, status.Width, status.Height))
			p.last = status
		}
		p.label.SetFontSize(13 * w.Host.UIScale())
		header := stageWorkspaceUIBounds{
			left:  float32(matrix.Float(area.left+area.width-inset) - size.X()),
			top:   float32(matrix.Float(area.top+area.height-inset) - size.Y() - matrix.Float(captionHeight)),
			width: float32(size.X()), height: captionHeight,
		}
		applyStageWorkspaceUIBounds(p.caption.Base(), header, 4)
		p.caption.Base().Show()
		p.caption.Base().Clean()
		header.left += 5 * w.Host.UIScale()
		header.top += 3 * w.Host.UIScale()
		applyStageWorkspaceUIBounds(p.label.Base(), header, 5)
		p.label.Show()
		p.label.Base().Clean()
	}
}

func (p *stageWorkspaceCameraPreview) hide() {
	if p.image != nil {
		p.image.Base().Hide()
		p.caption.Base().Hide()
		p.label.Hide()
	}
}
