package stage_workspace

import (
	"cmp"
	"fmt"
	"slices"

	"kaijuengine.com/editor/editor_action"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine/display"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/localization"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
)

type viewMenuRow struct{ Action, Title, Icon, Color, Heading, Help string }

func (r viewMenuRow) Toggle() bool {
	switch r.Action {
	case "PinPreset", "GameWide", "GameClassic", "Stats", "Freeze", "Collision", "Navigation", "stage.gamePreviewGuides":
		return true
	}
	return false
}

type viewMenuPage struct {
	ID   string
	Rows []viewMenuRow
}

func viewModeLabel(m *localization.Messages, name string) string {
	switch name {
	case "Shaded":
		return m.Label("editor.shaded", "Shaded")
	case "Wireframe":
		return m.Label("editor.stage.wire", "Wireframe")
	case "Original":
		return m.Label("editor.stage.original", "Original")
	case "Clusters":
		return m.Label("editor.stage.clusters", "Clusters")
	case "Groups":
		return m.Label("editor.stage.groups", "Groups")
	case "Detail":
		return m.Label("editor.stage.detail", "Detail")
	case "Error":
		return m.Label("editor.stage.error", "Error")
	case "Residency":
		return m.Label("editor.stage.residency", "Residency")
	case "Culling":
		return m.Label("editor.stage.culling", "Culling")
	}
	return name
}
func stageViewPages(m *localization.Messages) []viewMenuPage {
	const tint = "" // Standard glyphs inherit the editor palette.
	stats := viewMenuRow{"Stats", m.Label("editor.stage.stats", "Geometry statistics"), "\uE24B", tint, "", m.Label("editor.stage.statsHelp", "Show geometry statistics for this viewport, including triangle counts and streaming activity.")}
	main := viewMenuPage{"viewMain", []viewMenuRow{
		{"Shaded", m.Label("editor.shaded", "Shaded"), "\uE40A", tint, m.Label("editor.stage.viewMode", "View mode"), m.Label("editor.stage.shadedHelp", "Draw surfaces with their materials and lighting. Hover to preview and click to keep this view.")},
		{"Wireframe", m.Label("editor.stage.wire", "Wireframe"), "\uE53B", tint, "", m.Label("editor.stage.wireHelp", "Show mesh triangle edges in place of filled surfaces. Hover to preview and click to keep this view.")},
		{"Geometry", m.Label("editor.stage.geometry", "Virtualized geometry"), "\uE86B", tint, "", m.Label("editor.stage.geometryHelp", "Inspect how virtualized meshes are divided, streamed and selected for drawing.")},
		{"PinPreset", m.Label("editor.stage.pin", "Pin preview"), "\uE3B0", tint, m.Label("editor.stage.gamePreview", "Game preview"), m.Label("editor.stage.pinHelp", "Pin the main camera at the active Stage or project aspect ratio. Choose again to unpin.")},
		{"GamePresets", m.Label("editor.stage.presets", "Project previews"), "\uE5CC", tint, "", m.Label("editor.stage.presetsHelp", "Choose shared and Stage preview presets or test a fixed size.")},
		{"LiveGame", m.Label("editor.stage.live", "Live game and HUD"), "\uE5CC", tint, "", m.Label("editor.stage.liveHelp", "Open controls for previewing the running game and its HUD in Stage.")},
		{"Collision", m.Label("editor.stage.collision", "Collision"), "\uE3E0", tint, m.Label("editor.stage.overlays", "Overlays"), m.Label("editor.stage.collisionHelp", "Overlay physics collision shapes to compare them with visible meshes.")},
		{"NavigationTools", m.Label("editor.stage.navigationTools", "Navigation tools"), "\uE55B", tint, "", m.Label("editor.stage.navigationHelp", "Bake navigation, inspect cuts and probe paths across the Stage.")},
		{"Navigation", m.Label("editor.stage.slope", "Slope preview"), "\uE3F7", tint, "", m.Label("editor.stage.slopeHelp", "Highlight upward-facing mesh surfaces within 45 degrees of horizontal. This slope preview does not check reachability.")},
		stats,
		{"Reset", m.Label("editor.stage.resetView", "Reset view"), "\uE042", tint, "", m.Label("editor.stage.resetViewHelp", "Restore shaded view and the grid, clear diagnostic overlays and comparison, unfreeze geometry and close game previews.")},
	}}
	geometry := viewMenuPage{"viewGeometry", []viewMenuRow{
		{"Back", m.Label("editor.stage.geometry", "Virtualized geometry"), "\uE5CB", tint, "", m.Label("editor.stage.backHelp", "Return to the main view menu without changing the current view.")},
	}}
	for i, mode := range []struct{ color, help string }{
		{"#EF9A70", m.Label("editor.stage.clustersHelp", "Give each selected triangle cluster a distinct color to show cluster boundaries.")},
		{"#C39AEA", m.Label("editor.stage.groupsHelp", "Color clusters in the same geometry group alike to show group boundaries.")},
		{"#8CA5FF", m.Label("editor.stage.detailHelp", "Show hierarchy depth. Shallow levels are red and deeper levels shift toward blue.")},
		{"#F27C6E", m.Label("editor.stage.errorHelp", "Show projected geometric error relative to the pixel error budget. Larger errors shift from green toward red.")},
		{"#57D79A", m.Label("editor.stage.residencyHelp", "Mark groups that exceed the requested pixel error in red and those within budget in green.")},
		{"#B1D66C", m.Label("editor.stage.cullingHelp", "Show the visibility test for geometry groups. Green groups pass and red groups fail.")},
	} {
		name := (rendering.GeometryClusters + rendering.GeometryViewMode(i)).String()
		geometry.Rows = append(geometry.Rows, viewMenuRow{name, viewModeLabel(m, name), "\uE3EC", mode.color, "", mode.help})
	}
	geometry.Rows = append(geometry.Rows,
		viewMenuRow{"Original", m.Label("editor.stage.original", "Original"), "\uE53B", tint, "", m.Label("editor.stage.originalHelp", "Show original mesh geometry instead of the virtualized level of detail.")},
		viewMenuRow{"Freeze", m.Label("editor.stage.freezeSelection", "Freeze selection"), "\uE034", tint, "", m.Label("editor.stage.freezeHelp", "Hold the current virtual geometry selection while moving the camera to inspect it.")}, stats)
	live := viewMenuPage{"viewLive", []viewMenuRow{
		{"Back", m.Label("editor.stage.live", "Live game and HUD"), "\uE5CB", tint, "", m.Label("editor.stage.backHelp", "Return to the main view menu without changing the current view.")},
		{"stage.runLiveGame", m.Label("editor.stage.runLive", "Run with live preview"), "\uE037", tint, m.Label("editor.stage.game", "Game"), m.Label("editor.stage.runLiveHelp", "Launch the game with a live preview of its camera and HUD inside Stage.")},
		{"stage.liveGamePreview", m.Label("editor.stage.attachGame", "Attach to running game"), "\uE895", tint, "", m.Label("editor.stage.attachHelp", "Connect the preview to a running game that is sending live frames.")},
		{"stage.gamePreviewGuides", m.Label("editor.stage.safe", "Safe area"), "\uE3B0", tint, m.Label("editor.stage.preview", "Preview"), m.Label("editor.stage.safeHelp", "Overlay safe area guides on the game preview to check HUD margins.")},
		{"stage.copyGameCamera", m.Label("editor.stage.copyCamera", "Copy camera to Stage"), "\uE14D", tint, "", m.Label("editor.stage.copyCameraHelp", "Match the Stage view to the camera pose from the running game.")},
		{"stage.stopGamePreview", m.Label("editor.stage.closePreview", "Close preview"), "\uE5CD", tint, "", m.Label("editor.stage.closePreviewHelp", "Close the live preview and return to the Stage viewport.")},
	}}
	presets := viewMenuPage{"viewPresets", []viewMenuRow{
		{"Back", m.Label("editor.stage.presets", "Project previews"), "\uE5CB", tint, "", m.Label("editor.stage.returnView", "Return to view mode.")},
		{"SharedPreset", m.Label("editor.stage.shared", "Shared"), "\uE3B0", tint, m.Label("editor.stage.nextPreset", "Next preset"), m.Label("editor.stage.sharedHelp", "Cycle shared preview presets. Add named ratios in Project Settings under Display.")},
		{"StagePreset", m.Label("editor.stage.stageOnly", "Stage only"), "\uE3B0", tint, "", m.Label("editor.stage.stageOnlyHelp", "Override this workspace only. Cycle back to Shared to clear.")},
		{"GameWide", "16:9", "\uE3B0", tint, m.Label("editor.stage.testSizes", "Fixed test sizes"), m.Label("editor.stage.wide", "Pin the game camera preview at 1280 by 720. Choose again to unpin it.")},
		{"GameClassic", "4:3", "\uE3B0", tint, "", m.Label("editor.stage.classic", "Pin the game camera preview at 1024 by 768. Choose again to unpin it.")},
	}}

	return []viewMenuPage{main, geometry, live, presets}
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
	w.NavigationPanel.show(false)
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
	w.viewElement("modeCamera").InnerLabel().SetText(w.viewportLabel(m.kind))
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
	caption := viewModeLabel(w.Host.Messages, name)
	w.viewElement("modeName").InnerLabel().SetText(caption)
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

func previewPinTitle(ratio display.Size, m *localization.Messages) string {
	title := m.Label("editor.stage.pin", "Pin preview")
	if !ratio.Valid() {
		return title + "  16:9"
	}
	a, b := ratio.Width, ratio.Height
	for b != 0 {
		a, b = b, a%b
	}
	return fmt.Sprintf("%s  %d:%d", title, ratio.Width/a, ratio.Height/a)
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
	pw, ph := w.stageView.CameraPreviewSize()
	projectPin := w.stageView.ProjectPreviewPinned()
	toggles := map[string]bool{"PinPreset": projectPin, "GameWide": !projectPin && pw == 1280 && ph == 720, "GameClassic": !projectPin && pw == 1024 && ph == 768, "Stats": o.showStats, "Freeze": view.GeometryFrozen(), "Collision": o.collision, "Navigation": o.navigation}
	toggles["stage.gamePreviewGuides"] = w.live.guides
	for _, row := range m.rows {
		key := row.Attribute("data-action")
		classes := []string{"viewRow"}
		mark := " "
		switch key {
		case "SharedPreset", "StagePreset", "PinPreset":
			p := w.ed.Project()
			title := previewPinTitle(p.PreviewRatio(&p.Preview.Stage), w.Host.Messages)
			if key == "SharedPreset" {
				title = w.Host.Messages.Label("editor.stage.shared", "Shared") + " · " + cmp.Or(p.Preview.Shared, w.Host.Messages.Label("editor.project", "Project"))
			} else if key == "StagePreset" {
				title = w.Host.Messages.Label("editor.stage", "Stage") + " · " + cmp.Or(p.Preview.Stage, w.Host.Messages.Label("editor.stage.shared", "Shared"))
			}
			w.viewElement(row.Attribute("id") + "-text").InnerLabel().SetText(title)
		case "GamePresets":
			mark = "\uE5CC"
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
	case "GamePresets":
		w.showViewPage("viewPresets")
		return
	case "PinPreset":
		p := w.ed.Project()
		width, height := p.PreviewSize(&p.Preview.Stage)
		if width == 0 {
			width, height = 1280, 720
		}
		if w.stageView.ProjectPreviewPinned() {
			width, height = 0, 0
		}
		w.stageView.PinProjectPreview(width, height)
		w.closeViewMenu()
		return
	case "SharedPreset", "StagePreset":
		p := w.ed.Project()
		choice := &p.Preview.Shared
		if row.Attribute("data-action") == "StagePreset" {
			choice = &p.Preview.Stage
		}
		*choice = p.NextPreview(*choice)
		w.styleViewMenu()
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
	case "NavigationTools":
		w.toggleNavigation()
		return
	case "Navigation":
		w.hideNavigation()
		o.navigation = !o.navigation
	case "GameWide", "GameClassic":
		width, height := 1280, 720
		if row.Attribute("data-action") == "GameClassic" {
			width, height = 1024, 768
		}
		if pw, ph := w.stageView.CameraPreviewSize(); !w.stageView.ProjectPreviewPinned() && pw == width && ph == height {
			width, height = 0, 0
		}
		w.stageView.PinCameraPreview(width, height)
		w.closeViewMenu()
	case "Reset":
		w.hideNavigation()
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
	p := win.NavigationPosition()
	pos, size := el.UI.Entity().Transform.WorldPosition(), el.UI.Layout().PixelSize()
	return matrix.Abs(p.X()-matrix.Float(win.Width())/2-pos.X()) <= size.X()/2 &&
		matrix.Abs(p.Y()-matrix.Float(win.Height())/2+pos.Y()) <= size.Y()/2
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
	// Use the modifiers at the press, so releasing Ctrl+S in one frame
	// cannot also toggle the statistics overlay.
	shortcut := func(key int, shift bool) bool {
		for _, p := range kb.KeyPresses() {
			if p.Key == key && p.Shift == shift && !p.HasCtrlOrMeta() && !p.Alt {
				return true
			}
		}
		return false
	}
	// Moving to the toolbar can cross other panes. Track the last click
	// independently of the hovered camera used by navigation tools.
	if m.page == nil && w.stageViewport.layoutMode == stageViewportLayoutQuad &&
		(win.Mouse.Pressed(hid.MouseButtonLeft) || win.Mouse.Pressed(hid.MouseButtonRight) || win.Mouse.Pressed(hid.MouseButtonMiddle) || shortcut(hid.KeyboardKeyV, true)) {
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
	case shortcut(hid.KeyboardKeyV, true):
		w.toggleViewMenu()
	case shortcut(hid.KeyboardKeyC, true):
		w.toggleCompare()
	case shortcut(hid.KeyboardKeyS, false):
		o.showStats = !o.showStats
		w.stageViewport.statsDelay = 0
		w.styleViewMenu()
	case kb.KeyDown(hid.KeyboardKeyEscape) || m.page != nil && kb.KeyDown(hid.KeyboardKeyLeft):
		if m.page == w.viewElement("viewGeometry") || m.page == w.viewElement("viewLive") || m.page == w.viewElement("viewPresets") {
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
		} else if m.focus != nil && m.focus.Attribute("data-action") == "GamePresets" {
			w.showViewPage("viewPresets")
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
