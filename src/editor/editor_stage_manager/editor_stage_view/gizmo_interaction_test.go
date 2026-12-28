package editor_stage_view

import (
	"runtime"
	"testing"

	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/editor/project"
	"kaijuengine.com/engine"
	"kaijuengine.com/matrix"
	"kaijuengine.com/platform/hid"
	"kaijuengine.com/platform/windowing"
	"kaijuengine.com/rendering"
)

func gizmoTestView(mode ToolState) (*StageView, *editor_stage_manager.StageEntity) {
	v := stageViewWithTestWindow()
	v.host = engine.NewHost("gizmo test", nil, nil)
	v.host.Window = windowing.NewHeadless(800, 600)
	history := &memento.History{}
	history.Initialize(10)
	v.manager.Initialize(v.host, history, nil)
	settings := &editor_settings.Settings{Gizmo: editor_settings.DefaultGizmoSettings()}
	v.transformMan.Initialize(v, history, settings)
	entity := v.manager.AddEntityWithId("cube", "Cube", matrix.Vec3Zero())
	v.manager.SelectEntity(entity)
	v.EnableTransformTool(mode)
	history.Clear()
	return v, entity
}

func gizmoInput(v *StageView, x, y matrix.Float, button int, keys ...int) {
	w := v.host.Window
	w.Mouse.MoveTo(float32(x), float32(y), 800, 600)
	switch button {
	case hid.MousePress:
		w.Mouse.SetDown(hid.MouseButtonLeft)
	case hid.MouseRelease:
		w.Mouse.SetUp(hid.MouseButtonLeft)
	}
	for _, key := range keys {
		w.Keyboard.SetKeyDown(key)
	}
	v.transformMan.Update(v.host, &project.Project{})
	w.Mouse.EndUpdate()
	w.Keyboard.EndUpdate()
}

func TestLocalGizmoFollowsRotatedSelection(t *testing.T) {
	for _, mode := range []ToolState{ToolStateMove, ToolStateScale} {
		v, e := gizmoTestView(mode)
		e.Transform.SetRotation(matrix.Vec3{0, 0, 90})
		if v.LocalAxes() || !v.SetLocalAxes(true) {
			t.Fatal("expected world default and local switch")
		}
		// Local X is world Y. Drag the vertical handle upward.
		gizmoInput(v, 400, 237, hid.MousePress)
		if !v.IsManipulatingGizmo() || v.SetLocalAxes(false) {
			t.Fatal("space changed mid-drag")
		}
		gizmoInput(v, 400, 207, hid.MouseRepeat)
		gizmoInput(v, 400, 207, hid.MouseRelease)
		if mode == ToolStateScale {
			s := e.Transform.Scale()
			if s.X() <= 1 || !matrix.Approx(s.Y(), 1) || !matrix.Approx(s.Z(), 1) {
				t.Fatalf("local scale %v", s)
			}
		} else if p := e.Transform.WorldPosition(); p.Y() <= 0 || matrix.Abs(p.X()) > .0001 {
			t.Fatalf("local move %v", p)
		}
		v.transformMan.history.Undo()
		if !e.Transform.WorldPosition().IsZero() || e.Transform.Scale() != matrix.Vec3One() {
			t.Fatal("undo lost original pose")
		}
	}
}

func TestTransformPausesAllStageViewsDuringDrag(t *testing.T) {
	v, _ := gizmoTestView(ToolStateMove)
	v.stageViewports = []stageRenderViewport{
		{Kind: StageViewportPerspective, camera: &v.camera, bounds: v.viewport},
		{Kind: StageViewportTop, camera: &v.camera, bounds: v.viewport},
	}
	for i := range v.stageViewports {
		v.ensureStageRenderTarget(&v.stageViewports[i])
	}
	main, top := v.stageViewports[0].renderView, v.stageViewports[1].renderView
	top.SetTemporalAA(false)
	check := func(paused bool) {
		t.Helper()
		for _, view := range []*rendering.RenderView{main, top, v.cameraPreview.renderView} {
			if view != nil {
				opts := view.Options()
				if opts.TemporalAAPaused != paused || opts.TemporalAA != (view != top) {
					t.Fatalf("%s: enabled=%t paused=%t, expected paused=%t", opts.Name, opts.TemporalAA, opts.TemporalAAPaused, paused)
				}
			}
		}
	}
	check(false)
	gizmoInput(v, 469, 307, hid.MousePress)
	check(true)
	v.ensureCameraPreviewRenderView()
	if v.cameraPreview.renderView == nil {
		t.Fatal("missing camera preview")
	}
	gizmoInput(v, 499, 307, hid.MouseRepeat)
	check(true)
	gizmoInput(v, 499, 307, hid.MouseRelease)
	check(false)
	changed := 0
	v.manager.OnTransformsChanged.Add(func() { changed++ })
	v.transformMan.history.Undo()
	v.transformMan.history.Redo()
	if changed != 2 {
		t.Fatalf("undo/redo emitted %d transform changes", changed)
	}
	v.vertexSnap.transformManager = &v.transformMan
	v.vertexSnap.dragging = true
	v.transformMan.setupMemento()
	check(true)
	v.Close()
	check(false)
	if v.vertexSnap.IsBusy() {
		t.Fatal("vertex drag survived close")
	}
}

