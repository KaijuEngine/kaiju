package stage_workspace

import (
	"fmt"
	"log/slog"
	"weak"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_theme"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

// Each pane keeps its diagnostic settings when its render view is released.
type geometryOverlay struct {
	showStats, collision, navigation bool
	bar, divider                     *ui.Panel
	stats, legend                    *ui.Label
	legendMode                       rendering.GeometryViewMode
	legendLayers                     rendering.RenderLayerMask
	legendSlope                      bool
	freeze, close, handle            *ui.Button
	compare, dragging                bool
	fraction                         float32
	reference                        *rendering.RenderView
	image                            *ui.Image
}

func newGeometryOverlay(w *StageWorkspace, kind editor_stage_view.StageViewportKind) *geometryOverlay {
	o := &geometryOverlay{fraction: .5}
	bg := editor_theme.Header
	panel := func(color matrix.Color) *ui.Panel {
		p := w.UiMan.Add().ToPanel()
		p.Init(nil, ui.ElementTypePanel)
		p.DontFitContent()
		p.SetColor(color)
		return p
	}
	label := func() *ui.Label {
		l := w.UiMan.Add().ToLabel()
		l.Init("")
		l.SetColor(editor_theme.Text)
		l.SetBGColor(bg)
		l.SetWrap(false)
		l.SetTextOverflowEllipsis(true)
		l.SetBaseline(rendering.FontBaselineCenter)
		return l
	}
	button := func(text string) *ui.Button {
		b := w.UiMan.Add().ToButton()
		b.Init(nil, text)
		b.Base().ToPanel().DontFitContent()
		b.Base().ToPanel().SetBorderRadius(2, 2, 2, 2)
		b.SetColor(editor_theme.Edge)
		b.Label().SetColor(matrix.ColorWhite())
		b.Label().SetWrap(false)
		return b
	}
	o.bar = panel(bg)
	o.stats, o.legend = label(), label()
	o.stats.Base().Layout().Stylizer = ui.StretchHeightStylizer{BasicStylizer: ui.BasicStylizer{Parent: weak.Make(o.bar.Base())}}
	o.freeze, o.close = button(w.Host.Messages.Label("editor.stage.freeze", "Freeze")), button("×")
	o.freeze.Base().AddEvent(ui.EventTypeClick, func() {
		if view := w.stageView.ViewportRenderView(kind); view != nil {
			view.SetGeometryFrozen(!view.GeometryFrozen())
			w.styleViewMenu()
		}
	})
	o.close.Base().AddEvent(ui.EventTypeClick, func() { o.showStats = false; w.styleViewMenu() })
	o.image = w.UiMan.Add().ToImage()
	o.image.Init(nil)
	o.image.Base().ToPanel().AllowClickThrough()
	// UI vertices snap to pixels. Keep the full viewport and UVs fixed, and
	// move only the right clip edge after layout regenerates the scissor.
	o.image.Base().AddEvent(ui.EventTypeRender, func() {
		img := o.image.Base()
		clip := &img.ShaderData().Scissor
		clip.SetZ(clip.X() + img.Layout().PixelSize().X()*matrix.Float(o.fraction))
	})
	o.divider = panel(editor_theme.Text)
	o.handle = button("< >")
	o.hide()
	return o
}

func (o *geometryOverlay) hide() {
	o.legend.Base().Hide()
	o.setBarVisible(false)
	o.hideComparison()
}

func (o *geometryOverlay) setBarVisible(show bool) {
	o.bar.Base().SetVisibility(show)
	o.stats.Base().SetVisibility(show)
	o.close.Base().SetVisibility(show)
	o.freeze.Base().SetVisibility(show)
}

func (o *geometryOverlay) layout(b stageWorkspaceUIBounds, scale float32, visible bool) {
	if !visible {
		o.hide()
		return
	}
	o.setBarVisible(o.showStats)
	y := b.top + b.height
	if o.showStats {
		y -= 32 * scale
		right := b.left + b.width
		o.stats.SetFontSize(11 * scale)
		o.freeze.Label().SetFontSize(11 * scale)
		o.close.Label().SetFontSize(16 * scale)
		applyStageWorkspaceUIBounds(o.bar.Base(), stageWorkspaceUIBounds{b.left, y, b.width, 32 * scale}, 6)
		applyStageWorkspaceUIBounds(o.stats.Base(), stageWorkspaceUIBounds{b.left + 10*scale, y, max(1, b.width-112*scale), 32 * scale}, 7)
		applyStageWorkspaceUIBounds(o.freeze.Base(), stageWorkspaceUIBounds{right - 94*scale, y + 5*scale, 62 * scale, 22 * scale}, 7)
		applyStageWorkspaceUIBounds(o.close.Base(), stageWorkspaceUIBounds{right - 27*scale, y + 5*scale, 22 * scale, 22 * scale}, 7)
	}
	o.legend.SetFontSize(11 * scale)
	applyStageWorkspaceUIBounds(o.legend.Base(), stageWorkspaceUIBounds{b.left + 10*scale, y - 30*scale, max(1, b.width-20*scale), 22 * scale}, 5)
}

func geometryStatsText(m *localization.Messages, s rendering.GeometryStats, width float32, mode rendering.GeometryViewMode) string {
	if s.SourceTriangles == 0 {
		return m.Label("editor.stage.noGeometry", "No virtualized geometry in view")
	}
	if width < 185 {
		return fmt.Sprintf("%d %s", s.Triangles, m.Label("editor.stage.tris", "tris"))
	}
	text := fmt.Sprintf("%s  %d / %d", m.Label("editor.stage.triangles", "Triangles"), s.Triangles, s.SourceTriangles)
	if mode == rendering.GeometryOriginal {
		if width >= 280 {
			text += "     " + m.Label("editor.stage.meshOriginal", "Original mesh")
		}
		return text
	}
	if width >= 255 {
		text += fmt.Sprintf("     %s  %d", m.Label("editor.stage.clusters", "Clusters"), s.Clusters)
	}
	if width >= 340 {
		text += fmt.Sprintf("     %s  %d", m.Label("editor.stage.groups", "Groups"), s.Groups)
	}
	if width >= 450 {
		text += fmt.Sprintf("     %s  %d / %d", m.Label("editor.stage.pages", "Pages"), s.ResidentPages, s.TotalPages)
	}
	if width >= 560 {
		text += fmt.Sprintf("     %s  %.1f MiB", m.Label("editor.stage.resident", "Resident"), matrix.Float(s.ResidentBytes)/(1<<20))
	}
	if width >= 660 && s.PendingPages > 0 {
		text += fmt.Sprintf("     %s  %d", m.Label("editor.stage.pending", "Pending"), s.PendingPages)
	}
	return text
}

func (o *geometryOverlay) updateLegend(view *rendering.RenderView, m *localization.Messages) {
	mode, layers := view.GeometryView(), view.LayerMask()
	if mode == o.legendMode && layers == o.legendLayers && o.legendSlope == o.navigation {
		o.legend.Base().SetVisibility(o.legend.Text() != "")
		return
	}
	o.legendMode, o.legendLayers = mode, layers
	o.legendSlope = o.navigation
	type key struct {
		name  string
		color matrix.Color
	}
	var items []key
	red, green := matrix.NewColor(1, .48, .42, 1), matrix.NewColor(.49, .95, .61, 1)
	switch mode {
	case rendering.GeometryDetail:
		items = []key{{m.Label("editor.stage.depth0", "Depth 0"), red}, {m.Label("editor.stage.depth5", "Depth 5+"), matrix.NewColor(.5, .64, 1, 1)}}
	case rendering.GeometryError:
		items = []key{{m.Label("editor.stage.lowError", "Low error"), green}, {m.Label("editor.stage.highError", "High error"), red}}
	case rendering.GeometryResidency:
		items = []key{{m.Label("editor.stage.resident", "Resident"), green}, {m.Label("editor.stage.fallback", "Fallback"), matrix.NewColor(1, .58, .33, 1)}}
	case rendering.GeometryCulling:
		items = []key{{m.Label("editor.stage.visible", "Visible"), green}, {m.Label("editor.stage.culled", "Culled"), red}}
	}
	if o.collision {
		items = append(items, key{m.Label("editor.stage.collision", "Collision"), matrix.NewColor(.38, .86, 1, 1)})
	}
	if o.navigation {
		items = append(items, key{m.Label("editor.stage.slope45", "Slope preview (45°)"), matrix.NewColor(.5, .95, .7, 1)})
	}
	text := ""
	for i, k := range items {
		if i > 0 {
			text += "     "
		}
		text += k.name
	}
	o.legend.SetText(text)
	o.legend.ClearColorRanges()
	pos := 0
	for _, k := range items {
		end := pos + len([]rune(k.name))
		o.legend.ColorRange(pos, end, k.color, editor_theme.Header)
		pos = end + 5
	}
	o.legend.Base().SetVisibility(text != "")
}

func (w *StageWorkspace) updateDiagnostics(dt float64) bool {
	v := &w.stageViewport
	handled := w.handleViewInput()
	preview := w.stageView.Navigation.State().Options.Visible
	v.statsDelay -= dt
	var layers rendering.RenderLayerMask
	for kind, o := range v.geometry {
		view := w.stageView.ViewportRenderView(kind)
		if view == nil || !v.viewportVisible(kind) {
			o.releaseComparison(w)
			continue
		}
		mask := view.LayerMask() &^ (rendering.RenderLayerEditorCollision | rendering.RenderLayerEditorNavigation)
		if o.collision {
			mask |= rendering.RenderLayerEditorCollision
		}
		// The quick slope check and navigation preview share the editor
		// diagnostics layer. Only one may own its drawings at a time.
		if preview {
			o.navigation = false
		}
		if o.navigation || preview {
			mask |= rendering.RenderLayerEditorNavigation
		}
		if view.LayerMask() != mask {
			view.SetLayerMask(mask)
		}
		layers |= mask
		b, scale := v.viewportBounds(kind), w.Host.UIScale()
		if o.showStats != o.bar.Base().IsActive() {
			o.layout(b, scale, true)
			v.statsDelay = 0
		}
		if o.showStats {
			if v.statsDelay <= 0 {
				o.stats.SetText(geometryStatsText(w.Host.Messages, view.GeometryStats(), b.width/scale-112, view.GeometryView()))
			}
			if view.GeometryFrozen() {
				o.freeze.Label().SetText(w.Host.Messages.Label("editor.stage.frozen", "Frozen"))
			} else {
				o.freeze.Label().SetText(w.Host.Messages.Label("editor.stage.freeze", "Freeze"))
			}
			pos := w.Host.Window.Mouse.ScreenPosition()
			if pos.X() >= matrix.Float(b.left) && pos.X() < matrix.Float(b.left)+matrix.Float(b.width) && pos.Y() >= matrix.Float(b.top+b.height-32*scale) && pos.Y() < matrix.Float(b.top)+matrix.Float(b.height) {
				handled = true
			}
		}
		o.updateLegend(view, w.Host.Messages)
		if o.updateComparison(w, view, b, scale) {
			handled = true
		}
		caption := w.viewportLabel(kind)
		if o.compare && o.reference != nil {
			caption = w.Host.Messages.Label("editor.shaded", "Shaded") + "   |   " + viewModeLabel(w.Host.Messages, viewModeName(view.GeometryView(), view.ViewMode()))
		} else if v.layoutMode == stageViewportLayoutQuad {
			caption += "   " + viewModeLabel(w.Host.Messages, viewModeName(view.GeometryView(), view.ViewMode()))
		}
		tag := v.captions[kind]
		label := tag.label
		if v.layoutMode == stageViewportLayoutQuad && kind == v.focusedView {
			label.SetColor(editor_theme.Hot)
		} else {
			label.SetColor(matrix.ColorWhite())
		}
		if label.Text() != caption {
			label.SetText(caption)
			tag.layout(b, scale, true)
		}
	}
	if v.statsDelay <= 0 {
		v.statsDelay = .2
	}
	if preview {
		layers &^= rendering.RenderLayerEditorNavigation
	}
	v.overlays.sync(w, layers)
	return handled
}

func (w *StageWorkspace) closeDiagnostics() {
	w.hideNavigation()
	w.closeViewMenu()
	for _, o := range w.stageViewport.geometry {
		o.releaseComparison(w)
	}
	w.stageViewport.overlays.sync(w, 0)
}

func (o *geometryOverlay) hideComparison() {
	o.image.Base().Hide()
	o.divider.Base().Hide()
	o.handle.Base().Hide()
	o.dragging = false
}

func (o *geometryOverlay) releaseComparison(w *StageWorkspace) {
	if o.reference == nil {
		return
	}
	o.hideComparison()
	name := o.reference.Name()
	w.Host.RenderViews.Destroy(name)
	w.Host.RenderTargets.Destroy(name)
	o.reference = nil
}

// The shaded pass shares the visualizer's camera and target dimensions.
func (o *geometryOverlay) createComparison(w *StageWorkspace, view *rendering.RenderView) error {
	opts := view.Options()
	opts.Name += "-shaded"
	opts.ViewMode = rendering.RenderViewModeNormal
	width, height := opts.Target.Size()
	target, err := w.Host.RenderTargets.Create(rendering.RenderTargetOptions{Name: opts.Name, Width: width, Height: height, Depth: true})
	if err != nil {
		return err
	}
	opts.Target = target
	o.reference, err = w.Host.RenderViews.Create(opts)
	if err != nil {
		w.Host.RenderTargets.Destroy(opts.Name)
	}
	return err
}

func (o *geometryOverlay) updateComparison(w *StageWorkspace, view *rendering.RenderView, b stageWorkspaceUIBounds, scale float32) bool {
	if !o.compare {
		o.releaseComparison(w)
		return false
	}
	if view.GeometryView() == rendering.GeometryShaded && view.ViewMode() == rendering.RenderViewModeNormal {
		o.hideComparison()
		if o.reference != nil {
			o.reference.SetEnabled(false)
		}
		return false
	}
	if o.reference == nil {
		if err := o.createComparison(w, view); err != nil {
			slog.Error("Creating shaded comparison", "error", err)
			o.compare = false
			return false
		}
	}
	o.reference.SetEnabled(true)
	o.reference.SetCamera(view.Camera())
	o.reference.SetLayerMask(view.LayerMask())
	target := o.reference.Target()
	if target.Resize(view.Target().Size()) || target.ResizeDirty() {
		o.hideComparison()
		return false
	}
	tex, err := target.Texture(rendering.RenderTargetOutputColor)
	if err != nil {
		return false
	}
	mouse := &w.Host.Window.Mouse
	p := mouse.ScreenPosition()
	x, y := p.X()-matrix.Float(b.left), p.Y()-matrix.Float(b.top)
	h := b.height
	if o.showStats {
		h -= 32 * scale
	}
	over := w.viewMenu.page == nil && y >= 0 && y < matrix.Float(h) && matrix.Abs(x-matrix.Float(b.width*o.fraction)) < 14*matrix.Float(scale)
	if over && mouse.Pressed(hid.MouseButtonLeft) {
		o.dragging = true
	}
	consume := over || o.dragging
	if o.dragging {
		if fraction := max(.05, min(.95, x/matrix.Float(b.width))); fraction != matrix.Float(o.fraction) {
			o.fraction = float32(fraction)
			o.image.Base().SetDirty(ui.DirtyTypeScissor)
		}
		if !mouse.Down(hid.MouseButtonLeft) {
			o.dragging = false
		}
	}
	width := b.width * o.fraction
	if o.image.Base().ToPanel().Background() != tex {
		o.image.SetTexture(tex)
	}
	applyStageWorkspaceUIBounds(o.image.Base(), b, 2.5)
	applyStageWorkspaceUIBounds(o.divider.Base(), stageWorkspaceUIBounds{b.left + width - scale, b.top, 2 * scale, h}, 4)
	applyStageWorkspaceUIBounds(o.handle.Base(), stageWorkspaceUIBounds{b.left + width - 14*scale, b.top + h/2 - 14*scale, 28 * scale, 28 * scale}, 5)
	o.handle.Label().SetFontSize(12 * scale)
	o.image.Base().Show()
	o.divider.Base().Show()
	o.handle.Base().Show()
	return consume
}
