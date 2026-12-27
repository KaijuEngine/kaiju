//go:build editor

package integration_testing

import (
	"os"

	studio "kaijuengine.com/editor/editor_workspace/ui_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["ui-tooltips"] = testUIStudioTooltips }

func testUIStudioTooltips(host *engine.Host) {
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
	must(ed.projectFS.Mkdir("Content", 0755))
	w := new(studio.UIWorkspace)
	must(w.Initialize(ed))
	w.Open()
	var hover *ui.UI
	host.Updater.AddUpdate(func(float64) {
		if hover != nil {
			moveToPaintedCenter(host, hover)
		}
		w.Update(.05)
	})
	get := func(id string) *document.Element {
		el, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing UI Studio element " + id)
		}
		return el
	}
	first := func(id, class string) *document.Element {
		for _, row := range get(id).Children {
			if row.HasClass(class) {
				return row
			}
		}
		panic("missing " + class + " in " + id)
	}
	must(os.MkdirAll(capturePath("ui"), 0755))
	check := func(name string) {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, capturePath("ui/"+name+".png")))
		hover = nil
		win := host.Window
		if _, width := tooltipBorder(img, win.Mouse.ScreenPosition(), int(win.ScalePixels(20))); width == 0 {
			ed.cleanup()
			panic("missing UI Studio tooltip over " + name)
		}
	}
	for _, row := range w.Doc.GetElementsByClass("dsField") {
		if row.Attribute("title") == "" {
			panic("missing property help for " + row.Children[1].Attribute("id"))
		}
	}
	host.Window.Focus()
	host.RunAfterFrames(10, func() {
		hover = get("ds-width").UI
	})
	host.RunAfterFrames(24, func() {
		check("width")
		hover = first("layerRows", "layerNode").Children[1].UI
	})
	host.RunAfterFrames(38, func() {
		check("hierarchy")
		get("layerData").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(44, func() {
		hover = first("layerRows", "propertyRow").Children[0].UI
	})
	host.RunAfterFrames(58, func() {
		check("binding")
		get("dsTabMotion").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(64, func() {
		hover = get("dsSeek").UI
	})
	host.RunAfterFrames(78, func() {
		check("seek")
		get("scToggle").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(84, func() {
		hover = get("scName").UI
	})
	host.RunAfterFrames(98, func() {
		check("scenario")
		w.Close()
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
