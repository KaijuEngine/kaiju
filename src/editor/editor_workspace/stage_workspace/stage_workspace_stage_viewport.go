/******************************************************************************/
/* stage_workspace_scene_view.go                                              */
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
	stageViewportLabelInset = 10.0
)

type stageViewportLayoutMode int

const (
	stageViewportLayoutSingle stageViewportLayoutMode = iota
	stageViewportLayoutQuad
)

type stageWorkspaceStageViewport struct {
	viewports   map[editor_stage_view.StageViewportKind]*ui.Image
	labels      map[editor_stage_view.StageViewportKind]*ui.Label
	geometry    map[editor_stage_view.StageViewportKind]*geometryOverlay
	overlays    stageDiagnosticDrawings
	area        stageWorkspaceUIBounds
	statsDelay  float64
	layoutMode  stageViewportLayoutMode
	focusedView editor_stage_view.StageViewportKind
}

func (v *stageWorkspaceStageViewport) init(w *StageWorkspace) {
	uiMan := &w.UiMan
	v.viewports = make(map[editor_stage_view.StageViewportKind]*ui.Image, len(editor_stage_view.StageViewportKinds()))
	v.labels = make(map[editor_stage_view.StageViewportKind]*ui.Label, len(editor_stage_view.StageViewportKinds()))
	v.geometry = make(map[editor_stage_view.StageViewportKind]*geometryOverlay)
	v.layoutMode = stageViewportLayoutSingle
	v.focusedView = editor_stage_view.StageViewportPerspective

	for _, kind := range editor_stage_view.StageViewportKinds() {
		viewport := uiMan.Add().ToImage()
		viewport.Init(nil)
		viewport.Base().Layout().SetPositioning(ui.PositioningAbsolute)
		viewport.Base().Layout().SetZ(2)
		viewport.Base().ToPanel().AllowClickThrough()
		v.viewports[kind] = viewport

		label := uiMan.Add().ToLabel()
		label.Init(kind.Label())
		label.SetColor(matrix.ColorWhite())
		label.SetBGColor(matrix.NewColor(0.16, 0.16, 0.16, 1))
		label.SetWrap(false)
		label.Base().Layout().SetPositioning(ui.PositioningAbsolute)
		label.Base().Layout().SetZ(3)
		v.labels[kind] = label
		v.geometry[kind] = newGeometryOverlay(w, kind)
	}
	v.bind(w.stageView)
}

func (v *stageWorkspaceStageViewport) bind(stageView *editor_stage_view.StageView) {
	for kind, viewport := range v.viewports {
		if viewport != nil {
			stageView.SetViewportUIForKind(kind, viewport.Base())
		}
	}
}

func (v *stageWorkspaceStageViewport) toggleSplitFocus(stageView *editor_stage_view.StageView) {
	if v.layoutMode == stageViewportLayoutSingle {
		v.layoutMode = stageViewportLayoutQuad
		return
	}
	focused, ok := stageView.HoveredViewportKind()
	if !ok {
		focused = v.focusedView
	}
	v.focusedView = focused
	stageView.FocusViewportKind(focused)
	v.layoutMode = stageViewportLayoutSingle
}

func (v *stageWorkspaceStageViewport) applyLayout(w *StageWorkspace, area stageWorkspaceUIBounds) {
	v.area = area
	for _, kind := range editor_stage_view.StageViewportKinds() {
		bounds := v.viewportBounds(kind)
		visible := v.viewportVisible(kind)
		if overlay := v.geometry[kind]; overlay != nil {
			overlay.layout(bounds, w.Host.UIScale(), visible)
		}
		if viewport := v.viewports[kind]; viewport != nil {
			applyStageWorkspaceUIBounds(viewport.Base(), bounds, 2)
			viewport.Base().SetVisibility(visible)
			if visible {
				viewport.Base().Clean()
			}
		}
		if label := v.labels[kind]; label != nil {
			scale := w.Host.UIScale()
			label.SetFontSize(12 * scale)
			label.Base().Layout().Scale(min(195*scale, bounds.width), 18*scale)
			inset := stageViewportLabelInset * scale
			applyStageWorkspaceUILabelPosition(label, matrix.NewVec2(bounds.left+inset, bounds.top+inset), 3)
			label.Base().SetVisibility(visible)
			if visible {
				label.Base().Clean()
			}
		}
	}
}

