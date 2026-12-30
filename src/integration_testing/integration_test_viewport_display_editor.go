//go:build editor

package integration_testing

import (
	"os"
	"weak"

	"kaijuengine.com/editor/codegen"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_workspace/lighting_workspace"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	lights "kaijuengine.com/engine_entity_data/engine_entity_data_light"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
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
	ed.settings.StagePreview = editor_settings.StagePreviewStandard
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
	gpu := host.Window.GpuInstance.PrimaryDevice()
	caps := gpu.RayTracingCapabilities()
	canReduce := gpu.Backend() == rendering.BackendVulkan && !caps.Forced && !caps.DeviceEnabled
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
		if view.IsGridVisible() || view.ViewportDisplay().Helpers || !view.ViewportDisplay().Environment.CameraPasses {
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
		click(s, "editing")
		quality, ok := s.GetElementById("fullQuality")
		if !ok || quality.UI.ToCheckbox().IsChecked() || view.ReducedPreview() {
			panic("Editing should respect standard Stage preview detail")
		}
		ed.settings.StagePreview = editor_settings.StagePreviewFaster
		if view.ReducedPreview() != canReduce {
			panic("Stage did not apply the faster preview preference")
		}
		quality.UI.ToCheckbox().SetCheckedWithoutEvent(true)
		quality.UI.ExecuteEvent(ui.EventTypeChange)
		if !view.ViewportDisplay().Environment.FullQuality || view.ReducedPreview() {
			panic("full quality checkbox did not update the viewport")
		}
		passes, ok := s.GetElementById("cameraPasses")
		if !ok || passes.UI.ToCheckbox().IsChecked() || !view.ViewportDisplay().Environment.CameraEffects {
			panic("Editing should bypass only the camera passes")
		}
		passes.UI.ToCheckbox().SetCheckedWithoutEvent(true)
		passes.UI.ExecuteEvent(ui.EventTypeChange)
		if !view.ViewportDisplay().Environment.CameraPasses {
			panic("camera pass checkbox did not update the viewport")
		}
		edit(s, "skyColor0", "0.4")
		if view.ViewportDisplay().Environment.Background != "custom" {
			panic("RGB input did not enable custom background")
		}
		click(s, "resetEnvironment")
		if view.ViewportDisplay().Environment != rendering.DefaultViewportDisplay().Environment || passes.UI.ToCheckbox().IsChecked() || quality.UI.ToCheckbox().IsChecked() {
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
		click(s, "markersTab")
		edit(s, "markerSize", "5")
		if view.ViewportDisplay().Markers.Size != 24 {
			panic("invalid marker size applied")
		}
		edit(s, "markerSize", "36")
		mode, _ := s.GetElementById("markerOcclusion")
		mode.UI.ToSelect().PickOptionWithoutEvent(2)
		mode.UI.ExecuteEvent(ui.EventTypeChange)
		click(s, "markersSave")
		configured.Markers.Size, configured.Markers.Occlusion = 36, "occluded"
		edit(s, "markerSize", "24")
		click(s, "markersReset")
		if ed.settings.ViewportMarkers != configured.Markers || view.ViewportDisplay() != configured {
			panic("marker defaults were not saved and restored")
		}
	})
	host.RunAfterFrames(26, func() {
		screenshot("markers")
		stage.Close()
		light.Open()
		active = light.Update
		if view.EffectiveViewportDisplay() != configured.Effective(true) || view.ViewportDisplay() != configured || view.ReducedPreview() {
			panic("Stage override leaked into Lighting")
		}
		click(light.Doc, "lightingDisplay")
		if _, ok := light.DisplayPanel.Document.GetElementById("background"); ok || !light.DisplayPanel.IsOpen() {
			panic("Lighting should hide environment controls")
		}
		edit(light.DisplayPanel.Document, "opacity", "0.4")
		configured.Grid.Opacity = .4
		click(light.DisplayPanel.Document, "markersTab")
		edit(light.DisplayPanel.Document, "markerSize", "28")
		configured.Markers.Size = 28
	})
	host.RunAfterFrames(34, func() {
		screenshot("lighting")
		light.Close()
		stage.Open()
		active = stage.Update
		if view.EffectiveViewportDisplay() != configured || view.SavedViewportDisplay().Grid.Opacity == .4 || view.ReducedPreview() != canReduce {
			panic("session edit or Stage restoration failed")
		}
		if err := view.SetViewportDisplay(rendering.DefaultViewportDisplay()); err != nil {
			panic(err)
		}
		view.SetLightingProfiles(lighting.Default(), false)
		m := view.Manager()
		key := m.AddEntity("Key Light", matrix.Vec3Zero())
		g := codegen.GeneratedTypeFromValue(lights.BindingKey(), lights.LightEntityData{})
		binding := new(entity_data_binding.EntityDataEntry).ReadEntityDataBindingType(g)
		key.AddDataBinding(binding)
		data_binding_renderer.Attached(binding, weak.Make(host), m, key)
		m.ClearSelection()
		cam := view.Camera().Camera().(*cameras.TurntableCamera)
		cam.SetLookAt(matrix.Vec3Zero())
		host.RunAfterFrames(7, func() {
			screenshot("light")
			x, y, w, h := view.ViewportRect()
			win := host.Window
			win.Mouse.SetPosition(x+w*.5, y+h*.5, float32(win.Width()), float32(win.Height()))
		})
		host.RunAfterFrames(13, func() {
			screenshot("hover")
			host.Window.Mouse.SetDown(hid.MouseButtonLeft)
		})
		host.RunAfterFrames(15, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
		host.RunAfterFrames(23, func() {
			screenshot("selected")
			if !m.IsSelected(key) {
				panic("clicking the light marker failed to select its entity")
			}
			m.ClearSelection()
			stage.ToggleViewportSplitFocus()
		})
	})
	host.RunAfterFrames(68, func() {
		screenshot("quad")
		ed.cleanup()
		os.Exit(0)
	})
}
