package stage_workspace

import (
	"slices"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

type viewMenuRow struct{ Action, Title, Icon, Color, Heading, Help string }

func (r viewMenuRow) Toggle() bool {
	switch r.Action {
	case "GameWide", "GameClassic", "GamePortrait", "Stats", "Freeze", "Collision", "Navigation", "stage.gamePreviewGuides":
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
	stats := viewMenuRow{"Stats", "Geometry statistics", "\uE24B", tint, "", "Show geometry statistics for this viewport, including triangle counts and streaming activity."}
	main := viewMenuPage{"viewMain", []viewMenuRow{
		{"Shaded", "Shaded", "\uE40A", tint, "View mode", "Draw surfaces with their materials and lighting. Hover to preview and click to keep this view."},
		{"Wireframe", "Wireframe", "\uE53B", tint, "", "Show mesh triangle edges in place of filled surfaces. Hover to preview and click to keep this view."},
		{"Diagnostic2D", "2D diagnostics", "\uE24B", tint, "", "Inspect this pane's order, overlap, geometry, collision, textures and lighting."},
		{"Geometry", "Virtualized geometry", "\uE86B", tint, "", "Inspect how virtualized meshes are divided, streamed and selected for drawing."},
		{"GameWide", "Pin preview  16:9", "\uE3B0", tint, "Game preview", "Pin the game camera preview at 1280 by 720. Choose again to unpin it."},
		{"GameClassic", "Pin preview  4:3", "\uE3B0", tint, "", "Pin the game camera preview at 1024 by 768. Choose again to unpin it."},
		{"GamePortrait", "Pin preview  9:16", "\uE3B0", tint, "", "Pin the game camera preview at 720 by 1280. Choose again to unpin it."},
		{"LiveGame", "Live game and HUD", "\uE5CC", tint, "", "Open controls for previewing the running game and its HUD in Stage."},
		{"Collision", "Collision", "\uE3E0", tint, "Overlays", "Overlay physics collision shapes to compare them with visible meshes."},
		{"Navigation", "Navigation", "\uE55B", tint, "", "Highlight upward-facing mesh surfaces within 45 degrees of horizontal. This slope preview does not check reachability."},
		stats,
		{"Reset", "Reset view", "\uE042", tint, "", "Restore shaded view and the grid, clear diagnostic overlays and comparison, unfreeze geometry and close game previews."},
	}}
	geometry := viewMenuPage{"viewGeometry", []viewMenuRow{
		{"Back", "Virtualized geometry", "\uE5CB", tint, "", "Return to the main view menu without changing the current view."},
	}}
	for i, mode := range []struct{ color, help string }{
		{"#EF9A70", "Give each selected triangle cluster a distinct color to show cluster boundaries."},
		{"#C39AEA", "Color clusters in the same geometry group alike to show group boundaries."},
		{"#8CA5FF", "Show hierarchy depth. Shallow levels are red and deeper levels shift toward blue."},
		{"#F27C6E", "Show projected geometric error relative to the pixel error budget. Larger errors shift from green toward red."},
		{"#57D79A", "Mark groups that exceed the requested pixel error in red and those within budget in green."},
		{"#B1D66C", "Show the visibility test for geometry groups. Green groups pass and red groups fail."},
	} {
		name := (rendering.GeometryClusters + rendering.GeometryViewMode(i)).String()
		geometry.Rows = append(geometry.Rows, viewMenuRow{name, name, "\uE3EC", mode.color, "", mode.help})
	}
	geometry.Rows = append(geometry.Rows,
		viewMenuRow{"Original", "Original", "\uE53B", tint, "", "Show original mesh geometry instead of the virtualized level of detail."},
		viewMenuRow{"Freeze", "Freeze selection", "\uE034", tint, "", "Hold the current virtual geometry selection while moving the camera to inspect it."}, stats)
	live := viewMenuPage{"viewLive", []viewMenuRow{
		{"Back", "Live game and HUD", "\uE5CB", tint, "", "Return to the main view menu without changing the current view."},
		{"stage.runLiveGame", "Run with live preview", "\uE037", tint, "Game", "Launch the game with a live preview of its camera and HUD inside Stage."},
		{"stage.liveGamePreview", "Attach to running game", "\uE895", tint, "", "Connect the preview to a running game that is sending live frames."},
		{"stage.gamePreviewGuides", "Safe area", "\uE3B0", tint, "Preview", "Overlay safe area guides on the game preview to check HUD margins."},
		{"stage.copyGameCamera", "Copy camera to Stage", "\uE14D", tint, "", "Match the Stage view to the camera pose from the running game."},
		{"stage.stopGamePreview", "Close preview", "\uE5CD", tint, "", "Close the live preview and return to the Stage viewport."},
	}}
	flat := viewMenuPage{"view2D", []viewMenuRow{
		{"Back", "2D diagnostics", "\uE5CB", tint, "", "Return to the main view menu."},
		{"off", "Off", "\uE042", tint, "Overlay", "Hide 2D diagnostics without changing the camera."},
	}}
	flat.Rows = append(flat.Rows, diagnosticModes...)
	return []viewMenuPage{main, geometry, live, flat}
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
	if id == "viewMain" {
		is2D := w.stageView.ViewportLabel(m.kind) == "2D"
		row := w.viewElement("viewMain-Diagnostic2D")
		row.UI.SetVisibility(is2D)
		if !is2D {
			m.rows = slices.DeleteFunc(slices.Clone(m.rows), func(e *document.Element) bool { return e == row })
		}
	}
	m.focus = nil
	m.page.UI.Show()
	w.viewElement("modeCamera").InnerLabel().SetText(w.stageView.ViewportLabel(m.kind))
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
	shaded := name == "Shaded"
	if kind == w.diagnostic.pane && w.diagnostic.mode != "" {
		name = diagnosticTitle(w.diagnostic.mode)
	}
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
	if compare.HasClass("muted") != shaded {
		if shaded {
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
	if m.page == w.viewElement("view2D") {
		selected = "off"
		if m.kind == w.diagnostic.pane && w.diagnostic.mode != "" {
			selected = w.diagnostic.mode
		}
	}
	classes := []string{"viewMenu"}
	if w.hideDetails || w.maximized {
		classes = append(classes, "noDetails")
	}
	w.Doc.SetElementClassesWithoutApply(m.page, classes...)
	pw, ph := w.stageView.CameraPreviewSize()
	toggles := map[string]bool{"GameWide": pw == 1280 && ph == 720, "GameClassic": pw == 1024 && ph == 768, "Stats": o.showStats, "Freeze": view.GeometryFrozen(), "Collision": o.collision, "Navigation": o.navigation}
	toggles["stage.gamePreviewGuides"] = w.live.guides
	toggles["GamePortrait"] = pw == 720 && ph == 1280
	for _, row := range m.rows {
		key := row.Attribute("data-action")
		classes := []string{"viewRow"}
		mark := " "
		switch key {
		case "Diagnostic2D":
			mark = "\uE5CC"
			if m.kind == w.diagnostic.pane && w.diagnostic.mode != "" {
				classes = append(classes, "chosen")
			}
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
	action := row.Attribute("data-action")
	if m.page == w.viewElement("view2D") && action != "Back" {
		if w.setDiagnostic(m.kind, action) == nil {
			w.closeViewMenu()
		}
		return
	}
	switch action {
	case "Diagnostic2D":
		w.showViewPage("view2D")
		return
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
	case "GameWide", "GameClassic", "GamePortrait":
		width, height := 1280, 720
		if row.Attribute("data-action") == "GameClassic" {
			width, height = 1024, 768
		} else if row.Attribute("data-action") == "GamePortrait" {
			width, height = 720, 1280
		}
		if pw, ph := w.stageView.CameraPreviewSize(); pw == width && ph == height {
			width, height = 0, 0
		}
		w.stageView.PinCameraPreview(width, height)
		w.closeViewMenu()
	case "Reset":
		w.diagnostic.stop()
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
		w.diagnostic.stop()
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
		if m.page == w.viewElement("viewGeometry") || m.page == w.viewElement("viewLive") || m.page == w.viewElement("view2D") {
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
		if m.focus != nil && m.focus.Attribute("data-action") == "Diagnostic2D" {
			w.showViewPage("view2D")
		} else if m.focus != nil && m.focus.Attribute("data-action") == "LiveGame" {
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
