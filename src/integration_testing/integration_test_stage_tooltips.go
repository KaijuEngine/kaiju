//go:build debug && editor

package integration_testing

import (
	"os"
	"strings"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	lights "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
)

func init() { tests["stage-tooltips"] = testStageTooltips }

func testStageTooltips(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	must(os.MkdirAll(capturePath("stage"), 0755))
	must(ed.contentPreview.Initialize(ed))
	var details, hierarchy, content *document.Document
	markup.InspectDocument = func(path string, doc *document.Document) {
		switch {
		case strings.HasSuffix(path, "stage_workspace_details.go.html"):
			details = doc
		case strings.HasSuffix(path, "stage_workspace_content.go.html"):
			content = doc
		case strings.HasSuffix(path, "stage_workspace_hierarchy.go.html"):
			hierarchy = doc
		}
	}
	w := new(stage_workspace.StageWorkspace)
	must(w.Initialize(ed))
	markup.InspectDocument = nil
	w.Open()
	get := func(doc *document.Document, id string) *document.Element {
		e, ok := doc.GetElementById(id)
		if !ok {
			panic("missing Stage element " + id)
		}
		return e
	}
	manager := ed.StageView().Manager()
	entity := manager.AddEntity("Key light", matrix.Vec3Zero())
	g := codegen.GeneratedTypeFromValue(lights.BindingKey(), lights.LightEntityData{})
	entity.AddDataBinding(new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(g))
	manager.ClearSelection()
	manager.SelectEntity(entity)

	var hover *ui.UI
	host.Updater.AddUpdate(func(float64) {
		if hover != nil {
			moveToPaintedCenter(host, hover)
		}
		w.Update(.05)
	})
	check := func(name string, visible bool) {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, capturePath("stage/"+name+".png")))
		win := host.Window
		_, width := tooltipBorder(img, win.Mouse.ScreenPosition(), int(win.ScalePixels(20)))
		if (width > 0) != visible {
			ed.cleanup()
			panic("unexpected Stage tooltip visibility for " + name)
		}
	}
	host.Window.Focus()
	host.RunAfterFrames(10, func() {
		hover = get(details, "detailsPosX").UI
	})
	host.RunAfterFrames(25, func() {
		check("position", true)
		field := get(details, "boundEntityDataList").Children[1].Children[1].Children[0]
		if !strings.Contains(field.Attribute("title"), "ambient") {
			panic("light component lost its field help")
		}
		hover = field.Children[0].UI
	})
	host.RunAfterFrames(40, func() {
		check("light", true)
		hover = nil
		manager.ClearSelection()
	})
	host.RunAfterFrames(46, func() {
		check("deselected", false)
		hover = get(hierarchy, entity.StageData.Description.Id).Children[0].UI
	})
	host.RunAfterFrames(61, func() {
		check("hierarchy", true)
		hover = nil
		get(w.Doc, "stageDisplay").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(68, func() {
		hover = get(w.DisplayPanel.Document, "opacity").UI
	})
	host.RunAfterFrames(83, func() {
		check("display", true)
		// The dropdown and shelf live in separate documents.
		contrast := get(w.DisplayPanel.Document, "contrast").UI
		contrast.ExecuteEvent(ui.EventTypeClick)
		if !contrast.ToSelect().IsOpen() {
			panic("grid contrast dropdown did not open")
		}
		hover = content.GetElementsByClass("edSearch")[0].Children[0].UI
	})
	host.RunAfterFrames(98, func() {
		check("dropdown", false)
		w.DisplayPanel.Close()
		hover = get(hierarchy, entity.StageData.Description.Id).Children[0].UI
	})
	host.RunAfterFrames(103, func() {
		hover = content.GetElementsByClass("edSearch")[0].Children[0].UI
	})
	host.RunAfterFrames(118, func() {
		check("content", true)
		get(w.Doc, "stageViewMode").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(124, func() {
		hover = get(w.Doc, "viewMain-Navigation").UI
	})
	host.RunAfterFrames(139, func() {
		check("navigation", true)
		w.Close()
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
