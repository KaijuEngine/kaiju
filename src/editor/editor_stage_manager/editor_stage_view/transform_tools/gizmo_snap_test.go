/******************************************************************************/
/* gizmo_snap_test.go                                                         */
/******************************************************************************/
/* MIT License, Copyright (c) 2015-present Brent Farris, (John 4:13-14)       */
/******************************************************************************/

package transform_tools

import (
	"testing"

	"kaijuengine.com/editor/editor_controls"
	"kaijuengine.com/editor/editor_settings"
	"kaijuengine.com/editor/editor_stage_manager"
	"kaijuengine.com/editor/memento"
	"kaijuengine.com/engine"
	"kaijuengine.com/engine/cameras"
	"kaijuengine.com/engine/geometry"
	"kaijuengine.com/matrix"
	"kaijuengine.com/rendering"
)

func snapTestFrame(t *testing.T) gizmoFrame {
	t.Helper()
	cam := cameras.NewStandardCameraOrthographic(10, 8, 1000, 800, matrix.Vec3{0, 0, 10})
	f := gizmoFrame{active: gizmoHandle{kind: ToolStateMove, axis: 0}}
	if !f.setup(cam, editor_controls.EditorCameraModeFront, matrix.Vec2{1000, 800}, matrix.Vec3Zero(), editor_settings.GizmoSettings{}) {
		t.Fatal("frame setup")
	}
	f.cursor = f.center
	return f
}

func TestGizmoLocalAlignment(t *testing.T) {
	f := snapTestFrame(t)
	f.basis = matrix.QuaternionFromEuler(matrix.Vec3{0, 0, 90})
	if !f.setup(f.cam, editor_controls.EditorCameraModeFront, f.size, f.pivot, editor_settings.GizmoSettings{}) {
		t.Fatal("local frame")
	}
	s := gizmoSnap{source: geometry.AABBFromWidth(matrix.Vec3Zero(), .5), objects: []snapObject{
		{box: geometry.AABBFromWidth(matrix.Vec3{0, 3, 0}, .5), world: matrix.Mat4Identity()},
	}}
	got, _, hit := s.adjust(&f, matrix.Vec3{.03, 1.96, .02}, false, false)
	if !hit || !matrix.Vec3ApproxTo(got, matrix.Vec3{.03, 2, .02}, .0001) {
		t.Fatalf("local X must snap along world Y, got %v", got)
	}
}

func TestGizmoSnapPreviewAndCapture(t *testing.T) {
	f := snapTestFrame(t)
	s := gizmoSnap{source: geometry.AABBFromWidth(matrix.Vec3Zero(), .5), objects: []snapObject{
		{entity: &editor_stage_manager.StageEntity{}, box: geometry.AABBFromWidth(matrix.Vec3{3, 0, 0}, .5), world: matrix.Mat4Identity()},
	}}
	for _, tc := range []struct {
		x, want matrix.Float
		label   string
		hit     bool
	}{
		{1.65, 1.65, "", false},
		{1.9, 1.9, "Edge", false},
		{1.96, 2, "Edge", true},
		{2.98, 3, "Center", true},
	} {
		want := matrix.Vec3{tc.want, .03, .02}
		pos, _, hit := s.adjust(&f, matrix.Vec3{tc.x, .03, .02}, false, false)
		if !matrix.Vec3Approx(pos, want) || hit != tc.hit || s.guides[0].label != tc.label {
			t.Errorf("x=%v got %v, %t, %q want %v, %t, %q", tc.x, pos, hit, s.guides[0].label, want, tc.hit, tc.label)
		}
	}
	f.active = gizmoHandle{kind: ToolStateMove, plane: true, axis: 2}
	pos, _, hit := s.adjust(&f, matrix.Vec3{2.99, .01, .02}, false, false)
	if !hit || !matrix.Vec3Approx(pos, matrix.Vec3{3, 0, .02}) {
		t.Errorf("plane constraint: %v", pos)
	}
}

