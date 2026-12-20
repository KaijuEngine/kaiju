//go:build editor && debug

package integration_testing

import (
	"fmt"
	"log/slog"
	"os"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view/transform_tools"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/ui"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/rendering"
	"kaijuengine.com/rendering/lighting"
)

func init() {
	tests["gizmos"] = integrationTestGizmos
	tests["stage-gizmos"] = integrationTestStageGizmos
}

func integrationTestGizmos(host *engine.Host) {
	transform_tools.PreviewGizmos(host)
	host.RunAfterFrames(12, func() {
		img, err := captureScreenshotImage(host)
		if err != nil {
			panic(err)
		}
		if err := writeScreenshotImage(img, "integration_test_gizmos.png"); err != nil {
			panic(err)
		}
		// Check the white center dot or diamond. The active screen-space
		// rotation dial dims the pad, so check its bright rim instead.
		w, h := img.Bounds().Dx(), img.Bounds().Dy()
		for i := range 6 {
			x, y := (2*(i%3)+1)*w/6, (2*(i/3)+1)*h/4
			if i == 4 {
				x += 113 * w / host.Window.Width()
			}
			pixel := img.RGBAAt(x, y)
			if min(pixel.R, pixel.G, pixel.B) < 160 {
				slog.Error("Missing transform handle", "sample", i, "pixel", pixel)
				os.Exit(1)
			}
		}
		os.Exit(0)
	})
}