func TestGizmoCommitOnceCancelAndUndo(t *testing.T) {
	v, e := gizmoTestView(ToolStateMove)
	gizmoInput(v, 469, 307, hid.MousePress)
	if !v.IsManipulatingGizmo() {
		t.Fatal("missed 7 px from shaft")
	}
	gizmoInput(v, 499, 307, hid.MouseRepeat)
	p := e.Transform.WorldPosition()
	if p.X() <= 0 || p.Y() != 0 || p.Z() != 0 {
		t.Fatalf("off-axis move %v", p)
	}
	gizmoInput(v, 529, 307, hid.MouseRepeat, hid.KeyboardKeyLeftShift)
	if got := e.Transform.WorldPosition().X(); !matrix.ApproxTo(got, p.X()*1.1, .001) {
		t.Fatalf("shift jumped to %g from %v", got, p)
	}
	v.host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyLeftShift)
	gizmoInput(v, 529, 307, hid.MouseRepeat, hid.KeyboardKey2, hid.KeyboardKeyPeriod, hid.KeyboardKey5)
	gizmoInput(v, 529, 307, hid.MouseRelease)
	if v.IsManipulatingGizmo() || e.Transform.WorldPosition() != matrix.Vec3Right().Scale(2.5) {
		t.Fatalf("numeric commit %v", e.Transform.WorldPosition())
	}
	v.transformMan.history.Undo()
	if !e.Transform.WorldPosition().IsZero() || v.transformMan.history.HasPendingChanges() {
		t.Fatal("expected one undo step")
	}
	v.transformMan.history.Redo()
	if e.Transform.WorldPosition().X() != 2.5 {
		t.Fatal("redo")
	}
	v.transformMan.history.Undo()
	gizmoInput(v, 400, 300, hid.MousePress)
	gizmoInput(v, 425, 270, hid.MouseRepeat)
	if e.Transform.WorldPosition().IsZero() {
		t.Fatal("no screen movement")
	}
	gizmoInput(v, 430, 276, hid.MouseRepeat, hid.KeyboardKeyEscape)
	if !e.Transform.WorldPosition().IsZero() || v.IsManipulatingGizmo() {
		t.Fatal("cancel did not restore selection")
	}
}

func TestScaleAndRollFromCenter(t *testing.T) {
	for _, mode := range []ToolState{ToolStateScale, ToolStateRotate, ToolStateUnified} {
		v, e := gizmoTestView(mode)
		e.Transform.SetScale(matrix.Vec3{1, 2, 3})
		if mode == ToolStateUnified {
			v.host.Window.Keyboard.SetKeyDown(hid.KeyboardKeyL)
		}
		gizmoInput(v, 400, 300, hid.MousePress)
		gizmoInput(v, 453, 300, hid.MouseRepeat)
		if mode == ToolStateRotate {
			if e.Transform.WorldRotation().IsZero() {
				t.Fatal("center roll did not rotate")
			}
		} else {
			s := e.Transform.WorldScale()
			if s.X() <= 1 || !matrix.Vec3ApproxTo(s, matrix.Vec3{1, 2, 3}.Scale(s.X()), .001) {
				t.Fatalf("nonuniform scale %v", s)
			}
		}
		gizmoInput(v, 400, 300, hid.MouseRelease)
		if !e.Transform.WorldRotation().IsZero() || !matrix.Vec3Approx(e.Transform.WorldScale(), matrix.Vec3{1, 2, 3}) {
			t.Fatal("returning to start left stale transform")
		}
	}
}

func TestGizmoTemporaryPivotAndDetachedHandle(t *testing.T) {
	v, e := gizmoTestView(ToolStateRotate)
	// Put the pivot one meter to the right without editing the entity.
	gizmoInput(v, 400, 300, hid.MousePress, hid.KeyboardKeyK)
	gizmoInput(v, 465, 300, hid.MouseRepeat, hid.KeyboardKeyX, hid.KeyboardKey1)
	gizmoInput(v, 465, 300, hid.MouseRelease)
	if !e.Transform.WorldPosition().IsZero() || v.transformMan.history.HasPendingChanges() {
		t.Fatal("placing a pivot edited the selection")
	}
	v.host.Window.Keyboard.SetKeyUp(hid.KeyboardKeyK)
	v.EnableTransformTool(ToolStateScale)
	gizmoInput(v, 215, 165, hid.MousePress, hid.KeyboardKeyB)
	gizmoInput(v, 230, 155, hid.MouseRepeat, hid.KeyboardKey2)
	gizmoInput(v, 230, 155, hid.MouseRelease)
	if !e.Transform.WorldPosition().Equals(matrix.Vec3Left()) || !e.Transform.WorldScale().Equals(matrix.Vec3{2, 2, 2}) {
		t.Fatalf("scale did not use temporary pivot: position %v scale %v", e.Transform.WorldPosition(), e.Transform.WorldScale())
	}
	v.transformMan.history.Undo()
	if !e.Transform.WorldPosition().IsZero() || !e.Transform.WorldScale().Equals(matrix.Vec3One()) {
		t.Fatal("undo of scale around pivot")
	}
}