func TestGizmoSnapEqualGaps(t *testing.T) {
	f := snapTestFrame(t)
	s := gizmoSnap{source: geometry.AABBFromWidth(matrix.Vec3Zero(), .5), objects: []snapObject{
		{box: geometry.AABBFromWidth(matrix.Vec3{-3, 0, 0}, 1), world: matrix.Mat4Identity()},
		{box: geometry.AABBFromWidth(matrix.Vec3{4.5, 0, 0}, .5), world: matrix.Mat4Identity()},
		{box: geometry.AABBFromWidth(matrix.Vec3{1.03, 0, 0}, .5), world: matrix.Mat4Identity(), selected: true},
	}}
	pos, _, hit := s.adjust(&f, matrix.Vec3{1.03, 0, 0}, false, false)
	if !hit || s.guides[0].label != "Equal gaps" || !matrix.Vec3Approx(pos, matrix.Vec3Right()) {
		t.Errorf("unequal gaps: %v %+v", pos, s.guides)
	}
}

type snapTestStage struct {
	StageInterface
	manager editor_stage_manager.StageManager
}

func (s *snapTestStage) Manager() *editor_stage_manager.StageManager { return &s.manager }

func TestGizmoSurfaceHistoryRefitsEveryRoot(t *testing.T) {
	var stage snapTestStage
	h := new(memento.History)
	h.Initialize(8)
	m := stage.Manager()
	m.Initialize(engine.NewHost("multi-move", nil, nil), h, nil)
	mesh := rendering.NewMesh("shared", []rendering.Vertex{
		{Position: matrix.Vec3{-1, -1, 0}}, {Position: matrix.Vec3{1, -1, 0}}, {Position: matrix.Vec3{0, 1, 0}},
	}, []uint32{0, 1, 2})
	change := toolHistory{stage: &stage, state: ToolStateMove}
	for _, x := range []matrix.Float{1, 4} {
		from := matrix.Vec3{x, 0, 0}
		e := m.AddEntity("mesh", from)
		e.StageData.Mesh = mesh
		e.StageData.Bvh = geometry.NewBVH([]geometry.HitObject{mesh.Bounds()}, &e.Transform, e)
		m.AddBVH(e)
		change.entities = append(change.entities, e)
		change.from = append(change.from, from)
		change.to = append(change.to, matrix.Vec3{x + 10, 0, 0})
	}
	check := func(x matrix.Float) {
		r := geometry.Ray{Origin: matrix.Vec3{x, 0, 5}, Direction: matrix.Vec3Forward()}
		if _, hit := RaycastStageSurface(m, r, 10); hit != change.entities[1] {
			t.Fatalf("second root missing at x=%g", x)
		}
	}
	change.Redo()
	check(14)
	change.Undo()
	check(4)
}

func TestGizmoGestureUsesNearestVisibleChild(t *testing.T) {
	f := snapTestFrame(t)
	var stage snapTestStage
	h := &memento.History{}
	h.Initialize(8)
	stage.manager.Initialize(engine.NewHost("gesture", nil, nil), h, nil)
	verts := []rendering.Vertex{{Position: matrix.Vec3{-1, -1, 0}}, {Position: matrix.Vec3{1, -1, 0}}, {Position: matrix.Vec3{0, 1, 0}}}
	mesh := rendering.NewMesh("triangle", verts, []uint32{0, 1, 2})
	group := stage.manager.AddEntityWithId("group", "group", matrix.Vec3Zero())
	child := stage.manager.AddEntityWithId("child", "child", matrix.Vec3Zero())
	child.SetParent(&group.Entity)
	child.StageData.Mesh = mesh
	stage.manager.SelectEntity(group)
	blocker := stage.manager.AddEntityWithId("blocker", "blocker", matrix.Vec3{0, 0, 4})
	blocker.StageData.Mesh = mesh
	var s gizmoSnap
	s.begin(&stage, matrix.Vec3Zero())
	if len(s.objects) != 2 {
		t.Fatal("unexpected target enumeration on press")
	}
	if s.overSelection(&stage, &f) {
		t.Fatal("picked a child through the foreground mesh")
	}
	blocker.Transform.SetPosition(matrix.Vec3{.9, 0, 4})
	if !s.overSelection(&stage, &f) {
		t.Fatal("failed to pick child through empty portion of foreground bounds")
	}
}