func (v *stageWorkspaceStageViewport) hide() {
	for _, overlay := range v.geometry {
		overlay.hide()
	}
	for _, viewport := range v.viewports {
		if viewport != nil {
			viewport.Base().Hide()
		}
	}
	for _, label := range v.labels {
		if label != nil {
			label.Base().Hide()
		}
	}
}

func (v *stageWorkspaceStageViewport) viewportVisible(kind editor_stage_view.StageViewportKind) bool {
	return v.layoutMode == stageViewportLayoutQuad || kind == v.focusedView
}

// The toolbar and shelf share the CSS panel edges. Measure them after
// layout so the native render targets also follow responsive breakpoints.
func (w *StageWorkspace) viewportArea() stageWorkspaceUIBounds {
	width, height, ok := stageWorkspaceWindowSize(w)
	if !ok || w.toolbar == nil {
		return stageWorkspaceUIBounds{}
	}
	bar := w.toolbar.UI
	pos, size := bar.Entity().Transform.WorldPosition(), bar.Layout().PixelSize()
	left := width/2 + pos.X() - size.X()/2
	top := height/2 - pos.Y() + size.Y()/2
	bottom := height - 20.8*w.Host.UIScale()
	if elementIsActive(w.contentUI.contentArea) {
		shelf := w.contentUI.contentArea.UI
		bottom = height/2 - shelf.Entity().Transform.WorldPosition().Y() - shelf.Layout().PixelSize().Y()/2
	}
	return stageWorkspaceUIBounds{left: left, top: top, width: max(1, size.X()), height: max(1, bottom-top)}
}

func (v *stageWorkspaceStageViewport) viewportBounds(kind editor_stage_view.StageViewportKind) stageWorkspaceUIBounds {
	if !v.viewportVisible(kind) {
		return stageWorkspaceUIBounds{}
	}
	b := v.area
	if v.layoutMode == stageViewportLayoutQuad {
		b.width = max(1, b.width/2)
		b.height = max(1, b.height/2)
		if kind == editor_stage_view.StageViewportTop || kind == editor_stage_view.StageViewportFront {
			b.left += b.width
		}
		if kind == editor_stage_view.StageViewportSide || kind == editor_stage_view.StageViewportFront {
			b.top += b.height
		}
	}
	return b
}

type stageWorkspaceUIBounds struct {
	left   float32
	top    float32
	width  float32
	height float32
}

func stageWorkspaceWindowSize(w *StageWorkspace) (float32, float32, bool) {
	if w.Host == nil || w.Host.Window == nil {
		return 0, 0, false
	}
	return float32(w.Host.Window.Width()), float32(w.Host.Window.Height()), true
}

func applyStageWorkspaceUIBounds(target *ui.UI, bounds stageWorkspaceUIBounds, z float32) {
	if target == nil || bounds.width <= 0 || bounds.height <= 0 {
		return
	}
	layout := target.Layout()
	layout.SetPositioning(ui.PositioningAbsolute)
	layout.Scale(bounds.width, bounds.height)
	layout.SetOffset(bounds.left, bounds.top)
	layout.SetZ(z)
}

func applyStageWorkspaceUILabelPosition(target *ui.Label, pos matrix.Vec2, z float32) {
	if target == nil {
		return
	}
	layout := target.Base().Layout()
	layout.SetPositioning(ui.PositioningAbsolute)
	layout.SetOffset(pos.X(), pos.Y())
	layout.SetZ(z)
}
