package stage_workspace

import (
	"log/slog"
	"strconv"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine/systems/events"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/platform/windowing"
)

const (
	minHierarchy       = 160
	minDetails         = 240
	minContent         = 96
	minViewportWidth   = 400
	minViewportHeight  = 160
	stageToolbarHeight = 32
)

type stagePanels struct {
	drag         common_workspace.PanelResize
	shown        editor_settings.StagePanelSizes
	deactivateID events.Id
}

func (w *StageWorkspace) initPanelResize() {
	w.panels = stagePanels{}
	// Window deactivation synthesizes button releases. Don't save a half drag.
	w.panels.deactivateID = w.Host.Window.OnDeactivate.Add(w.panels.drag.Cancel)
	bind := func(doc *document.Document, id string, edge common_workspace.PanelEdge, size *int) {
		handle, ok := doc.GetElementById(id)
		if !ok || handle.UI == nil {
			slog.Warn("Stage panel resizing disabled for missing handle", "id", id)
			return
		}
		handle.UI.AddEvent(ui.EventTypeDown, func() {
			w.panels.drag.Begin(edge, &w.Host.Window.Mouse, *size)
		})
	}
	bind(w.hierarchyDoc, "hierarchyResize", common_workspace.PanelRight, &w.panels.shown.HierarchyWidth)
	bind(w.detailsDoc, "detailsResize", common_workspace.PanelLeft, &w.panels.shown.DetailsWidth)
	bind(w.contentDoc, "contentResize", common_workspace.PanelTop, &w.panels.shown.ContentHeight)
}

// Keep the untouched panel defaults in sync with stage_workspace_panels.css.
// Constrain the displayed sizes only; a larger window restores the preferences.
func fitStagePanels(s editor_settings.StagePanelSizes, width, height int, hideTree, hideDetails bool) editor_settings.StagePanelSizes {
	if s.HierarchyWidth <= 0 {
		s.HierarchyWidth = 224
		if width <= 1100 {
			s.HierarchyWidth = 192
		}
	}
	if s.DetailsWidth <= 0 {
		s.DetailsWidth = 316
		if width <= 1100 {
			s.DetailsWidth = 296
		}
	}
	if s.ContentHeight <= 0 {
		s.ContentHeight = 128
	}
	available := width - minViewportWidth
	// Reserve space for the other panel before granting either extra width.
	treeLimit := available
	if !hideDetails {
		treeLimit -= minDetails
	}
	s.HierarchyWidth = max(minHierarchy, min(treeLimit, s.HierarchyWidth))
	if !hideTree {
		available -= s.HierarchyWidth
	}
	s.DetailsWidth = max(minDetails, min(available, s.DetailsWidth))
	s.ContentHeight = max(minContent, min(height-minViewportHeight, s.ContentHeight))
	return s
}

// updatePanelSizes consumes the entire drag, including the release frame, so
// the viewport cannot start a selection or camera gesture underneath it.
func (w *StageWorkspace) updatePanelSizes() bool {
	win, scale := w.Host.Window, w.Host.UIScale()
	width := int(float32(win.Width()) / scale)
	height := int(float32(win.Height())/scale) - common_workspace.MenuBarHeight - common_workspace.StatusBarHeight - stageToolbarHeight
	prefs := &w.ed.Settings().StagePanels
	s := fitStagePanels(*prefs, width, height, w.hideTree, w.hideDetails)
	drag := &w.panels.drag
	edge := drag.Edge()
	if edge != 0 && (w.IsBlurred || w.UiMan.IsUpdateDisabled() || windowing.HasDragData() || w.maximized || elementIsActive(w.detailsUI.entityDataSelectorOverlay)) {
		drag.Cancel()
	}
	if drag.Edge() != 0 {
		var shown, saved *int
		var low, high int
		switch edge {
		case common_workspace.PanelRight:
			shown, saved = &s.HierarchyWidth, &prefs.HierarchyWidth
			low, high = minHierarchy, width-minViewportWidth
			if !w.hideDetails {
				high -= s.DetailsWidth
			}
		case common_workspace.PanelLeft:
			shown, saved = &s.DetailsWidth, &prefs.DetailsWidth
			low, high = minDetails, width-minViewportWidth
			if !w.hideTree {
				high -= s.HierarchyWidth
			}
		case common_workspace.PanelTop:
			shown, saved = &s.ContentHeight, &prefs.ContentHeight
			low, high = minContent, height-minViewportHeight
		}
		size, released := drag.Update(&win.Mouse, scale, low, high)
		if released || drag.Edge() != 0 {
			if released && size != *shown {
				*saved = size
				w.ed.UpdateSettings()
			}
			*shown = size
		}
	}
	w.fitToolbar(width, s)
	if s != w.panels.shown {
		w.applyPanelSizes(s)
		w.panels.shown = s
	}
	return edge != 0
}

// A wide editor window can still have a narrow toolbar after a drag.
func (w *StageWorkspace) fitToolbar(width int, s editor_settings.StagePanelSizes) {
	noTree, noDetails := w.hideTree || w.maximized, w.hideDetails || w.maximized
	if !noTree {
		width -= s.HierarchyWidth
	}
	if !noDetails {
		width -= s.DetailsWidth
	}
	compact := width < 640
	if w.toolbar.HasClass("noTree") == noTree && w.toolbar.HasClass("noDetails") == noDetails && w.toolbar.HasClass("compact") == compact {
		return
	}
	var classes []string
	if noTree {
		classes = append(classes, "noTree")
	}
	if noDetails {
		classes = append(classes, "noDetails")
	}
	if compact {
		classes = append(classes, "compact")
	}
	w.Doc.SetElementClasses(w.toolbar, classes...)
}

// Each panel and popup has its own CSS scope. Update only the documents
// that reference the changed dimension, without rebuilding the asset list.
func (w *StageWorkspace) applyPanelSizes(s editor_settings.StagePanelSizes) {
	set := func(name string, size int, docs ...*document.Document) {
		value := strconv.Itoa(size) + "px"
		for _, doc := range docs {
			doc.SetElementStyleProperty(doc.GetElementsByTagName("body")[0], name, value)
		}
	}
	old := w.panels.shown
	if s.HierarchyWidth != old.HierarchyWidth {
		set("--stage-tree", s.HierarchyWidth, w.Doc, w.hierarchyDoc)
	}
	if s.DetailsWidth != old.DetailsWidth {
		set("--stage-details", s.DetailsWidth, w.Doc, w.detailsDoc, w.contentDoc, w.DisplayPanel.Document, w.NavigationPanel.Document)
	}
	if s.ContentHeight != old.ContentHeight {
		set("--stage-shelf", s.ContentHeight, w.contentDoc, w.hierarchyDoc, w.DisplayPanel.Document, w.NavigationPanel.Document)
	}
	w.applyViewportLayout()
}
