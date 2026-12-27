package stage_workspace

import (
	"testing"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_workspace/common_workspace"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func TestStagePanelResizeBindings(t *testing.T) {
	for _, missing := range []string{"", "hierarchyResize", "detailsResize", "contentResize"} {
		t.Run("missing_"+missing, func(t *testing.T) {
			w, _ := newStagePanelWorkspace(t)
			if err := w.loadPanelDocuments(); err != nil {
				t.Fatal(err)
			}
			panels := []struct {
				doc  *document.Document
				id   string
				edge common_workspace.PanelEdge
			}{
				{w.hierarchyDoc, "hierarchyResize", common_workspace.PanelRight},
				{w.detailsDoc, "detailsResize", common_workspace.PanelLeft},
				{w.contentDoc, "contentResize", common_workspace.PanelTop},
			}
			for _, p := range panels {
				handle, ok := p.doc.GetElementById(p.id)
				if !ok || handle.UI == nil {
					t.Fatalf("missing %s in Stage template", p.id)
				}
				if p.id == missing {
					p.doc.SetElementIdWithoutApplyStyles(handle, "")
				}
			}
			w.initPanelResize()
			for _, p := range panels {
				if p.id == missing {
					continue
				}
				handle, _ := p.doc.GetElementById(p.id)
				handle.UI.ExecuteEvent(ui.EventTypeDown)
				if got := w.panels.drag.Edge(); got != p.edge {
					t.Errorf("%s started drag on edge %d, want %d", p.id, got, p.edge)
				}
				w.panels.drag.Cancel()
			}
		})
	}
}

func TestFitStagePanels(t *testing.T) {
	type sizes = editor_settings.StagePanelSizes
	defaults := sizes{HierarchyWidth: 224, DetailsWidth: 316, ContentHeight: 128}
	narrow := sizes{HierarchyWidth: 192, DetailsWidth: 296, ContentHeight: 128}
	prefs := sizes{HierarchyWidth: 420, DetailsWidth: 440, ContentHeight: 360}
	for _, tc := range []struct {
		name                  string
		prefs                 sizes
		w, h                  int
		hideTree, hideDetails bool
		want                  sizes
	}{
		{"defaults", sizes{}, 1280, 640, false, false, defaults},
		{"responsive", sizes{}, 1100, 640, false, false, narrow},
		{"one preference", sizes{DetailsWidth: 360}, 1100, 640, false, false, sizes{HierarchyWidth: 192, DetailsWidth: 360, ContentHeight: 128}},
		{"smaller window", prefs, 920, 400, false, false, sizes{HierarchyWidth: 280, DetailsWidth: 240, ContentHeight: 240}},
		{"hide hierarchy", prefs, 920, 640, true, false, sizes{HierarchyWidth: 280, DetailsWidth: 440, ContentHeight: 360}},
		{"hide details", prefs, 920, 640, false, true, sizes{HierarchyWidth: 420, DetailsWidth: 240, ContentHeight: 360}},
		{"restore", prefs, 1280, 640, false, false, prefs},
		{"minimum", sizes{HierarchyWidth: 1, DetailsWidth: 1, ContentHeight: 1}, 1280, 640, false, false, sizes{HierarchyWidth: 160, DetailsWidth: 240, ContentHeight: 96}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fitStagePanels(tc.prefs, tc.w, tc.h, tc.hideTree, tc.hideDetails); got != tc.want {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