func TestGizmoSnapAndEnter(t *testing.T) {
	v, e := gizmoTestView(ToolStateRotate)
	modifier := hid.KeyboardKeyLeftCtrl
	if runtime.GOOS == "darwin" {
		modifier = hid.KeyboardKeyLeftMeta
	}
	gizmoInput(v, 400, 300, hid.MousePress)
	gizmoInput(v, 455, 300, hid.MouseRepeat, modifier)
	preview := e.Transform.WorldRotation()
	gizmoInput(v, 455, 300, hid.MouseRepeat, hid.KeyboardKeyEnter)
	if v.IsManipulatingGizmo() || !e.Transform.WorldRotation().Equals(preview) {
		t.Fatal("commit must match preview")
	}
	q := matrix.QuaternionFromEuler(preview)
	if !matrix.ApproxTo(matrix.Rad2Deg(matrix.Acos(q.W()))*2, 90, .01) {
		t.Fatalf("expected 90 degree snap, got %v", preview)
	}
}

func TestGizmoPreservesMirroredChild(t *testing.T) {
	v, e := gizmoTestView(ToolStateMove)
	parent := v.manager.AddEntityWithId("parent", "Parent", matrix.Vec3Zero())
	parent.Transform.SetScale(matrix.Vec3{2, 1, 3})
	parent.Transform.SetRotation(matrix.Vec3{25, 40, 0})
	e.SetParent(&parent.Entity)
	e.Transform.SetRotation(matrix.Vec3{0, 370, 0})
	e.Transform.SetScale(matrix.Vec3{-1, 2, 3})
	gizmoInput(v, 460, 300, hid.MousePress)
	gizmoInput(v, 490, 300, hid.MouseRelease)
	if e.Transform.WorldPosition().IsZero() {
		t.Fatal("missed child")
	}
	v.transformMan.history.Undo()
	if !e.Transform.LocalPosition().IsZero() || e.Transform.Rotation() != (matrix.Vec3{0, 370, 0}) || e.Transform.Scale() != (matrix.Vec3{-1, 2, 3}) {
		t.Fatal("undo changed mirrored child transform")
	}
}

func TestDuplicateGizmoEscape(t *testing.T) {
	v, e := gizmoTestView(ToolStateMove)
	gizmoInput(v, 460, 300, hid.MousePress, hid.KeyboardKeyLeftShift)
	gizmoInput(v, 490, 300, hid.MouseRepeat)
	if len(v.manager.Entities()) != 2 || e.Transform.WorldPosition().IsZero() {
		t.Fatal("shift press should leave a duplicate at the original position")
	}
	gizmoInput(v, 490, 300, hid.MouseRepeat, hid.KeyboardKeyEscape)
	for _, other := range v.manager.Entities() {
		if other != e && !other.IsDeleted() {
			t.Fatal("duplicate survived cancellation")
		}
	}
	if v.transformMan.history.IsInTransaction() || !v.manager.IsSelected(e) || !e.Transform.WorldPosition().IsZero() {
		t.Fatalf("duplicate cancellation left %d entities, selection %v", len(v.manager.Entities()), v.manager.IsSelected(e))
	}
}

func TestGizmoTapDoesNotPickThroughHandle(t *testing.T) {
	v, e := gizmoTestView(ToolStateMove)
	v.stagePicking.Initialize(v)
	v.selectTool.Init(v.host, v)
	m := &v.host.Window.Mouse
	m.MoveTo(469, 307, 800, 600)
	m.SetDown(hid.MouseButtonLeft)
	m.SetUp(hid.MouseButtonLeft)
	v.processViewportInteractions(nil)
	if !v.manager.IsSelected(e) || v.IsManipulatingGizmo() || v.selectTool.IsActive() {
		t.Fatal("tap on a handle must finish without starting another selection")
	}
}

func TestVertexSnapTapDoesNotStartDrag(t *testing.T) {
	v, e := gizmoTestView(ToolStateMove)
	v.host.Cameras.Primary.ChangeCamera(v.camera.Camera())
	e.StageData.SnapVertices = []matrix.Vec3{matrix.Vec3Zero()}
	snap := &v.vertexSnap
	snap.view, snap.transformManager = v, &v.transformMan
	win := v.host.Window
	win.Keyboard.SetKeyDown(hid.KeyboardKeyV)
	win.Mouse.MoveTo(400, 300, 800, 600)
	if _, ok := snap.pickSource(v.host); !ok {
		t.Fatal("test must hit the source vertex")
	}
	win.Mouse.SetDown(hid.MouseButtonLeft)
	win.Mouse.SetUp(hid.MouseButtonLeft)
	if !snap.Update(v.host) || snap.IsBusy() {
		t.Fatal("vertex tap started a drag")
	}
	win.EndUpdate()
	win.Mouse.MoveTo(480, 300, 800, 600)
	snap.Update(v.host)
	if !e.Transform.WorldPosition().IsZero() || v.transformMan.memento != nil {
		t.Fatal("pointer motion after release moved the selection")
	}
}
