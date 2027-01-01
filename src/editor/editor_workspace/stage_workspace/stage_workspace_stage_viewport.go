/******************************************************************************/
/* stage_workspace_scene_view.go                                              */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package stage_workspace

import (
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

type viewportCaption struct {
	label *ui.Label
	back  *ui.Panel
}

func (w *StageWorkspace) viewportLabel(kind editor_stage_view.StageViewportKind) string {
	switch kind {
	case editor_stage_view.StageViewportPerspective:
		return w.Host.Messages.Label("editor.perspective", kind.Label())
	case editor_stage_view.StageViewportTop:
		return w.Host.Messages.Label("editor.topView", kind.Label())
	case editor_stage_view.StageViewportSide:
		return w.Host.Messages.Label("editor.sideView", kind.Label())
	case editor_stage_view.StageViewportFront:
		return w.Host.Messages.Label("editor.frontView", kind.Label())
	}
	return kind.Label()
}

func newViewportCaption(m *ui.Manager, text string) viewportCaption {
	// Glyph edges blend against the same opaque surface across bright skies,
	// dark scenes and the grid. Leave viewport input with the camera.
	surface := editor_theme.Panel
	back := m.Add().ToPanel()
	back.Init(nil, ui.ElementTypePanel)
	back.DontFitContent()
	back.AllowClickThrough()
	back.SetColor(surface)
	label := m.Add().ToLabel()
	label.Init(text)
	label.SetColor(matrix.ColorWhite())
	label.SetBGColor(surface)
	label.SetWrap(false)
	label.SetTextOverflowEllipsis(true)
	label.SetBaseline(rendering.FontBaselineCenter)
	return viewportCaption{label, back}
}

func (c viewportCaption) layout(b stageWorkspaceUIBounds, scale float32, visible bool) {
	inset, pad, height := 8*scale, 6*scale, 22*scale
	available := b.width - 2*inset
	visible = visible && available > 2*pad+16*scale && b.height >= height+2*inset
	c.back.Base().SetVisibility(visible)
	c.label.Base().SetVisibility(visible)
	if !visible {
		return
	}
	c.label.SetFontSize(12 * scale)
	width := min(available, float32(matrix.Ceil(c.label.Measure().X())+matrix.Float(2*pad)+1))
	r := 2 * scale
	c.back.SetBorderRadius(r, r, r, r)
	box := stageWorkspaceUIBounds{b.left + inset, b.top + inset, width, height}
	applyStageWorkspaceUIBounds(c.back.Base(), box, 3)
	box.left += pad
	box.width -= 2 * pad
	// Center the visible glyphs within the font's taller line box.
	box.top += 3 * scale
	box.height -= 3 * scale
	applyStageWorkspaceUIBounds(c.label.Base(), box, 4)
	c.back.Base().Clean()
	c.label.Base().Clean()
}

type stageViewportLayoutMode int

const (
	stageViewportLayoutSingle stageViewportLayoutMode = iota
	stageViewportLayoutQuad
)

type stageWorkspaceStageViewport struct {
	viewports   map[editor_stage_view.StageViewportKind]*ui.Image
	captions    map[editor_stage_view.StageViewportKind]viewportCaption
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
	v.captions = make(map[editor_stage_view.StageViewportKind]viewportCaption, len(editor_stage_view.StageViewportKinds()))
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

		caption := w.viewportLabel(kind)
		v.captions[kind] = newViewportCaption(uiMan, caption)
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
		if c, ok := v.captions[kind]; ok {
			c.layout(bounds, w.Host.UIScale(), visible)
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
	for _, c := range v.captions {
		c.back.Base().Hide()
		c.label.Base().Hide()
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
	left := matrix.Float(width/2) + pos.X() - size.X()/2
	top := matrix.Float(height/2) - pos.Y() + size.Y()/2
	bottom := height - common_workspace.StatusBarHeight*w.Host.UIScale()
	if elementIsActive(w.contentUI.contentArea) {
		shelf := w.contentUI.contentArea.UI
		bottom = float32(matrix.Float(height/2) - shelf.Entity().Transform.WorldPosition().Y() - shelf.Layout().PixelSize().Y()/2)
	}
	return stageWorkspaceUIBounds{left: float32(left), top: float32(top), width: float32(max(1, size.X())), height: float32(max(1, matrix.Float(bottom)-top))}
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
