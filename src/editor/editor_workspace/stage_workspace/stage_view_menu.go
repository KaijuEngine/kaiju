package stage_workspace

import (
	"log/slog"
	"slices"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

type viewMenuRow struct{ Action, Title, Icon, Color, Heading string }

func (r viewMenuRow) Toggle() bool {
	switch r.Action {
	case "GameWide", "GameClassic", "Stats", "Freeze", "Collision", "Navigation", "stage.gamePreviewGuides":
		return true
	}
	return false
}

type viewMenuPage struct {
	ID   string
	Rows []viewMenuRow
}

func stageViewPages() []viewMenuPage {
	const tint = "" // Standard glyphs inherit the editor palette.
	stats := viewMenuRow{"Stats", "Geometry statistics", "\uE24B", tint, ""}
	main := viewMenuPage{"viewMain", []viewMenuRow{
		{"Shaded", "Shaded", "\uE40A", tint, "View mode"},
		{"Wireframe", "Wireframe", "\uE53B", tint, ""},
		{"Geometry", "Virtualized geometry", "\uE86B", tint, ""},
		{"GameWide", "Main camera  16:9", "\uE3B0", tint, "Game preview"},
		{"GameClassic", "Main camera  4:3", "\uE3B0", tint, ""},
		{"LiveGame", "Live game and HUD", "\uE5CC", tint, ""},
		{"Collision", "Collision", "\uE3E0", tint, "Overlays"},
		{"Navigation", "Navigation", "\uE55B", tint, ""},
		stats,
		{"Reset", "Reset view", "\uE042", tint, ""},
	}}
	geometry := viewMenuPage{"viewGeometry", []viewMenuRow{
		{"Back", "Virtualized geometry", "\uE5CB", tint, ""},
	}}
	for i, color := range []string{"#EF9A70", "#C39AEA", "#8CA5FF", "#F27C6E", "#57D79A", "#B1D66C"} {
		name := (rendering.GeometryClusters + rendering.GeometryViewMode(i)).String()
		geometry.Rows = append(geometry.Rows, viewMenuRow{name, name, "\uE3EC", color, ""})
	}
	geometry.Rows = append(geometry.Rows,
		viewMenuRow{"Original", "Original", "\uE53B", tint, ""},
		viewMenuRow{"Freeze", "Freeze selection", "\uE034", tint, ""}, stats)
	live := viewMenuPage{"viewLive", []viewMenuRow{
		{"Back", "Live game and HUD", "\uE5CB", tint, ""},
		{"stage.runLiveGame", "Run with live preview", "\uE037", tint, "Game"},
		{"stage.liveGamePreview", "Attach to running game", "\uE895", tint, ""},
		{"stage.gamePreviewGuides", "Safe area", "\uE3B0", tint, "Preview"},
		{"stage.copyGameCamera", "Copy camera to Stage", "\uE14D", tint, ""},
		{"stage.stopGamePreview", "Close preview", "\uE5CD", tint, ""},
	}}
	return []viewMenuPage{main, geometry, live}
}

type stageViewMenu struct {
	page           *document.Element
	rows           []*document.Element
	kind           editor_stage_view.StageViewportKind
	focus, preview *document.Element
	saved          rendering.GeometryViewMode
	savedView      rendering.RenderViewMode
}

func (w *StageWorkspace) viewElement(id string) *document.Element {
	el, _ := w.Doc.GetElementById(id)
	return el
}

func (w *StageWorkspace) initViewMenu() {
	for _, page := range w.pageData.ViewPages {
		w.viewElement(page.ID).UI.Hide()
	}
}

// Keep the menu bound to the opening pane, even when its rows overlap
// another camera in the four-view layout.
func (w *StageWorkspace) diagnosticKind() editor_stage_view.StageViewportKind {
	if w.viewMenu.page != nil {
		return w.viewMenu.kind
	}
	return w.stageViewport.focusedView
}

func (w *StageWorkspace) toggleViewMenu() {
	if w.viewMenu.page != nil {
		w.closeViewMenu()
		return
	}
	kind := w.diagnosticKind()
	view := w.stageView.ViewportRenderView(kind)
	if view == nil {
		return
	}
	w.viewMenu = stageViewMenu{kind: kind, saved: view.GeometryView(), savedView: view.ViewMode()}
	w.showViewPage("viewMain")
}

func (w *StageWorkspace) showViewPage(id string) {
	m := &w.viewMenu
	if m.page != nil {
		w.restorePreview()
		m.page.UI.Hide()
	}
	m.page = w.viewElement(id)
	m.rows = w.Doc.GetElementsByGroup(id)
	m.focus = nil
	m.page.UI.Show()
	w.viewElement("modeCamera").InnerLabel().SetText(m.kind.Label())
	w.styleViewMenu()
}

func (w *StageWorkspace) closeViewMenu() {
	m := &w.viewMenu
	if m.page == nil {
		return
	}
	w.restorePreview()
	m.page.UI.Hide()
	*m = stageViewMenu{}
}

func viewModeName(mode rendering.GeometryViewMode, view rendering.RenderViewMode) string {
	if view == rendering.RenderViewModeWireframe {
		return "Wireframe"
	}
	return mode.String()
}

func (w *StageWorkspace) updateViewToolbar(active func(*document.Element, bool)) {
	kind := w.diagnosticKind()
	view := w.stageView.ViewportRenderView(kind)
	if view == nil {
		return
	}
	o := w.stageViewport.geometry[kind]
	mode, vm := view.GeometryView(), view.ViewMode()
	if w.viewMenu.page != nil {
		mode, vm = w.viewMenu.saved, w.viewMenu.savedView
	}
	name := viewModeName(mode, vm)
	glyph := "\uE86B"
	switch name {
	case "Shaded":
		glyph = "\uE40A"
	case "Wireframe":
		glyph = "\uE53B"
	}
	if view.GeometryFrozen() {
		glyph = "\uE034"
	}
	w.viewElement("modeName").InnerLabel().SetText(name)
	w.viewElement("modeGlyph").InnerLabel().SetText(glyph)
	trigger := w.viewElement("stageViewMode")
	on := name != "Shaded" || w.viewMenu.page != nil || o.collision || o.navigation || view.GeometryFrozen()
	if on != trigger.HasClass("active") {
		if on {
			w.Doc.SetElementClasses(trigger, "active")
		} else {
			w.Doc.SetElementClasses(trigger)
		}
	}
	compare := w.viewElement("stageCompare")
	active(compare, o.compare)
	if compare.HasClass("muted") != (name == "Shaded") {
		if name == "Shaded" {
			w.Doc.SetElementClasses(compare, "icon", "muted")
		} else {
			w.Doc.SetElementClasses(compare, "icon")
		}
	}
}

func (w *StageWorkspace) styleViewMenu() {
	m := &w.viewMenu
	if m.page == nil {
		return
	}
	view := w.stageView.ViewportRenderView(m.kind)
	if view == nil {
		w.closeViewMenu()
		return
	}
	o := w.stageViewport.geometry[m.kind]
	selected := viewModeName(m.saved, m.savedView)
	classes := []string{"viewMenu"}
	if w.hideDetails || w.maximized {
		classes = append(classes, "noDetails")
	}
	w.Doc.SetElementClassesWithoutApply(m.page, classes...)
	pw, _ := w.stageView.CameraPreviewSize()
	toggles := map[string]bool{"GameWide": pw == 1280, "GameClassic": pw == 1024, "Stats": o.showStats, "Freeze": view.GeometryFrozen(), "Collision": o.collision, "Navigation": o.navigation}
	toggles["stage.gamePreviewGuides"] = w.live.guides
	for _, row := range m.rows {
		key := row.Attribute("data-action")
		classes := []string{"viewRow"}
		mark := " "
		switch key {
		case "Geometry":
			mark = "\uE5CC"
			if m.saved != rendering.GeometryShaded && m.savedView == rendering.RenderViewModeNormal {
				classes = append(classes, "chosen")
			}
		case "LiveGame":
			mark = "\uE5CC"
			if w.live.frames != nil || w.live.wait != nil {
				classes = append(classes, "chosen")
			}
		default:
			if key == selected {
				mark = "\uE5CA"
				classes = append(classes, "chosen")
			}
		}
		if row == m.focus {
			classes = append(classes, "focus")
		}
		if enabled, ok := toggles[key]; ok {
			if enabled {
				classes = append(classes, "enabled")
			}
		} else {
			w.viewElement(row.Attribute("id") + "-mark").InnerLabel().SetText(mark)
		}
		w.Doc.SetElementClassesWithoutApply(row, classes...)
	}
	w.Doc.ApplyStyles()
}

func (w *StageWorkspace) restorePreview() {
	m := &w.viewMenu
	if m.preview == nil {
		return
	}
	if view := w.stageView.ViewportRenderView(m.kind); view != nil {
		view.SetViewMode(m.savedView)
		view.SetGeometryView(m.saved)
	}
	m.preview = nil
}

func (w *StageWorkspace) leaveView(row *document.Element) {
	if w.viewMenu.preview == row {
		w.restorePreview()
	}
}

func (w *StageWorkspace) previewView(row *document.Element) {
	m := &w.viewMenu
	if m.page == nil || !slices.Contains(m.rows, row) {
		return
	}
	w.restorePreview()
	view := w.stageView.ViewportRenderView(m.kind)
	if view == nil {
		return
	}
	key := row.Attribute("data-action")
	if key == "Wireframe" {
		view.SetViewMode(rendering.RenderViewModeWireframe)
		view.SetGeometryView(rendering.GeometryShaded)
		m.preview = row
		return
	}
	for mode := rendering.GeometryShaded; mode <= rendering.GeometryOriginal; mode++ {
		if mode.String() == key {
			view.SetViewMode(rendering.RenderViewModeNormal)
			view.SetGeometryView(mode)
			m.preview = row
			return
		}
	}
}

func (w *StageWorkspace) viewAction(row *document.Element) {
	m := &w.viewMenu
	if m.page == nil || !slices.Contains(m.rows, row) {
		return
	}
	view := w.stageView.ViewportRenderView(m.kind)
	if view == nil {
		w.closeViewMenu()
		return
	}
	o := w.stageViewport.geometry[m.kind]
	w.restorePreview()
	switch row.Attribute("data-action") {
	case "LiveGame":
		w.showViewPage("viewLive")
		return
	case "stage.runLiveGame", "stage.liveGamePreview", "stage.stopGamePreview", "stage.gamePreviewGuides", "stage.copyGameCamera":
		id := editor_action.ActionID(row.Attribute("data-action"))
		w.closeViewMenu()
		w.ed.Actions().Run(editor_action.Request{ID: id, Source: editor_action.SourceMenu})
		return
	case "Geometry":
		w.showViewPage("viewGeometry")
		return
	case "Back":
		w.showViewPage("viewMain")
		return
	case "Stats":
		o.showStats = !o.showStats
	case "Freeze":
		view.SetGeometryFrozen(!view.GeometryFrozen())
	case "Collision":
		o.collision = !o.collision
	case "Navigation":
		o.navigation = !o.navigation
	case "GameWide", "GameClassic":
		width, height := 1280, 720
		if row.Attribute("data-action") == "GameClassic" {
			width, height = 1024, 768
		}
		if current, _ := w.stageView.CameraPreviewSize(); current == width {
			width, height = 0, 0
		}
		if !w.stageView.PinCameraPreview(width, height) {
			slog.Warn("Set IsMainCamera on a Stage camera to pin a game preview")
		}
		w.closeViewMenu()
	case "Reset":
		w.StopLiveGame()
		w.stageView.PinCameraPreview(0, 0)
		o.showStats, o.collision, o.navigation, o.compare = false, false, false, false
		o.fraction = .5
		view.SetGeometryFrozen(false)
		view.SetGeometryView(rendering.GeometryShaded)
		view.SetViewMode(rendering.RenderViewModeNormal)
		if !w.stageView.IsGridVisible() {
			w.setGridVisible(true)
		}
		w.closeViewMenu()
	default:
		w.previewView(row)
		m.preview = nil // commit the preview
		if view.GeometryView() == rendering.GeometryShaded && view.ViewMode() == rendering.RenderViewModeNormal {
			o.compare = false
		}
		w.closeViewMenu()
	}
	w.stageViewport.statsDelay = 0
	w.styleViewMenu()
}

func (w *StageWorkspace) toggleCompare() {
	kind := w.diagnosticKind()
	w.closeViewMenu()
	view := w.stageView.ViewportRenderView(kind)
	if view != nil && (view.GeometryView() != rendering.GeometryShaded || view.ViewMode() != rendering.RenderViewModeNormal) {
		o := w.stageViewport.geometry[kind]
		o.compare = !o.compare
	}
}

func (w *StageWorkspace) overViewControl(el *document.Element) bool {
	if !elementIsActive(el) {
		return false
	}
	win := w.Host.Window
	p := win.Mouse.ScreenPosition()
	pos, size := el.UI.Entity().Transform.WorldPosition(), el.UI.Layout().PixelSize()
	return matrix.Abs(p.X()-float32(win.Width())/2-pos.X()) <= size.X()/2 &&
		matrix.Abs(p.Y()-float32(win.Height())/2+pos.Y()) <= size.Y()/2
}

func (w *StageWorkspace) handleViewInput() bool {
	m := &w.viewMenu
	win := w.Host.Window
	kb := &win.Keyboard
	if m.page != nil && (win.Mouse.Pressed(hid.MouseButtonLeft) || win.Mouse.Pressed(hid.MouseButtonRight)) &&
		!w.overViewControl(m.page) && !w.overViewControl(w.viewElement("stageViewMode")) {
		w.closeViewMenu()
		return true
	}
	// Moving to the toolbar can cross other panes. Track the last click
	// independently of the hovered camera used by navigation tools.
	if m.page == nil && w.stageViewport.layoutMode == stageViewportLayoutQuad &&
		(win.Mouse.Pressed(hid.MouseButtonLeft) || win.Mouse.Pressed(hid.MouseButtonRight) || win.Mouse.Pressed(hid.MouseButtonMiddle) || kb.HasShift() && kb.KeyDown(hid.KeyboardKeyV)) {
		if kind, ok := w.stageView.HoveredViewportKind(); ok {
			w.stageViewport.focusedView = kind
		}
	}
	if w.IsFocusedOnInput() || kb.HasCtrlOrMeta() || kb.HasAlt() || w.stageView.IsFlyCameraInputActive() {
		return m.page != nil
	}
	kind := w.diagnosticKind()
	o := w.stageViewport.geometry[kind]
	switch {
	case kb.HasShift() && kb.KeyDown(hid.KeyboardKeyV):
		w.toggleViewMenu()
	case kb.HasShift() && kb.KeyDown(hid.KeyboardKeyC):
		w.toggleCompare()
	case !kb.HasShift() && kb.KeyDown(hid.KeyboardKeyS):
		o.showStats = !o.showStats
		w.stageViewport.statsDelay = 0
		w.styleViewMenu()
	case kb.KeyDown(hid.KeyboardKeyEscape) || m.page != nil && kb.KeyDown(hid.KeyboardKeyLeft):
		if m.page == w.viewElement("viewGeometry") || m.page == w.viewElement("viewLive") {
			w.showViewPage("viewMain")
		} else if m.page != nil {
			w.closeViewMenu()
		} else if o.compare {
			o.compare = false
		} else {
			return false
		}
	case m.page == nil:
		return false
	case kb.KeyDown(hid.KeyboardKeyEnter) || kb.KeyDown(hid.KeyboardKeySpace):
		if m.focus != nil {
			w.viewAction(m.focus)
		}
	case kb.KeyDown(hid.KeyboardKeyRight) && m.page == w.viewElement("viewMain"):
		if m.focus != nil && m.focus.Attribute("data-action") == "LiveGame" {
			w.showViewPage("viewLive")
		} else {
			w.showViewPage("viewGeometry")
		}
	default:
		i, n := slices.Index(m.rows, m.focus), len(m.rows)
		switch {
		case kb.KeyDown(hid.KeyboardKeyHome):
			i = 0
		case kb.KeyDown(hid.KeyboardKeyEnd):
			i = n - 1
		case kb.KeyDown(hid.KeyboardKeyDown):
			i = (i + 1) % n
		case kb.KeyDown(hid.KeyboardKeyUp):
			i = (max(i, 0) + n - 1) % n
		default:
			return true
		}
		m.focus = m.rows[i]
		w.previewView(m.focus)
		w.styleViewMenu()
	}
	return true
}