// Exercise the stage toolbar, selection, actual pointer capture and history
// above an opaque cube. An offset pane catches window-relative drawing bugs.
func integrationTestStageGizmos(host *engine.Host) {
	ed, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	fail := func(msg string) { ed.cleanup(); panic("stage-gizmos: " + msg) }
	ed.settings.Gizmo = editor_settings.DefaultGizmoSettings()
	ed.settings.ShowGrid = true
	var stage stage_workspace.StageWorkspace
	if err := stage.Initialize(ed); err != nil {
		fail(err.Error())
	}
	stage.Open()
	host.Updater.AddUpdate(stage.Update)
	view, win := ed.StageView(), host.Window
	cam := view.Camera().Camera().(*cameras.TurntableCamera)
	cam.SetYawPitchZoom(0, 0, 4)
	cam.SetLookAt(matrix.Vec3Zero())
	cube, ok := stage.CreatePrimitive(rendering.PrimitiveMeshTexturableCube)
	if !ok {
		fail("could not create a cube")
	}
	move := func(dx, dy float32) {
		left, top, w, h := view.ViewportRect()
		win.Mouse.SetPosition(left+w*.5+dx, top+h*.5+dy, float32(win.Width()), float32(win.Height()))
	}
	checkAA := func(paused bool) {
		pane := view.ViewportRenderView(editor_stage_view.StageViewportPerspective)
		if pane == nil {
			fail("missing perspective viewport")
		}
		opts := pane.Options()
		if !opts.TemporalAA || opts.TemporalAAPaused != paused {
			fail(fmt.Sprintf("TAA enabled=%t, paused=%t, expected paused=%t", opts.TemporalAA, opts.TemporalAAPaused, paused))
		}
	}
	modes := []editor_stage_view.ToolState{
		editor_stage_view.ToolStateMove, editor_stage_view.ToolStateRotate,
		editor_stage_view.ToolStateScale, editor_stage_view.ToolStateUnified,
	}
	for i, mode := range modes {
		start := 12 + 20*i
		host.RunAfterFrames(start, func() {
			stage.Doc.GetElementsByGroup("tools")[mode].UI.ExecuteEvent(ui.EventTypeClick)
			if view.TransformToolState() != mode {
				fail("toolbar did not select tool")
			}
			switch mode {
			case editor_stage_view.ToolStateUnified:
				// A shallow view used to fold the red arc back on itself.
				cam.SetYawPitchZoom(9, -21, 4)
				cam.SetLookAt(matrix.Vec3Zero())
				move(-180, 0)
			case editor_stage_view.ToolStateMove:
				move(56, -7) // outside the painted shaft, inside its larger hit target
			default:
				move(0, 0)
			}
		})
		host.RunAfterFrames(start+4, func() {
			checkAA(false)
			if mode == editor_stage_view.ToolStateUnified {
				img, err := captureScreenshotImage(host)
				if err != nil {
					fail(err.Error())
				}
				if err := writeScreenshotImage(img, "integration_test_unified.png"); err != nil {
					fail(err.Error())
				}
				move(-85, 0)
			}
			win.Mouse.SetDown(hid.MouseButtonLeft)
		})
		host.RunAfterFrames(start+7, func() {
			if !view.IsManipulatingGizmo() {
				fail(fmt.Sprintf("mode %d did not acquire handle", mode))
			}
			switch mode {
			case editor_stage_view.ToolStateUnified:
				move(-60, 60)
			case editor_stage_view.ToolStateMove:
				move(115, -22)
			default:
				move(42, -35)
			}
		})
		host.RunAfterFrames(start+12, func() {
			checkAA(true)
			img, err := captureScreenshotImage(host)
			if err != nil {
				fail(err.Error())
			}
			if err := writeScreenshotImage(img, fmt.Sprintf("integration_test_stage_gizmo_%d.png", mode)); err != nil {
				fail(err.Error())
			}
			t := &cube.Transform
			switch mode {
			case editor_stage_view.ToolStateUnified:
				if r := t.WorldRotation(); !matrix.Vec3ApproxTo(r, matrix.Vec3{45, 0, 0}, .1) {
					fail(fmt.Sprintf("expected a 45 degree drag around X, got %v", r))
				}
			case editor_stage_view.ToolStateMove:
				if p := t.WorldPosition(); p.X() <= 0 || p.Y() != 0 || p.Z() != 0 {
					fail(fmt.Sprintf("off-shaft drag did not constrain to X: %v", p))
				}
			case editor_stage_view.ToolStateRotate:
				if matrix.Abs(t.WorldRotation().Z()) < 5 {
					fail("screen roll did not rotate about Z")
				}
			case editor_stage_view.ToolStateScale:
				s := t.WorldScale()
				if s.X() <= 1 || !matrix.Approx(s.X(), s.Y()) || !matrix.Approx(s.X(), s.Z()) {
					fail("uniform scaling failed")
				}
				left, top, w, h := view.ViewportRect()
				x, y := int(left+w*.5), int(top+h*.5)
				red := 0
				for dx := 10; dx < 100; dx++ {
					for dy := -4; dy <= 4; dy++ {
						pixel := img.RGBAAt((x+dx)*img.Bounds().Dx()/win.Width(), (y+dy)*img.Bounds().Dy()/win.Height())
						if int(pixel.R)-int(pixel.G) > 40 && int(pixel.R)-int(pixel.B) > 40 {
							red++
						}
					}
				}
				if red < 50 {
					fail("X shaft was not visible above the viewport image")
				}
			}
			win.Mouse.SetUp(hid.MouseButtonLeft)
		})
		host.RunAfterFrames(start+16, func() {
			if view.IsManipulatingGizmo() {
				fail("release did not end drag")
			}
			checkAA(false)
			ed.History().Undo()
			t := &cube.Transform
			if !t.WorldPosition().Equals(matrix.Vec3Zero()) || !t.WorldRotation().Equals(matrix.Vec3Zero()) || !t.WorldScale().Equals(matrix.Vec3One()) {
				fail("undo did not restore cube")
			}
		})
	}
	// Move a bright cube over black with the camera fixed. Probe the
	// vacated part of the front face before the eight-frame window expires.
	// Escape must restore both the cube and a fresh temporal history.
	start := 12 + 20*len(modes)
	host.RunAfterFrames(start, func() {
		cam.SetYawPitchZoom(0, 0, 4)
		cam.SetLookAt(matrix.Vec3Zero())
		stage.Doc.GetElementsByGroup("tools")[editor_stage_view.ToolStateMove].UI.ExecuteEvent(ui.EventTypeClick)
		view.PreviewLighting(lighting.Default().Default, nil)
		display := view.ViewportDisplay()
		display.Grid.Visible = false
		display.Environment.Background = "custom"
		display.Environment.Color = matrix.Vec3Zero()
		if err := view.SetViewportDisplay(display); err != nil {
			fail(err.Error())
		}
		move(56, -7)
	})
	sample := func() int {
		img, err := captureScreenshotImage(host)
		if err != nil {
			fail(err.Error())
		}
		left, top, w, h := view.ViewportRect()
		p, ok := matrix.Mat4ToScreenSpace(matrix.Vec3{-.32, .32, .5}, cam.View(), cam.Projection(), matrix.NewVec4(left, top, w, h))
		if !ok {
			fail("could not project cube face")
		}
		x := int(p.X()) * img.Bounds().Dx() / win.Width()
		y := int(p.Y()) * img.Bounds().Dy() / win.Height()
		return int(img.RGBAAt(x, y).R)
	}
	var initial, dragged int
	host.RunAfterFrames(start+16, func() {
		initial = sample()
		if initial < 100 {
			fail(fmt.Sprintf("missing bright cube before drag: %d", initial))
		}
		win.Mouse.SetDown(hid.MouseButtonLeft)
	})
	host.RunAfterFrames(start+19, func() { move(135, -22) })
	host.RunAfterFrames(start+23, func() {
		checkAA(true)
		dragged = sample()
		if dragged > 10 {
			fail(fmt.Sprintf("cube trail during drag: %d -> %d", initial, dragged))
		}
		win.Keyboard.SetKeyDown(hid.KeyboardKeyEscape)
	})
	host.RunAfterFrames(start+26, func() {
		win.Keyboard.SetKeyUp(hid.KeyboardKeyEscape)
		win.Mouse.SetUp(hid.MouseButtonLeft)
		checkAA(false)
		restored := sample()
		if view.IsManipulatingGizmo() || !cube.Transform.WorldPosition().IsZero() || matrix.Abs(restored-initial) > 5 {
			fail(fmt.Sprintf("Escape failed to restore the original pose and image: %d -> %d", initial, restored))
		}
		fmt.Printf("Cube red channel before drag %d, during drag %d, after Escape %d\n", initial, dragged, restored)
		stage.Close()
		stage.Shutdown()
		ed.cleanup()
		os.Exit(0)
	})
}
