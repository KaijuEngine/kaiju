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
	"kaijuengine.com/matrix"
)

const (
	stageCameraPreviewInsetX = 12.0
)

type stageWorkspaceCameraPreview struct {
	image   *ui.Image
	caption *ui.Panel
	label   *ui.Label
	guides  [8]*ui.Panel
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
	for i := range p.guides {
		line := uiMan.Add().ToPanel()
		line.Init(nil, ui.ElementTypePanel)
		line.DontFitContent()
		line.AllowClickThrough()
		line.SetColor(matrix.Color{1, 1, 1, .45})
		if i >= 4 {
			line.SetColor(matrix.Color{.3, 1, .8, .85})
		}
		line.Base().Hide()
		p.guides[i] = line
	}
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
	width := min(260*w.Host.UIScale(), 160*w.Host.UIScale()*aspect)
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
		p.hide()
		return
	}
	size := matrix.NewVec2(width, width/aspect)
	bounds := stageWorkspaceUIBounds{
		left:   area.left + area.width - inset - size.X(),
		top:    area.top + area.height - inset - size.Y(),
		width:  size.X(),
		height: size.Y(),
	}
	applyStageWorkspaceUIBounds(p.image.Base(), bounds, 3)
	for i, b := range previewGuides(bounds, status) {
		line := p.guides[i].Base()
		if !p.image.Base().IsActive() || b.width <= 0 || b.height <= 0 {
			line.Hide()
			continue
		}
		applyStageWorkspaceUIBounds(line, b, 4)
		line.Show()
		line.Clean()
	}
	if p.image.Base().IsActive() {
		p.image.Base().Clean()
	}
	if status.Pinned && p.image.Base().IsActive() {
		if status != p.last {
			source := "Engine default"
			if status.MainCount > 1 {
				source = fmt.Sprintf("%d main cameras · %s", status.MainCount, status.Name)
			} else if status.Source == "main" {
				source = "Main · " + status.Name
			}
			p.label.SetText(fmt.Sprintf(" %s   %d × %d ", source, status.Width, status.Height))
			p.last = status
		}
		p.label.SetFontSize(13 * w.Host.UIScale())
		header := stageWorkspaceUIBounds{
			left:  area.left + area.width - inset - size.X(),
			top:   area.top + area.height - inset - size.Y() - captionHeight,
			width: size.X(), height: captionHeight,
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
		for _, line := range p.guides {
			line.Base().Hide()
		}
		p.image.Base().Hide()
		p.caption.Base().Hide()
		p.label.Hide()
	}
}

// The overlay is editor UI, outside the captured world target. Never draw
// guides in the letterbox bars or let them steal clicks from the scene.
func previewGuides(image stageWorkspaceUIBounds, status editor_stage_view.CameraPreviewStatus) [8]stageWorkspaceUIBounds {
	var lines [8]stageWorkspaceUIBounds
	v := status.Viewport
	x, y := image.left+image.width*v[0], image.top+image.height*v[1]
	w, h := image.width*v[2], image.height*v[3]
	if w <= 0 || h <= 0 {
		return lines
	}
	if status.FrameGuides {
		for i := 0; i < 2; i++ {
			f := float32(i+1) / 3
			lines[i] = stageWorkspaceUIBounds{x + w*f, y, 1, h}
			lines[i+2] = stageWorkspaceUIBounds{x, y + h*f, w, 1}
		}
	}
	if f := status.SafeArea; f > 0 && f < .5 {
		x, y = x+w*f, y+h*f
		w, h = w*(1-2*f), h*(1-2*f)
		lines[4] = stageWorkspaceUIBounds{x, y, 1, h}
		lines[5] = stageWorkspaceUIBounds{x + w - 1, y, 1, h}
		lines[6] = stageWorkspaceUIBounds{x, y, w, 1}
		lines[7] = stageWorkspaceUIBounds{x, y + h - 1, w, 1}
	}
	return lines
}