func TestGizmoSnapSurfaceAndPivot(t *testing.T) {
	f := snapTestFrame(t)
	var stage snapTestStage
	h := &memento.History{}
	h.Initialize(8)
	stage.manager.Initialize(engine.NewHost("snap", nil, nil), h, nil)
	verts := []rendering.Vertex{{Position: matrix.Vec3{-1, -2, 0}}, {Position: matrix.Vec3{1, -2, 0}}, {Position: matrix.Vec3{0, 2, 0}}}
	mesh := rendering.NewMesh("triangle", verts, []uint32{0, 1, 2})
	target := stage.manager.AddEntityWithId("target", "target", matrix.Vec3Zero())
	target.StageData.Mesh = mesh
	target.StageData.SnapVertices = editor_stage_manager.SnapVerticesFromMesh(verts)
	target.Transform.SetScale(matrix.Vec3{-2, 1.5, 1})
	root := stage.manager.AddEntityWithId("root", "root", matrix.Vec3{0, 0, 4})
	root.StageData.Mesh = mesh
	root.StageData.SnapVertices = editor_stage_manager.SnapVerticesFromMesh(verts)
	child := stage.manager.AddEntityWithId("child", "child", matrix.Vec3{0, 0, 5})
	child.SetParent(&root.Entity)
	child.StageData.Mesh = mesh
	stage.manager.SelectEntity(root)
	var s gizmoSnap
	s.begin(&stage, root.Transform.WorldPosition())
	if !s.overSelection(&stage, &f) {
		t.Fatal("expected gesture on selected mesh")
	}
	p, n, hit := s.adjust(&f, f.pivot, true, false)
	if !hit || !p.IsZero() || !matrix.Vec3Approx(n, matrix.Vec3Backward()) {
		t.Fatalf("expected surface with camera-facing normal, got %v %v %t", p, n, hit)
	}
	rot := matrix.QuaternionAxisAngle(matrix.Vec3Right(), matrix.Deg2Rad(90))
	if got := s.surfacePosition(rot); !matrix.Vec3Approx(got, matrix.Vec3{0, 0, 2}) {
		t.Errorf("rotated support %v", got)
	}
	f.cursor = f.project(matrix.Vec3{0, 2.4, 0})
	p, n, hit = s.adjust(&f, f.pivot, false, true)
	if !hit || !matrix.Vec3ApproxTo(p, matrix.Vec3{0, 2.4, 0}, 1e-5) || !n.IsZero() {
		t.Errorf("pivot should sit on surface without support: %v %v %t", p, n, hit)
	}
	f.cursor = f.project(matrix.Vec3{.1, 2.4, 0})
	p, _, hit = s.adjust(&f, f.pivot, false, true)
	if !hit || s.guides[0].label != "Edge" || !matrix.Vec3ApproxTo(p, matrix.Vec3{.19, 2.43, 0}, 1e-5) {
		t.Errorf("expected edge, got %v", p)
	}
	f.cursor = f.project(matrix.Vec3{.01, 2.98, 0})
	p, _, hit = s.adjust(&f, f.pivot, false, true)
	if !hit || !matrix.Vec3Approx(p, matrix.Vec3{0, 3, 0}) {
		t.Errorf("expected vertex, got %v", p)
	}
	f.active = gizmoHandle{kind: ToolStateMove, axis: 2, plane: true}
	p, _, hit = s.adjust(&f, matrix.Vec3{.01, 2.95, 0}, false, false)
	if !hit || !matrix.Vec3Approx(p, matrix.Vec3{0, 3, 0}) || s.guides[1].label != "Vertex" {
		t.Errorf("expected translation to mesh vertex, got %v %+v", p, s.guides)
	}
}
