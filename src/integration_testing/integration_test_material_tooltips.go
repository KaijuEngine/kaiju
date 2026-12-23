//go:build editor

package integration_testing

import (
	"os"

	studio "kaijuengine.com/editor/editor_workspace/material_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
)

func init() { tests["material-tooltips"] = testMaterialTooltips }

func testMaterialTooltips(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	must := func(err error) {
		if err != nil {
			ed.cleanup()
			panic(err)
		}
	}
	w := new(studio.Workspace)
	must(w.Initialize(ed))
	w.Open()
	host.Updater.AddUpdate(func(float64) { w.Update(.05) })
	get := func(id string) *document.Element {
		el, ok := w.Doc.GetElementById(id)
		if !ok {
			panic("missing Material Studio element " + id)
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
	must(os.MkdirAll(".cache/material", 0755))
	check := func(name string) {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, ".cache/material/"+name+".png"))
		win := host.Window
		if _, width := tooltipBorder(img, win.Mouse.ScreenPosition(), int(win.ScalePixels(20))); width == 0 {
			ed.cleanup()
			panic("missing Material Studio tooltip over " + name)
		}
	}
	host.Window.Focus()
	host.RunAfterFrames(10, func() {
		moveToPaintedCenter(host, first("palette", "entry").UI)
	})
	host.RunAfterFrames(24, func() {
		check("library")
		moveToPaintedCenter(host, first("properties", "propertyRow").Children[1].UI)
	})
	host.RunAfterFrames(38, func() {
		check("control")
		get("settings").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(44, func() {
		moveToPaintedCenter(host, first("properties", "propertyRow").Children[1].UI)
	})
	host.RunAfterFrames(58, func() {
		check("settings")
		get("layers").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(64, func() {
		moveToPaintedCenter(host, first("layerRows", "propertyRow").Children[0].UI)
	})
	var layerDropdown *ui.UI
	host.RunAfterFrames(78, func() {
		check("layer")
		// A select cloned into the inspector must also suppress help over
		// other panels until its option list closes.
		for _, row := range get("properties").Children {
			if row.HasClass("propertyRow") && len(row.Children) == 2 && row.Children[1].UI.IsType(ui.ElementTypeSelect) {
				layerDropdown = row.Children[1].UI
				layerDropdown.ExecuteEvent(ui.EventTypeClick)
				if !layerDropdown.ToSelect().IsOpen() {
					panic("layer dropdown did not open")
				}
				return
			}
		}
		panic("layer inspector missing dropdown")
	})
	host.RunAfterFrames(92, func() {
		img, err := captureScreenshotImage(host)
		must(err)
		win := host.Window
		if _, width := tooltipBorder(img, win.Mouse.ScreenPosition(), int(win.ScalePixels(20))); width != 0 {
			panic("tooltip remained visible under an open dropdown")
		}
		layerDropdown.ExecuteEvent(ui.EventTypeClick)
		// Leave the minimum 480 logical pixels for the preview between the side panes.
		get("appearance").UI.ExecuteEvent(ui.EventTypeClick)
		host.SetFrameRateLimit(60)
		win.SetSize(int(win.ScalePixels(198+480+288)), win.Height())
	})
	host.RunAfterFrames(102, func() {
		get("mesh").UI.ExecuteEvent(ui.EventTypeClick)
	})
	host.RunAfterFrames(108, func() {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, ".cache/material/mesh.png"))
		mesh := get("mesh").UI.ToSelect()
		if !mesh.IsOpen() {
			panic("mesh dropdown did not open")
		}
		menu := mesh.OptionsPanel().Base()
		for _, name := range []string{"Sphere", "Cube", "Plane", "Capsule", "Selected", "Bottle", "Project"} {
			row := menu.FindByName(name)
			if row == nil {
				panic("missing mesh option " + name)
			}
			label := row.ToPanel().Child(1).ToLabel()
			if float32(label.Measure().X()) > label.MaxWidth() {
				panic("truncated mesh option " + name)
			}
		}
		x, _, width, _ := get("compare").UI.ScreenBounds()
		right, _, _, _ := get("rightGrip").UI.ScreenBounds()
		if x+width > right {
			panic("preview toolbar extends into the inspector")
		}
		w.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
