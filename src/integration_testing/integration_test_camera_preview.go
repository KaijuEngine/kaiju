//go:build editor && debug

package integration_testing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"kaijuengine.com/automation/session"
	"kaijuengine.com/editor"
	"kaijuengine.com/editor/codegen/entity_data_binding"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	cameraData "kaijuengine.com/engine_entity_data/engine_entity_data_camera"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() {
	tests["camera-preview"] = integrationCameraPreview
	tests["stage-preview-pin"] = integrationStagePreviewPin
	tests["stage-axes"] = integrationStageAxes
}

// Exercise the actual Stage renderer and read the inset independently of the UI.
func integrationCameraPreview(host *engine.Host) {
	root := automationEditorFixture()
	if err := os.WriteFile(filepath.Join(root, "database", "project.json"), []byte(`{"Name":"Fixture","Display":{"Aspect":"16:9"},"PreviewPresets":"Phone=9:20, Tablet=4:3"}`), 0644); err != nil {
		panic(err)
	}
	h, cleanup, err := editor.IntegrationAutomation(host, root)
	if err != nil {
		panic(err)
	}
	host.RunAfterFrames(6, func() {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			run := func(script string) {
				req, _ := json.Marshal(session.Args{"script": script})
				if _, err := h(ctx, "execute", req); err != nil {
					panic(err)
				}
			}
			capture := func(source string, w, hgt int) []byte {
				res, err := h(ctx, "capture", json.RawMessage(`{"target":"camera_preview","settle":4}`))
				if err != nil {
					panic(err)
				}
				cfg, err := png.DecodeConfig(bytes.NewReader(res.PNG))
				if err != nil || cfg.Width != w || cfg.Height != hgt || res.Data.(session.Args)["source"] != source {
					panic(fmt.Sprintf("unexpected camera capture %v %v %v", cfg, res.Data, err))
				}
				return res.PNG
			}
			run(`kaiju.viewport.camera{preset="Phone"}`)
			capture("default", 576, 1280)
			run(`kaiju.viewport.camera{width=640,height=360}`)
			capture("default", 640, 360)
			run(`assert(kaiju.stage.current():summary().count==0)
				local c=kaiju.viewport.camera_status()
				assert(c.pinned and c.source=="default" and c.mainCount==0)`)
			run(`kaiju.stage.current():create("cube",{name="Target",position=vec3(0,0,-3)})`)
			a := capture("default", 640, 360)
			run(`kaiju.stage.current():create("camera",{name="Main",position=vec3(0,0,5),fields={IsMainCamera=true}})`)
			if bytes.Equal(a, capture("main", 640, 360)) {
				panic("main camera did not change the rendered image")
			}
			run(`kaiju.stage.current():get("Main"):delete()`)
			capture("default", 640, 360)
			run(`kaiju.history.undo()`)
			run(`kaiju.viewport.camera{width=640,height=480}`)
			capture("main", 640, 480)
			run(`kaiju.viewport.camera{}`)
			run(`assert(not kaiju.viewport.camera_status().pinned)`)
			host.RunOnMainThread(func() { cleanup(); os.RemoveAll(root); fmt.Println("camera-preview passed"); os.Exit(0) })
		}()
	})
}

