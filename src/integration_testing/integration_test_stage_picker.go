//go:build editor

package integration_testing

import (
	"fmt"
	"os"
	"slices"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_overlay/context_menu"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/editor_stage_manager/editor_stage_view"
	"kaijuengine.com/editor/editor_workspace/stage_workspace"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/assets"
	"kaijuengine.com/engine/markers"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
)

func init() { tests["stage-overlap-picker"] = testStageOverlapPicker }

type overlapPickerEditor struct {
	*workspaceTestEditor
	stage stage_workspace.StageWorkspace
}

func (e *overlapPickerEditor) BlurInterface()  { e.stage.Blur() }
func (e *overlapPickerEditor) FocusInterface() { e.stage.Focus() }

func testStageOverlapPicker(host *engine.Host) {
	win := host.Window
	win.EnableScriptedInput()
	base, err := newWorkspaceTestEditor(host)
	if err != nil {
		panic(err)
	}
	ed := &overlapPickerEditor{workspaceTestEditor: base}
	if err := ed.stage.Initialize(ed); err != nil {
		panic(err)
	}
	ed.stage.Open()
	host.Updater.AddUpdate(ed.stage.Update)
	view := ed.StageView()
	m := view.Manager()
	mat, err := host.MaterialCache().Material(assets.MaterialDefinitionEditorPicking)
	if err != nil {
		panic(err)
	}
	var hits []*editor_stage_manager.StageEntity
	add := func(n int) {
		for range n {
			i := len(hits)
			e := createPickingCube(host, m, mat, fmt.Sprintf("Layer %d", i), matrix.Vec3{0, 0, -matrix.Float(i) * 2}, matrix.Vec3One())
			hits = append(hits, e)
		}
	}
	frame := 14
	then := func(f func()) { host.RunAfterFrames(frame, f); frame += 5 }
	click := func(button int) {
		then(func() { win.Mouse.SetDown(button) })
		then(func() { win.Mouse.SetUp(button) })
	}
	check := func(i int) { then(func() { assertSelectionOrder(m, hits[i:i+1], fmt.Sprintf("layer %d", i)) }) }
	var x, y float32
	move := func(dx, dy float32) {
		win.Mouse.SetPosition(x+win.ScalePixels(dx), y+win.ScalePixels(dy), float32(win.Width()), float32(win.Height()))
	}
	then(func() { view.SetCameraMode(editor_controls.EditorCameraMode2d); add(3) })
	then(func() { left, top, w, h := view.ViewportRect(); x, y = left+w/2, top+h/2; move(0, 0) })
	then(func() { view.EnableTransformTool(editor_stage_view.ToolStateMove) })
	for _, i := range []int{0, 1, 2, 0} {
		click(hid.MouseButtonLeft)
		check(i)
	}
	center := func() matrix.Vec2 { return view.ViewportSize().Scale(.5) }
	then(func() {
		if _, ok := view.PicksAtViewportPoint(center()); ok {
			panic("accepted a sample before rendering")
		}
	})
	then(func() {
		got, ok := view.PicksAtViewportPoint(center())
		if !ok || !slices.Equal(got, hits) {
			panic(fmt.Sprintf("pick_all ready %v, got %d layers", ok, len(got)))
		}
	})
	click(hid.MouseButtonRight)
	then(func() {
		if !context_menu.IsOpen() {
			panic("missing entity picker")
		}
		move(30, 35)
	})
	click(hid.MouseButtonLeft)
	check(1)
	then(func() { move(0, 0) })
	click(hid.MouseButtonLeft)
	check(2)
	then(ed.History().Undo)
	check(1)
	then(ed.History().Redo)
	check(2)
	then(func() { add(70) })
	click(hid.MouseButtonRight)
	then(func() {
		if !context_menu.IsOpen() {
			panic("missing scrollable picker")
		}
		move(30, 0)
	})
	then(func() { win.Mouse.SetScroll(0, -100) })
	then(func() {
		win.Mouse.SetPosition(x+win.ScalePixels(30), float32(win.Height())-win.ScalePixels(14), float32(win.Width()), float32(win.Height()))
	})
	click(hid.MouseButtonLeft)
	check(72)
	then(func() { move(0, 0) })
	click(hid.MouseButtonRight)
	then(func() {
		if !context_menu.IsOpen() {
			panic("missing picker before Escape")
		}
		win.Keyboard.SetKeyDownUp(hid.KeyboardKeyEscape)
	})
	then(func() {
		if context_menu.IsOpen() {
			panic("Escape left picker open")
		}
	})
	check(72)
	then(func() {
		view.SetCameraMode(editor_controls.EditorCameraMode3d)
		move(0, 0)
	})
	click(hid.MouseButtonRight)
	then(func() {
		if !context_menu.IsOpen() {
			panic("missing 3D picker")
		}
		move(-55, 0)
	})
	click(hid.MouseButtonLeft)
	check(72)
	then(func() {
		if context_menu.IsOpen() {
			panic("outside click did not close picker")
		}
		move(0, 0)
		win.Mouse.SetDown(hid.MouseButtonRight)
	})
	then(func() { win.Keyboard.SetKeyDown(hid.KeyboardKeyW) })
	then(func() { win.Keyboard.SetKeyUp(hid.KeyboardKeyW); win.Mouse.SetUp(hid.MouseButtonRight) })
	then(func() {
		if context_menu.IsOpen() {
			panic("fly movement opened picker")
		}
		view.SetCameraMode(editor_controls.EditorCameraMode2d)
		for _, kind := range []markers.Kind{markers.Sound, markers.Music} {
			e := m.AddEntity("Audio", matrix.Vec3{0, 0, -1})
			m.AttachMarker(e, kind)
			hits = append(hits, e)
		}
	})
	// Switching back to 2D invalidates the old camera's GPU sample.
	then(func() { view.PicksAtViewportPoint(center()) })
	then(func() {
		got, ok := view.PicksAtViewportPoint(center())
		if !ok || len(got) != len(hits) || !slices.Contains(got, hits[73]) || !slices.Contains(got, hits[74]) {
			panic(fmt.Sprintf("mixed hits: %d", len(got)))
		}
	})
	then(func() { ed.stage.Close(); ed.cleanup(); fmt.Println("Stage overlap picker passed"); os.Exit(0) })
}
