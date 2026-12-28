//go:build editor

package integration_testing

import (
	"bytes"
	"fmt"
	"os"

	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/vfx_workspace"
	"kaijuengine.com/editor/project/project_database/content_database"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/registry/shader_data_registry"
	"kaijuengine.com/rendering"
	"kaijuengine.com/vfx"
)

func init() { tests["vfx-workspace"] = testVFXWorkspace }

// Drive native controls and the real StageView against a private project.
// Leave a complete UI capture of the charge and check the release as well.
func testVFXWorkspace(host *engine.Host) {
	ed, err := newWorkspaceTestEditorWithStageView(host)
	if err != nil {
		panic(err)
	}
	fail := func(msg string) {
		ed.cleanup()
		panic("vfx-workspace: " + msg)
	}
	must := func(err error) {
		if err != nil {
			fail(err.Error())
		}
	}
	fs := ed.ProjectFileSystem()
	raw, err := vfx.PresetSource("violet-ascension")
	must(err)
	original, err := vfx.Parse(raw)
	must(err)
	item, err := content_database.CreateDocumentAt(fs, ed.Cache(), "Content/ascension.vfx", raw)
	must(err)
	// A stationary emitter far from the origin cannot be seen with a fixed camera.
	offset, err := content_database.CreateDocumentAt(fs, ed.Cache(), "Content/offset.vfx", []byte(`{
		"version":1,"name":"Offset","layers":[{"name":"Glow","capacity":20,"rate":10,
		"lifetime":[1,1],"offset":[15,6,-4],"appearance":{"shape":"glow","size":[0.5],"color":["#ffffff"]}}]
	}`))
	must(err)
	w := new(vfx_workspace.Workspace)
	must(w.Initialize(ed))
	// Leave a selected red sphere and a move gizmo in the preview camera's path.
	view := ed.StageView()
	view.OpenStage()
	selected := view.Manager().AddEntity("Stage sphere", matrix.Vec3{0, 1, 0})
	selected.StageData.Mesh = rendering.NewMeshSphere(host.MeshCache(), 1, 32, 32)
	selected.StageData.ShaderData = shader_data_registry.Create("basic")
	selected.StageData.ShaderData.(*shader_data_registry.ShaderDataStandard).Color = matrix.ColorRed()
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionBasic)
	must(err)
	host.Drawings.AddDrawing(rendering.Drawing{
		Mesh: selected.StageData.Mesh, Material: mat, ShaderData: selected.StageData.ShaderData,
		Transform: &selected.Transform, ViewCuller: &host.Cameras.Primary,
	})
	view.Manager().SelectEntity(selected)
	view.EnableTransformTool(editor_stage_view.ToolStateMove)
	view.SetGridVisible(true)
	view.Close()
	stageCamera := host.PrimaryCamera()
	stageCamera.SetLookAt(matrix.Vec3{9, 8, 7})
	stagePose := stageCamera.View()
	mainView, _ := host.RenderViews.Default()
	mainMask := mainView.LayerMask()
	w.Open()
	checkStage := func() {
		if host.PrimaryCamera() != stageCamera || stageCamera.View() != stagePose || !view.IsGridVisible() {
			fail("VFX changed the Stage camera or grid")
		}
	}
	checkPreview := func(want rendering.RenderLayerMask) {
		checkStage()
		v := w.PreviewRenderView()
		if v == nil || v.LayerMask() != want {
			fail(fmt.Sprintf("expected viewport layers %d", want))
		}
		if v.Target() == nil || view.ViewportRenderView(editor_stage_view.StageViewportPerspective) != nil ||
			mainView.LayerMask() != rendering.RenderLayerUI {
			fail("VFX did not isolate its render target from Stage")
		}
		if cam := w.PreviewCamera(); cam == nil || v.Camera() != cam || stageCamera == cam {
			fail("VFX is missing its own camera")
		}
	}
	closePreview := func() {
		v := w.PreviewRenderView()
		target := v.Target().Name()
		w.Close()
		if _, ok := host.RenderTargets.Target(target); ok || !v.Destroyed() || mainView.LayerMask() != mainMask {
			fail("closing VFX left a preview target or changed the default view")
		}
		checkStage()
	}
	ed.Events().OnRequestOpenEffect.Execute(offset.Id())
	get := func(id string) *document.Element {
		e, ok := w.Doc.GetElementById(id)
		if !ok {
			fail("missing control " + id)
		}
		return e
	}
	click := func(id string) { get(id).UI.ExecuteEvent(ui.EventTypeClick) }
	environment := func() *ui.Select { return get("previewEnvironment").UI.ToSelect() }
	previewPixels := func(path string) (violet, red int) {
		img, err := captureScreenshotImage(host)
		must(err)
		must(writeScreenshotImage(img, path))
		area := elementBoundsRectangle(host, img.Bounds(), get("vfxView").UI)
		for y := area.Min.Y; y < area.Max.Y; y++ {
			for x := area.Min.X; x < area.Max.X; x++ {
				c := img.RGBAAt(x, y)
				if c.R > 160 && c.G < 60 && c.B < 60 {
					red++
				}
				if c.B > 160 && int(c.B) > int(c.G)+50 {
					violet++
				}
			}
		}
		return violet, red
	}
	checkOffsetFraming := func() {
		cam := w.PreviewCamera()
		if !(cam.LookAt().Subtract(matrix.Vec3{15, 6, -4}).Length() < .5 && cam.Zoom() > 0 && cam.Zoom() < 10) {
			fail(fmt.Sprintf("offset effect not framed: %v, zoom %v", cam.LookAt(), cam.Zoom()))
		}
	}
	submit := func(id, text string) {
		field := get(id).UI
		field.ToInput().SetTextWithoutEvent(text)
		field.ExecuteEvent(ui.EventTypeSubmit)
	}
	checkLayers := func(want int) {
		if got := len(get("trackList").Children) - 1; got != want {
			fail(fmt.Sprintf("expected %d layers, got %d", want, got))
		}
	}
	// Use the fixed tick to avoid dependence on editor framerate. Leave time
	// between edits for deferred inspector rebuilds and renderer capture.
	layers := original.Layers()
	frame := 0
	var joint *matrix.Transform
	var advance func()
	advance = func() {
		frame++
		win := host.Window
		switch frame {
		case 130, 136:
			win.Mouse.SetPosition(620, 340, float32(win.Width()), float32(win.Height()))
			if frame == 136 {
				win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftShift)
			}
			win.Mouse.SetDown(hid.MouseButtonLeft)
		case 131, 137:
			win.Mouse.SetPosition(675, 340, float32(win.Width()), float32(win.Height()))
		case 132, 138:
			win.Mouse.SetUp(hid.MouseButtonLeft)
		case 139:
			win.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift)
		}
		w.Update(vfx.Tick)
		switch frame {
		case 3:
			checkPreview(rendering.RenderLayerVFXPreview)
			if environment().Name() != "Empty" || get("grid").HasClass("active") {
				fail("VFX did not start with an empty preview")
			}
			checkOffsetFraming()
			w.PreviewCamera().SetLookAt(matrix.Vec3Zero())
			w.PreviewCamera().SetZoom(30)
		case 4:
			if w.PreviewCamera().LookAt() != matrix.Vec3Zero() {
				fail("automatic framing overrode a manual camera adjustment")
			}
			click("frameEffect")
		case 5:
			checkOffsetFraming()
			ed.Events().OnRequestOpenEffect.Execute(item.Id())
		case 8:
			checkPreview(rendering.RenderLayerVFXPreview)
			if matrix.Abs(w.PreviewCamera().LookAt().X()) > 5 {
				fail("opening a different effect retained the previous framing")
			}
			checkLayers(layers)
			click("playback")
		case 10:
			if get("playback").InnerLabel().Text() != "Play" {
				fail("pause did not stop the preview")
			}
			click("duplicateLayer")
		case 13:
			checkLayers(layers + 1)
			click("undoEffect")
		case 16:
			checkLayers(layers)
			click("redoEffect")
		case 19:
			checkLayers(layers + 1)
			value := get("fxValue").UI
			value.ToInput().SetTextWithoutEvent("0.375")
			value.ExecuteEvent(ui.EventTypeSubmit)
		case 22:
			click("compare")
		case 23:
			if get("compare").InnerLabel().Text() != "Show edits" {
				fail("could not compare the original")
			}
			click("compare")
		case 24:
			click("saveEffect")
		case 25:
			data, err := fs.ReadFile(item.Path)
			must(err)
			saved, err := vfx.Decode(data)
			must(err)
			if len(saved.Layers) != layers+1 ||
				!bytes.Contains(data, []byte(`"recipes"`)) || !bytes.Contains(data, []byte(`"recipe"`)) {
				fail("saved source did not preserve the duplicate and recipe references")
			}
			edited := false
			for _, l := range saved.Layers {
				if l.Appearance.Size[0] == .375 {
					edited = true
				}
			}
			if !edited {
				fail("size curve key was not saved")
			}
			closePreview()
			if !view.Manager().IsSelected(selected) || view.TransformToolState() != editor_stage_view.ToolStateMove {
				fail("leaving VFX lost the stage selection or transform tool")
			}
			w.Shutdown()
			w = new(vfx_workspace.Workspace)
			must(w.Initialize(ed))
			w.Open()
			ed.Events().OnRequestOpenEffect.Execute(item.Id())
		case 33:
			checkLayers(layers + 1)
			if get("effectName").UI.ToInput().Text() != original.Name() {
				fail("reopened the wrong effect")
			}
			get("scrub").UI.ToSlider().SetValue(.34)
		case 42:
			checkPreview(rendering.RenderLayerVFXPreview)
			violet, red := previewPixels("integration_test_vfx_workspace.png")
			if violet < 200 {
				fail("no violet emission in preview")
			}
			if red > 100 {
				fail("stage sphere or move gizmo visible in VFX")
			}
			get("scrub").UI.ToSlider().SetValue(.46)
		case 52:
			if got := get("vfxTime").InnerLabel().Text(); got != "2.30 / 5.00 s" {
				fail("expected paused preview at 2.30 s, got " + got)
			}
			get("vfxPreset").UI.ToSelect().PickOptionByLabel("campfire")
		case 54:
			state, err := w.AutomationState(true)
			must(err)
			if state["id"] != "" || state["path"] != "" || state["playing"] != true ||
				!bytes.Equal(state["data"].([]byte), vfx.CampfireSource()) {
				fail("library selection did not open a fresh copy")
			}
			get("fxTexture").UI.ToSelect().PickOptionByLabel("builtin/vfx/flame_turbulent")
		case 57:
			click("saveEffect")
			state, err := w.AutomationState(false)
			must(err)
			if state["id"] == item.Id() || state["id"] == "" || state["dirty"] != false {
				fail("saving a preset did not create a separate project asset")
			}
			data, err := fs.ReadFile(state["path"].(string))
			must(err)
			copy, err := vfx.Decode(data)
			must(err)
			a := copy.Layers[0].Appearance
			if a.Texture != "builtin/vfx/flame_turbulent" || a.Flipbook != (vfx.Flipbook{Columns: 4, Rows: 4}) {
				fail("preset copy did not preserve the built-in texture and sheet layout")
			}
			get("vfxPreset").UI.ToSelect().PickOptionByLabel("campfire")
		case 59:
			state, err := w.AutomationState(true)
			must(err)
			if state["id"] != "" || !bytes.Equal(state["data"].([]byte), vfx.CampfireSource()) {
				fail("reopening the same preset should discard previous overrides")
			}
			get("vfxPreset").UI.ToSelect().PickOptionByLabel("silver-rain")
		case 62:
			checkLayers(6)
			if get("fxCollider").UI.ToSelect().Value() != "plane" {
				fail("rain collider missing")
			}
			center := get("fxCenterY").UI
			center.ToInput().SetTextWithoutEvent("0.25")
			center.ExecuteEvent(ui.EventTypeSubmit)
		case 65:
			get("trackList").Children[3].Children[0].UI.ExecuteEvent(ui.EventTypeClick)
		case 68:
			if get("fxEventOn").UI.ToSelect().Value() != "collision" || get("fxEventSource").UI.ToSelect().Value() != "Silver threads" {
				fail("wrong event source on Ripples")
			}
			get("scrub").UI.ToSlider().SetValue(.42)
			get("fxInspector").UIPanel.ScrollToChild(get("fxShape").UI)
		case 74:
			img, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(img, "integration_test_vfx_impact_editor.png"))
			get("fxEventSource").UI.ToSelect().PickOptionByLabel("Drizzle")
		case 77:
			click("saveEffect")
			state, err := w.AutomationState(false)
			must(err)
			data, err := fs.ReadFile(state["path"].(string))
			must(err)
			rain, err := vfx.Decode(data)
			must(err)
			if rain.Layers[0].Collision.Center[1] != .25 || rain.Layers[2].Events[0].Source != "Drizzle" {
				fail("collision or event edits did not persist")
			}
			click("fxParamAdd")
		case 80:
			submit("fxParamName", "rippleScale")
		case 82:
			submit("fxDefaultFloat", "0.85")
		case 84:
			get("fxBindTarget").UI.ToSelect().PickOptionByLabel("size")
			get("fxBindSource").UI.ToSelect().PickOptionByLabel("rippleScale")
		case 86:
			click("undoEffect")
		case 88:
			if get("fxBindSource").UI.ToSelect().Value() != "" {
				fail("undo did not release parameter binding")
			}
			click("redoEffect")
		case 90:
			if get("fxBindSource").UI.ToSelect().Value() != "rippleScale" {
				fail("redo did not restore parameter binding")
			}
			get("fxInspector").UIPanel.ResetScroll()
			get("vfxSide").UIPanel.ScrollToChild(get("fxParamSlider").UI)
			get("fxParamSlider").UI.ToSlider().SetValue(.5)
		case 97:
			if get("fxPreviewFloat").UI.ToInput().Text() != "0.5" {
				fail("parameter slider did not update the preview")
			}
			img, err := captureScreenshotImage(host)
			must(err)
			must(writeScreenshotImage(img, "integration_test_vfx_parameter_editor.png"))
			click("saveEffect")
			state, err := w.AutomationState(false)
			must(err)
			data, err := fs.ReadFile(state["path"].(string))
			must(err)
			rain, err := vfx.Decode(data)
			must(err)
			if len(rain.Parameters) == 0 || rain.Parameters[len(rain.Parameters)-1].Default != .85 ||
				len(rain.Layers[2].Bindings) == 0 || rain.Layers[2].Bindings[0] != (vfx.Binding{Target: "size", Parameter: "rippleScale"}) {
				fail("saving the preview lost its binding or saved the override")
			}
			click("fxParamResetSelected")
		case 99:
			if get("fxPreviewFloat").UI.ToInput().Text() != "0.85" {
				fail("reset did not restore authored defaults")
			}
			get("fxParamSlider").UI.ToSlider().SetValue(.5)
			click("fxParamReset")
			click("copyTrack")
			get("vfxPreset").UI.ToSelect().PickOptionByLabel("violet-ascension")
		case 102:
			get("importFolder").UI.ToInput().SetTextWithoutEvent("Weather/Rain")
			click("pasteTrack")
		case 105:
			checkLayers(layers + 2)
			state, err := w.AutomationState(true)
			must(err)
			f, err := vfx.Decode(state["data"].([]byte))
			must(err)
			l, ok := f.Layer("Weather/Rain/Ripples")
			if !ok || l.Events[0].Source != "Weather/Rain/Drizzle" || l.Bindings[0].Parameter != "Weather/Rain/rippleScale" {
				fail("paste lost dependencies")
			}
			click("layerLock")
		case 107:
			if get("layerLock").InnerLabel().Text() != "Unlock" {
				fail("lock did not apply")
			}
			click("undoEffect")
		case 109:
			click("undoEffect")
		case 112:
			checkLayers(layers)
			get("trackList").Children[4].Children[0].UI.ExecuteEvent(ui.EventTypeClick)
		case 115:
			submit("trackGroup", "Magic/Charge")
		case 118:
			if get("folderFilter").UI.ToSelect().Value() != "Magic/Charge" {
				fail("folder selection missing")
			}
			m := ed.StageView().Manager()
			m.ClearSelection()
			actor := m.AddEntity("Animated source", matrix.Vec3{2, 0, 0})
			actor.StageData.ShaderData = shader_data_registry.Create("pbr_skinned")
			skin := actor.StageData.ShaderData.SkinningHeader()
			skin.CreateBones([]int32{7})
			joint = &skin.FindBone(7).Transform
			joint.Initialize(host.WorkGroup())
			joint.SetParent(&actor.Transform)
			joint.SetLocalPosition(matrix.Vec3{})
			m.SelectEntity(actor)
			get("previewJoint").UI.ToInput().SetTextWithoutEvent("7")
			click("followStage")
			click("showVolume")
			get("scrub").UI.ToSlider().SetValue(.34)
			get("vfxSide").UIPanel.ScrollToChild(get("showVolume").UI)
		case 120:
			checkPreview(rendering.RenderLayerVFXPreview)
			joint.SetLocalPosition(matrix.Vec3{.25, .2, 0})
			click("playback")
			environment().PickOptionByLabel("Stage")
		case 123:
			checkPreview(rendering.RenderLayerVFXPreview | rendering.RenderLayerWorld)
			if _, red := previewPixels("integration_test_vfx_stage.png"); red < 100 {
				fail("stage environment did not render the sphere with the VFX camera")
			}
			environment().PickOptionByLabel("Empty")
		case 128:
			checkPreview(rendering.RenderLayerVFXPreview)
			state, err := w.AutomationState(false)
			must(err)
			if state["stageJoint"] != int32(7) || state["sourcePosition"] != (matrix.Vec3{2.25, .2, 0}) || state["volume"] != true {
				fail(fmt.Sprintf("follow joint failed: %v", state))
			}
			if _, red := previewPixels("integration_test_vfx_production.png"); red > 100 {
				fail("following the joint brought the stage back into the empty preview")
			}
		case 134, 140:
			state, err := w.AutomationState(true)
			must(err)
			f, err := vfx.Decode(state["data"].([]byte))
			must(err)
			layer := f.Layers[3]
			if frame == 134 && layer.Offset.Length() < .1 || frame == 140 && matrix.Abs(layer.Radius-1.46) < .1 {
				fail(fmt.Sprintf("volume drag did not apply at %d: %v, %v", frame, layer.Offset, layer.Radius))
			}
			click("undoEffect")
		case 142:
			click("detachStage")
			click("showVolume")
		case 145:
			checkPreview(rendering.RenderLayerVFXPreview)
			state, err := w.AutomationState(false)
			must(err)
			if state["stageEntity"] != "" || state["volume"] != false {
				fail("stage source still bound")
			}
			environment().PickOptionByLabel("Stage")
			click("grid")
		case 147:
			checkPreview(rendering.RenderLayerVFXPreview | rendering.RenderLayerWorld)
			if !get("grid").HasClass("active") {
				fail("preview grid did not turn on")
			}
			closePreview()
			w.Open()
		case 151:
			checkPreview(rendering.RenderLayerVFXPreview)
			if environment().Name() != "Empty" || get("grid").HasClass("active") {
				fail("reopening VFX kept the previous preview environment")
			}
			closePreview()
			w.Shutdown()
			ed.cleanup()
			os.Exit(0)
		}
		host.RunAfterFrames(1, advance)
	}
	host.RunAfterFrames(1, advance)
}
