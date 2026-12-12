package stage_workspace

import (
	"fmt"
	"log/slog"

	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

// Like the viewport image and its camera label, these controls are positioned
// relative to each pane so they follow panel resizing and quad/single layout.
type geometryOverlay struct {
	button    *ui.Button
	stats     *ui.Label
	showStats bool
}

func newGeometryOverlay(w *StageWorkspace, kind editor_stage_view.StageViewportKind) *geometryOverlay {
	o := &geometryOverlay{
		button: w.UiMan.Add().ToButton(),
		stats:  w.UiMan.Add().ToLabel(),
	}
	o.button.Init(nil, "Virtualized Geometry")
	o.button.Base().ToPanel().DontFitContent()
	o.button.SetColor(matrix.NewColor(.16, .16, .16, 1))
	o.button.Label().SetColor(matrix.ColorWhite())
	o.button.Label().SetWrap(false)
	o.button.Base().AddEvent(ui.EventTypeClick, func() {
		view := w.stageView.ViewportRenderView(kind)
		if view == nil {
			return
		}
		w.ed.BlurInterface()
		if _, err := context_menu.Show(w.Host, o.options(view), w.Host.Window.Cursor.ScreenPosition(), w.ed.FocusInterface); err != nil {
			slog.Error("Opening Virtualized Geometry menu", "error", err)
		}
	})
	o.stats.Init("")
	o.stats.SetBGColor(matrix.NewColor(.12, .12, .12, 1))
	o.stats.SetWrap(false)
	return o
}

func (o *geometryOverlay) layout(bounds stageWorkspaceUIBounds, scale float32, visible bool) {
	inset := stageViewportLabelInset * scale
	width := min(162*scale, bounds.width-2*inset)
	visible = visible && width > 0
	o.button.Base().SetVisibility(visible)
	o.stats.Base().SetVisibility(visible && o.showStats)
	if !visible {
		return
	}
	// Keep the menu clear of the centered 2D/3D toggle on narrower panes.
	top := bounds.top + inset
	if bounds.width < 380*scale {
		top += 24 * scale
	}
	o.button.Label().SetFontSize(11 * scale)
	applyStageWorkspaceUIBounds(o.button.Base(), stageWorkspaceUIBounds{
		left: bounds.left + bounds.width - inset - width, top: top, width: width, height: 22 * scale,
	}, 4)
	o.stats.SetFontSize(11 * scale)
	applyStageWorkspaceUIBounds(o.stats.Base(), stageWorkspaceUIBounds{
		left: bounds.left + inset, top: top + 26*scale, width: bounds.width - 2*inset, height: 66 * scale,
	}, 4)
}

func (o *geometryOverlay) options(view *rendering.RenderView) []context_menu.ContextMenuOption {
	var options []context_menu.ContextMenuOption
	for _, mode := range []rendering.GeometryViewMode{
		rendering.GeometryShaded, rendering.GeometryClusters, rendering.GeometryGroups,
		rendering.GeometryDetail, rendering.GeometryError, rendering.GeometryResidency,
		rendering.GeometryCulling, rendering.GeometryOriginal,
	} {
		name := mode.String()
		if view.GeometryView() == mode {
			name += " (active)"
		}
		options = append(options, context_menu.ContextMenuOption{Label: name, Call: func() {
			view.SetGeometryView(mode)
			o.update(view)
		}})
	}
	freeze, stats := "Freeze selection", "Show statistics"
	if view.GeometryFrozen() {
		freeze = "Resume selection"
	}
	if o.showStats {
		stats = "Hide statistics"
	}
	return append(options,
		context_menu.ContextMenuOption{Label: freeze, Call: func() {
			view.SetGeometryFrozen(!view.GeometryFrozen())
			o.update(view)
		}},
		context_menu.ContextMenuOption{Label: stats, Call: func() {
			o.showStats = !o.showStats
			o.stats.Base().SetVisibility(o.showStats)
			o.update(view)
		}},
	)
}

func (v *stageWorkspaceStageViewport) updateGeometry(w *StageWorkspace, dt float64) {
	v.statsDelay -= dt
	if v.statsDelay > 0 {
		return
	}
	v.statsDelay = .2
	for kind, overlay := range v.geometry {
		if view := w.stageView.ViewportRenderView(kind); view != nil {
			overlay.update(view)
		}
	}
}

func (o *geometryOverlay) update(view *rendering.RenderView) {
	name := "Virtualized Geometry"
	if mode := view.GeometryView(); mode != rendering.GeometryShaded || view.GeometryFrozen() {
		name = mode.String()
		if view.GeometryFrozen() {
			name += " (frozen)"
		}
	}
	o.button.Label().SetText(name)
	if o.showStats {
		o.stats.SetText(geometryStatsText(view.GeometryStats()))
	}
}

func geometryStatsText(s rendering.GeometryStats) string {
	if s.SourceTriangles == 0 {
		return "No Virtualized Geometry in view"
	}
	return fmt.Sprintf("Triangles %d / %d\nClusters %d   Groups %d\nPages %d / %d   Pending %d\nResident %.1f MiB",
		s.Triangles, s.SourceTriangles, s.Clusters, s.Groups, s.ResidentPages, s.TotalPages,
		s.PendingPages, matrix.Float(s.ResidentBytes)/(1<<20))
}