// Check toolbar switching and pointer routing through the signed axis widget.
func integrationStageAxes(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	var stage stage_workspace.StageWorkspace
	if err := stage.Initialize(ed); err != nil {
		panic(err)
	}
	stage.Open()
	host.Updater.AddUpdate(stage.Update)
	view := ed.StageView()
	cam := view.Camera().Camera().(*cameras.TurntableCamera)
	cam.SetYawPitchZoom(25, -18, 6)
	cam.SetLookAt(matrix.Vec3Zero())
	man := view.Manager()
	e := man.AddEntity("Camera", matrix.Vec3Zero())
	e.Transform.SetRotation(matrix.Vec3{0, -35, 0})
	settings := cameraData.NewCameraDataBinding()
	entry := entity_data_binding.ToDataBinding("Camera", &settings)
	entry.Gen.RegisterKey = cameraData.BindingKey()
	e.AddDataBinding(&entry)
	man.SelectEntity(e)
	host.RunAfterFrames(8, func() {
		if view.LocalAxes() {
			panic("expected world default")
		}
		el, _ := stage.Doc.GetElementById("transformSpace")
		el.UI.ExecuteEvent(ui.EventTypeClick)
		view.EnableTransformTool(editor_stage_view.ToolStateMove)
	})
	// Pane coordinates relative to the widget center, positive Y up.
	move := func(dx, dy matrix.Float) {
		left, top, w, _ := view.ViewportRect()
		s := host.UIScale()
		win := host.Window
		win.Mouse.MoveTo(left+w-(58-float32(dx))*s, top+(58-float32(dy))*s, float32(win.Width()), float32(win.Height()))
	}
	host.RunAfterFrames(12, func() {
		move(35*cam.Right().X(), 35*cam.Up().X())
	})
	host.RunAfterFrames(16, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_stage_axes.png"); err != nil {
			panic(err)
		}
		host.Window.Mouse.SetDown(hid.MouseButtonLeft)
	})
	host.RunAfterFrames(19, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(23, func() {
		if !view.LocalAxes() || !matrix.Vec3ApproxTo(cam.Position(), matrix.Vec3{6, 0, 0}, .0001) ||
			!man.HasSelection() || man.LastSelected() != e || !e.Transform.WorldPosition().IsZero() {
			panic(fmt.Sprintf("local %v camera %v selection %d", view.LocalAxes(), cam.Position(), len(man.Selection())))
		}
		// At +X the projected ends coincide. Click the hub to look from -X.
		move(0, 0)
	})
	host.RunAfterFrames(25, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(27, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(30, func() {
		if !matrix.Vec3ApproxTo(cam.Position(), matrix.Vec3{-6, 0, 0}, .0001) {
			panic("center click failed to reverse view")
		}
		move(0, 35)
	})
	// Start on the Y tip, leave the disc and release. The drag must win
	// over the snap, keep the target fixed and never pick the scene.
	host.RunAfterFrames(32, func() { host.Window.Mouse.SetDown(hid.MouseButtonLeft) })
	host.RunAfterFrames(34, func() { move(-45, 15) })
	var during matrix.Vec3
	host.RunAfterFrames(37, func() {
		during = cam.Position()
		if matrix.Abs(during.Y()) < .1 || matrix.Abs(during.Z()) < .1 {
			panic("orbit did not follow pointer")
		}
		move(-108, -35)
	})
	host.RunAfterFrames(40, func() { host.Window.Mouse.SetUp(hid.MouseButtonLeft) })
	host.RunAfterFrames(43, func() {
		if during.Distance(cam.Position()) < 1 || !cam.LookAt().IsZero() || !matrix.ApproxTo(cam.Position().Length(), 6, .0001) ||
			matrix.Abs(cam.ViewForward().Y()) > .99 || !man.HasSelection() || man.LastSelected() != e ||
			!e.Transform.WorldPosition().IsZero() || e.Transform.Rotation() != (matrix.Vec3{0, -35, 0}) {
			panic(fmt.Sprintf("orientation drag lost focus or changed the scene: camera %v target %v", cam.Position(), cam.LookAt()))
		}
		stage.Close()
		stage.Shutdown()
		ed.cleanup()
		fmt.Println("stage-axes passed")
		os.Exit(0)
	})
}

// Exercise the actual pin menu after changing project settings in an open editor.
func integrationStagePreviewPin(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	var stage stage_workspace.StageWorkspace
	if err := stage.Initialize(ed); err != nil {
		panic(err)
	}
	stage.Open()
	host.Updater.AddUpdate(stage.Update)
	click := func(id string) {
		el, ok := stage.Doc.GetElementById(id)
		if !ok || !el.UI.IsActive() {
			panic("missing " + id)
		}
		el.UI.ExecuteEvent(ui.EventTypeClick)
	}
	check := func(w, h int) {
		s := ed.StageView().CameraPreviewStatus()
		cam := ed.StageView().CameraPreviewRenderView().Camera().(cameras.Camera)
		if s.Source != "main" || !matrix.ApproxTo(cam.Width()/cam.Height(), float32(w)/float32(h), .0001) {
			panic("distorted camera preview")
		}
		if !s.Pinned || s.Width != w || s.Height != h || ed.StageView().Manager().CameraViewport != [2]int{w, h} {
			panic(fmt.Sprintf("unexpected Stage camera %+v", s))
		}
	}
	host.RunAfterFrames(8, func() {
		ed.project.Settings.Display.Aspect = "9:16"
		ed.project.Settings.Display.Locked = true
		ed.project.Settings.PreviewPresets = "9:16, Tablet=4:3"
		man := ed.StageView().Manager()
		e := man.AddEntity("Ortho", matrix.Vec3{0, 0, 10})
		settings := cameraData.NewCameraDataBinding()
		settings.Type = cameraData.CameraTypeOrthographic
		settings.IsMainCamera = true
		settings.Width, settings.Height = 12.8, 7.2
		entry := entity_data_binding.ToDataBinding("", &settings)
		entry.Gen.RegisterKey = cameraData.BindingKey()
		e.AddDataBinding(&entry)
		man.SelectEntity(e)
	})
	var alignedView matrix.Mat4
	host.RunAfterFrames(12, func() {
		cam := ed.StageView().Camera().Camera().(*cameras.TurntableCamera)
		cam.SetYawPitchZoom(35, -20, 6)
		cam.SetLookAt(matrix.Vec3Zero())
		alignedView = cam.View()
		if _, ok := stage.AlignSelectedEntityWithView(); !ok {
			panic("failed to align selected camera")
		}
	})
	// Let Stage refresh the selected preview before the menu takes focus.
	host.RunAfterFrames(14, func() {
		preview := ed.StageView().CameraPreviewRenderView().Camera().(cameras.Camera)
		if !matrix.Mat4ApproxTo(preview.View(), alignedView, .0001) {
			panic(fmt.Sprintf("aligned preview %v does not match Stage view %v", preview.View(), alignedView))
		}
		click("stageViewMode")
	})
	host.RunAfterFrames(17, func() {
		s := ed.StageView().CameraPreviewStatus()
		if s.Source != "selection" || s.Width != 720 || s.Height != 1280 || ed.StageView().CameraPreviewAspect() != 9.0/16 {
			panic(fmt.Sprintf("unexpected selected camera %+v", s))
		}
		label, ok := stage.Doc.GetElementById("viewMain-PinPreset-text")
		if !ok || label.InnerLabel().Text() != "Pin preview  9:16" {
			panic("missing project ratio in Stage menu")
		}
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err = writeScreenshotImage(img, "integration_test_portrait_pin.png"); err != nil {
			panic(err)
		}
		click("viewMain-PinPreset")
	})
	host.RunAfterFrames(22, func() {
		check(720, 1280)
		ed.project.Preview.Shared = "Tablet"
	})
	host.RunAfterFrames(30, func() {
		check(1280, 960)
		ed.project.Preview.Stage = "9:16"
	})
	host.RunAfterFrames(38, func() {
		check(720, 1280)
		click("stageViewMode")
		click("viewMain-PinPreset")
		if ed.StageView().ProjectPreviewPinned() {
			panic("failed to unpin")
		}
		ed.cleanup()
		fmt.Println("stage-preview-pin passed")
		os.Exit(0)
	})
}
