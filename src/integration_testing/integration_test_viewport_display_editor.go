//go:build editor

package integration_testing

import (
	"os"

	"kaijuengine.com/editor/editor_workspace/lighting_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() {
	tests["viewport-display-editor"] = testViewportDisplayEditor
}

func testViewportDisplayEditor(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed.settings.ShowGrid = true
	if err := ed.contentPreview.Initialize(ed); err != nil {
		panic(err)
	}
	stage := new(stage_workspace.StageWorkspace)
	if err := stage.Initialize(ed); err != nil {
		panic(err)
	}
	light := new(lighting_workspace.Workspace)
	if err := light.Initialize(ed); err != nil {
		panic(err)
	}
	stage.Open()
	view := ed.StageView()
	view.SetLightingProfiles(lighting.Default(), false)
	const output = ".cache/viewport/editor/"
	if err := os.MkdirAll(output, 0755); err != nil {
		panic(err)
	}
	active := stage.Update
	host.Updater.AddUpdate(func(dt float64) { active(dt) })
	click := func(doc *document.Document, id string) {
		el, ok := doc.GetElementById(id)
		if !ok {
			panic(id)
		}
		el.UI.ExecuteEvent(ui.EventTypeClick)
	}
	edit := func(doc *document.Document, id, value string) {
		el, ok := doc.GetElementById(id)
		if !ok {
			panic(id)
		}
		el.UI.ToInput().SetTextWithoutEvent(value)
		el.UI.ExecuteEvent(ui.EventTypeChange)
	}
	screenshot := func(name string) {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, output+"viewport_"+name+".png"); err != nil {
			panic(err)
		}
	}
	s := stage.DisplayPanel.Document
	var configured rendering.ViewportDisplay
	host.RunAfterFrames(8, func() {
		screenshot("perspective")
		click(stage.Doc, "stageDisplay")
		if !stage.DisplayPanel.IsOpen() {
			panic("Stage display did not open")
		}
		click(s, "production")
		if view.IsGridVisible() || view.ViewportDisplay().Helpers {
			panic("production preset")
		}
		click(s, "modeling")
		edit(s, "spacing", "-1")
		if view.ViewportDisplay().Grid.Spacing != 1 {
			panic("invalid spacing applied")
		}
		edit(s, "spacing", "2")
		click(s, "gridSave")
		if ed.settings.ViewportGrid.Spacing != 2 {
			panic("grid defaults not saved")
		}
	})
	host.RunAfterFrames(14, func() {
		screenshot("grid")
		var picker *document.Document
		markup.InspectDocument = func(_ string, doc *document.Document) { picker = doc }
		click(s, "gridSwatch")
		markup.InspectDocument = nil
		if picker == nil {
			panic("missing grid color picker")
		}
		edit(picker, "hex", "ff0000")
		click(picker, "accept")
		if g := view.ViewportDisplay().Grid; g.Contrast != "custom" || g.Color[0] != 1 || g.Color[1] != 0 {
			panic("color picker did not enable custom grid color")
		}
		click(s, "environmentTab")
		edit(s, "skyColor0", "0.4")
		if view.ViewportDisplay().Environment.Background != "custom" {
			panic("RGB input did not enable custom background")
		}
		click(s, "resetEnvironment")
		if view.ViewportDisplay().Environment != rendering.DefaultViewportDisplay().Environment {
			panic("environment did not reset")
		}
		click(s, "modeling")
		click(s, "gridReset")
		edit(s, "brightness", "70")
		configured = view.ViewportDisplay()
		if configured.Environment.Brightness != .7 || configured.Environment.Background != "neutral" || configured.Grid.Spacing != 2 {
			panic("display controls failed")
		}
	})
	host.RunAfterFrames(20, func() {
		screenshot("environment")
		stage.Close()
		light.Open()
		active = light.Update
		if view.EffectiveViewportDisplay() != configured.Effective(true) || view.ViewportDisplay() != configured {
			panic("Stage override leaked into Lighting")
		}
		click(light.Doc, "lightingDisplay")
		if _, ok := light.DisplayPanel.Document.GetElementById("background"); ok || !light.DisplayPanel.IsOpen() {
			panic("Lighting should show grid controls only")
		}
		edit(light.DisplayPanel.Document, "opacity", "0.4")
		configured.Grid.Opacity = .4
	})
	host.RunAfterFrames(28, func() {
		screenshot("lighting")
		light.Close()
		stage.Open()
		active = stage.Update
		if view.EffectiveViewportDisplay() != configured || view.SavedViewportDisplay().Grid.Opacity == .4 {
			panic("session edit or Stage restoration failed")
		}
		if err := view.SetViewportDisplay(rendering.DefaultViewportDisplay()); err != nil {
			panic(err)
		}
		view.SetLightingProfiles(lighting.Default(), false)
		stage.ToggleViewportSplitFocus()
	})
	host.RunAfterFrames(38, func() {
		screenshot("quad")
		ed.cleanup()
		os.Exit(0)
	})
}
