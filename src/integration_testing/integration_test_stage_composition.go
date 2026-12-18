//go:build editor && debug

package integration_testing

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"weak"

	"kaijuengine.com/editor"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/data_binding_renderer"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/engine/ui/markup"
	"kaijuengine.com/engine/ui/markup/document"
	"kaijuengine.com/engine_entity_data/content_id"
	camera "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	renderer "kaijuengine.com/engine_entity_data/engine_entity_data_sprite"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["stage-composition"] = testStageComposition }

func testStageComposition(host *engine.Host) {
	root := automationEditorFixture()
	var stage *document.Document
	markup.InspectDocument = func(path string, d *document.Document) {
		if filepath.Base(path) == "stage_workspace.go.html" {
			stage = d
		}
	}
	ed, _, closeEditor, err := editor.IntegrationSpriteEditor(host, root)
	markup.InspectDocument = nil
	if err != nil {
		panic(err)
	}
	cleanup := func() { closeEditor(); _ = os.RemoveAll(root) }
	must := func(err error) {
		if err != nil {
			cleanup()
			panic(err)
		}
	}
	check := func(ok bool, msg string) {
		if !ok {
			must(fmt.Errorf("composition at frame %d: %s", host.Frame(), msg))
		}
	}
	fs := ed.ProjectFileSystem()
	must(fs.MkdirAll("Content", 0755))
	img := image.NewNRGBA(image.Rect(0, 0, 40, 40))
	draw.Draw(img, image.Rect(0, 0, 20, 40), image.NewUniform(color.NRGBA{255, 255, 255, 255}), image.Point{}, draw.Src)
	var b bytes.Buffer
	must(png.Encode(&b, img))
	must(fs.WriteFile("Content/Half.png", b.Bytes(), 0644))
	must(ed.Cache().Build(fs))
	tex, err := ed.Cache().Resolve("Content/Half.png")
	must(err)
	ed.Events().OnContentAdded.Execute([]string{tex.Id()})
	view := ed.StageView()
	view.SetCameraMode(editor_controls.EditorCameraMode2d)
	man := view.Manager()
	add := func(name string, x, y float32, order int32, tint matrix.Color) (*editor_stage_manager.StageEntity, *entity_data_binding.EntityDataEntry) {
		e := man.AddEntity(name, matrix.Vec3{x, y, 0})
		data := renderer.SpriteRendererEntityData{Texture: content_id.Texture(tex.Id()), Size: matrix.Vec2{2, 2}, Tint: tint, Opacity: 1, Order: order, Parallax: matrix.Vec2{1, 1}}
		data.FlipX = name == "Under"
		binding := entity_data_binding.ToDataBinding("Sprite Renderer", &data)
		binding.Gen.RegisterKey = renderer.BindingKey()
		e.AddDataBinding(&binding)
		data_binding_renderer.Attached(&binding, weak.Make(host), man, e)
		return e, &binding
	}
	var front, back, right *editor_stage_manager.StageEntity
	var source *entity_data_binding.EntityDataEntry
	win := host.Window
	at := host.RunAfterFrames
	move := func(x, y matrix.Float) {
		l, top, width, height := view.ViewportRect()
		cam := view.Camera().Camera()
		win.Mouse.SetPosition(l+width*(.5+(x-cam.Position()[0])/cam.Width()), top+height*(.5-(y-cam.Position()[1])/cam.Height()), float32(win.Width()), float32(win.Height()))
	}
	drag := func(frame int, x, y, x2, y2 float32) {
		at(frame, func() { move(x, y) })
		at(frame+1, func() { move(x, y); win.Mouse.SetDown(hid.MouseButtonLeft) })
		at(frame+2, func() { move(x2, y2) })
		at(frame+3, func() { move(x2, y2); win.Mouse.SetUp(hid.MouseButtonLeft) })
	}
	run := func(menu, choice string) {
		actionFound := false
		view.StopInteractiveTool()
		check(view.BeginComposition(func(options []editor_stage_view.ToolAction) {
			for _, a := range options {
				if strings.HasPrefix(a.Label, choice) {
					a.Run()
					actionFound = true
					return
				}
			}
		}), "unable to resume composition")
		for _, a := range view.InteractiveControls().Toolbar {
			if a.Label == menu {
				a.Run()
			}
		}
		check(actionFound, "missing action "+choice)
	}
	at(4, func() {
		back, _ = add("Under", -2, 0, 0, matrix.Color{1, .32, .08, 1})
		front, source = add("Front", -2, 0, 1, matrix.Color{.08, .65, 1, 1})
		right, _ = add("Right", 2, 1, 2, matrix.Color{.29, 1, .4, 1})
		man.ClearSelection()
		button, ok := stage.GetElementById("compose")
		check(ok && button.UI.IsActive(), "missing Compose")
		check(view.ViewportLabel(editor_stage_view.StageViewportPerspective) == "2D", "wrong 2D viewport label")
		button.UI.ExecuteEvent(ui.EventTypeClick)
		check(view.InteractiveToolLabel() == "Compose", "inactive Compose")
	})
	drag(7, -1.5, 0, -1.5, 0)
	at(11, func() {
		check(man.IsSelected(front), "geometric pick missed front")
		win.Keyboard.SetKeyDown(hid.KeyboardKeyLeftAlt)
	})
	drag(12, -1.5, 0, -1.5, 0)
	at(16, func() {
		win.Keyboard.SetKeyUp(hid.KeyboardKeyLeftAlt)
		check(man.IsSelected(back), "overlap cycle missed rear")
		man.ClearSelection()
		run("Pick", "Ignore transparent")
	})
	drag(18, -1.5, 0, -1.5, 0)
	at(22, func() { check(man.IsSelected(back), "alpha pick missed rear") })
	drag(23, -3.6, -1.4, 3.6, 2.4)
	at(27, func() {
		check(len(man.Selection()) == 3, "rectangle did not select all three")
		run("Arrange", "Align bottom")
		check(matrix.Abs(right.Transform.WorldPosition()[1]) < .001, "bottom align")
		ed.History().Undo()
		check(matrix.Abs(right.Transform.WorldPosition()[1]-1) < .001, "undo alignment")
		man.ClearSelection()
		man.SelectEntity(front)
	})
	drag(29, -2, 0, -2.5, .5)
	at(33, func() {
		s, ok := data_binding_renderer.SpriteSettings(source)
		check(ok && s.OverridePivot && s.Pivot.Distance(matrix.Vec2{10, 10}) < .01, fmt.Sprintf("pivot %v at %v", s.Pivot, front.Transform.WorldPosition()))
		ed.History().Undo()
		s, _ = data_binding_renderer.SpriteSettings(source)
		check(!s.OverridePivot && front.Transform.WorldPosition().AsVec2().Distance(matrix.Vec2{-2, 0}) < .001, "undo pivot")
	})
	drag(35, -1, 1, 0, 2)
	at(39, func() {
		check(front.Transform.Scale().AsVec2().Distance(matrix.Vec2{1.5, 1.5}) < .001, "corner resize")
		check(front.Transform.WorldPosition().AsVec2().Distance(matrix.Vec2{-1.5, .5}) < .001, "fixed opposite corner")
		ed.History().Undo()
		run("Snap", "Sprite centers")
	})
	drag(41, -2.5, 0, -2.1, .98)
	at(45, func() {
		p := front.Transform.WorldPosition()
		check(matrix.Abs(p[1]-1) < .001, fmt.Sprintf("center snap %v", p))
		run("Snap", "Add vertical")
	})
	drag(47, .5, 0, .5, 0)
	at(51, func() {
		ed.Settings().Snapping.RotateIncrement = 15
		run("Snap", "Rotation")
	})
	at(53, func() {
		move(-1.6, 2+win.ScalePixels(24)*view.Camera().Camera().Height()/view.ViewportSize()[1])
		win.Mouse.SetDown(hid.MouseButtonLeft)
	})
	at(54, func() { move(-.2, 1.75) })
	at(55, func() { win.Mouse.SetUp(hid.MouseButtonLeft) })
	at(56, func() {
		check(matrix.Abs(front.Transform.Rotation()[2]+60) < .01, fmt.Sprintf("rotation snap %v", front.Transform.Rotation()))
		ed.History().Undo()
		cam := man.AddEntity("Frame", matrix.Vec3{0, 0, 4})
		data := camera.NewCameraDataBinding()
		data.Width, data.Height, data.IsMainCamera, data.Type = 8, 6, true, camera.CameraTypeOrthographic
		// Unpinned guides must follow the reference aspect, even in a 16:9 window.
		data.ReferenceWidth, data.ReferenceHeight, data.FitMode = 400, 300, camera.FitHeight
		binding := entity_data_binding.ToDataBinding("Camera", &data)
		binding.Gen.RegisterKey = camera.BindingKey()
		cam.AddDataBinding(&binding)
		run("Snap", "Camera frame")
	})
	drag(58, -2.1, 1, -3.45, 1)
	at(62, func() {
		check(matrix.Abs(front.Transform.WorldPosition()[0]+3) < .001, fmt.Sprintf("camera edge %v", front.Transform.WorldPosition()))
		ed.History().Undo()
	})
	at(68, func() {
		capture, err := captureScreenshotImage(host)
		must(err)
		must(os.MkdirAll(".cache", 0755))
		must(writeScreenshotImage(capture, ".cache/integration_test_stage_composition.png"))
		check(view.InteractiveToolLabel() == "Compose", "lost tool")
		view.StopInteractiveTool()
		cleanup()
		fmt.Println("stage-composition passed: 2D toolbar, overlap cycle, alpha pick, rectangle, align, pivot, resize, undo, snap and guide")
		os.Exit(0)
	})
}
